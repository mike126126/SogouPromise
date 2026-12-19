package main

import (
 "bufio"
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "io/fs"
 "net/url"
 "os"
 "os/exec"
 "os/signal"
 "path/filepath"
 "runtime"
 "sort"
 "strconv"
 "strings"
 "syscall"
 "time"
)

const version = "0.14.0-original-name.1"
const schema = 1
const dbQuery = "PRAGMA query_only=ON; SELECT id,coalesce(recordType,-1),hex(coalesce(createTime,'')),hex(coalesce(filekey,'')),hex(coalesce(playbackPath,'')),hex(coalesce(waveFormPath,'')),hex(coalesce(titleName,'')) FROM record_table ORDER BY id;"

type row struct { ID int64; Type int; Created, Key, Playback, Wave, Name string }
type asset struct {
 Path string `json:"path"`
 Size int64 `json:"size"`
 Modified int64 `json:"modified_ns"`
 Present bool `json:"local_present"`
 Status string `json:"status"`
 // Content SHA, offset and receipt are populated only by verified transport.
 SHA256 string `json:"sha256,omitempty"`
 ConfirmedOffset int64 `json:"confirmed_offset,omitempty"`
 Receipt string `json:"verified_receipt,omitempty"`
}
type record struct {
 ID string `json:"id"`
 OEMID int64 `json:"oem_id"`
 Type int `json:"record_type"`
 Created string `json:"created"`
 Name string `json:"name,omitempty"`
 MP3 *asset `json:"mp3,omitempty"`
 WAV *asset `json:"wav,omitempty"`
 Indexed bool `json:"indexed"`
 Note string `json:"note,omitempty"`
}
type state struct {
 Schema int `json:"schema"`
 DeviceID string `json:"device_id"`
 Records map[string]*record `json:"records"`
}
type observation struct { size, modified int64; since time.Time; scans int }
type scanStatus struct {
 Version string `json:"agent_version"`
 Mode string `json:"mode"`
 LastScan string `json:"last_scan"`
 ScanError string `json:"scan_error,omitempty"`
 Rows int `json:"indexed_rows"`
 Candidates int `json:"mp3_candidates"`
 Pairs int `json:"stable_pairs"`
 PendingWAV int `json:"wav_waiting_for_mp3_receipt"`
 DurableRecords int `json:"persisted_records"`
 PlannedMP3 int `json:"planned_mp3"`
 PlannedWAV int `json:"planned_wav"`
 IndexPaths map[string]int `json:"index_path_formats,omitempty"`
 Inventory map[string]int `json:"volume_inventory,omitempty"`
 Missing int `json:"missing_or_unindexed_records"`
 Unmapped int `json:"unmapped_rows"`
 SharedPaths int `json:"shared_path_rows"`
 OpenWriters int `json:"audio_write_handles"`
 FDCheckOK bool `json:"fd_check_ok"`
 UsedPercent int `json:"storage_used_percent"`
 Alert string `json:"storage_alert,omitempty"`
 Recent []recordStatus `json:"recent"`
}
type recordStatus struct {
 ID int64 `json:"oem_row"`
 Type int `json:"record_type"`
 MP3 string `json:"mp3"`
 WAV string `json:"wav"`
 MP3Bytes int64 `json:"mp3_bytes,omitempty"`
 WAVBytes int64 `json:"wav_bytes,omitempty"`
 Note string `json:"note,omitempty"`
}
type candidate struct { RecordID, Format string; Asset *asset }

func readRows(ctx context.Context, db, sqlite string) ([]row,error) {
 // -readonly is mandatory. Never fall back to a writable connection.
 if st,e:=os.Stat(db); e!=nil || !st.Mode().IsRegular(){return nil,errors.New("OEM database missing or not regular")}
 c,cancel:=context.WithTimeout(ctx,4*time.Second);defer cancel()
 cmd:=exec.CommandContext(c,sqlite,"-readonly","-batch","-noheader","-separator","|","-cmd",".timeout 1000",db,dbQuery)
 out,err:=cmd.Output()
 if err!=nil{return nil,fmt.Errorf("read-only SQLite query failed: %w",err)}
 return parseRows(strings.NewReader(string(out)))
}
func parseRows(r io.Reader)([]row,error){
 var rows []row
 sc:=bufio.NewScanner(r);sc.Buffer(make([]byte,4096),256*1024)
 for sc.Scan(){
  fields:=strings.Split(sc.Text(),"|");if len(fields)!=6&&len(fields)!=7{return nil,errors.New("unexpected OEM index columns")}
  id,e:=strconv.ParseInt(fields[0],10,64);if e!=nil||id<=0{return nil,errors.New("invalid OEM row id")}
  typ,e:=strconv.Atoi(fields[1]);if e!=nil{return nil,errors.New("invalid OEM type")}
  var v [5]string
  for i:=0;i<len(fields)-2;i++{b,e:=hex.DecodeString(fields[i+2]);if e!=nil{return nil,errors.New("invalid OEM index encoding")};v[i]=string(b)}
  rows=append(rows,row{id,typ,v[0],v[1],v[2],v[3],v[4]})
 }
 return rows,sc.Err()
}

func inside(root,p string) bool { rel,e:=filepath.Rel(root,p);return e==nil&&rel!="."&&rel!=".."&&!strings.HasPrefix(rel,".."+string(os.PathSeparator)) }
func canonical(root, raw string)(string,error){
 if raw==""{return "",errors.New("empty path")}
 if strings.HasPrefix(raw,"file:"){
  u,e:=url.Parse(raw);if e!=nil||u.Scheme!="file"||u.Host!=""||u.RawQuery!=""||u.Fragment!=""{return "",errors.New("not a local file URL")};raw=u.Path
 }
 if strings.ContainsRune(raw,0){return "",errors.New("invalid path")}
 if !filepath.IsAbs(raw){raw=filepath.Join(root,raw)}
 // Resolve existing links; an absent file can only be reported, never guessed or opened.
 p,e:=filepath.EvalSymlinks(raw);if e!=nil{return "",e}
 if !inside(root,p)&&inside("/sdcard",p){
  // Accept a bind-mounted alias only when both directory identities agree.
  a,ae:=os.Stat("/sdcard");b,be:=os.Stat(root)
  if ae==nil&&be==nil&&os.SameFile(a,b){
   rel,_:=filepath.Rel("/sdcard",p);p,e=filepath.EvalSymlinks(filepath.Join(root,rel));if e!=nil{return "",e}
  }
 }
 if !inside(root,p){return "",errors.New("file outside recording volume")}
 st,e:=os.Stat(p);if e!=nil||!st.Mode().IsRegular(){return "",errors.New("not regular file")}
 return p,nil
}
func format(p string)string{switch strings.ToLower(filepath.Ext(p)){case ".mp3":return "mp3";case ".wav":return "wav"};return ""}
// The OEM E1 interview recorder uses YYYYMMDDHHMMSS_interview.wav and
// YYYYMMDDHHMMSS_interview_denoise.mp3 in the same directory. Recover only
// this observed exact pair, never arbitrary unindexed files or other formats.
func interviewDenoisePath(wav string) string {
 name:=filepath.Base(wav)
 const suffix="_interview.wav"
 if !strings.HasSuffix(name,suffix){return ""}
 stamp:=strings.TrimSuffix(name,suffix)
 if len(stamp)!=14{return ""}
 for _,c:=range stamp{if c<'0'||c>'9'{return ""}}
 if _,e:=time.Parse("20060102150405",stamp);e!=nil{return ""}
 return filepath.Join(filepath.Dir(wav),stamp+"_interview_denoise.mp3")
}
func identity(dev string,r row)string{
 // Stable across title and late filekey changes; OEM id and creation time separate reused rows.
 v:=sha256.Sum256([]byte(dev+"\x00"+strconv.FormatInt(r.ID,10)+"\x00"+r.Created));return hex.EncodeToString(v[:])
}

func atomicJSON(path string,v any)error{
 f,e:=os.CreateTemp(filepath.Dir(path),".tmp-");if e!=nil{return e};name:=f.Name();defer os.Remove(name)
 enc:=json.NewEncoder(f);enc.SetIndent("","  ");e=enc.Encode(v)
 if e==nil{e=f.Sync()};ce:=f.Close();if e==nil{e=ce};if e!=nil{return e}
 if e=os.Rename(name,path);e!=nil{return e}
 dir,e:=os.Open(filepath.Dir(path));if e!=nil{return e};defer dir.Close()
 e=dir.Sync()
 // macOS unit-test filesystems can reject directory fsync. E1 Linux never ignores it.
 if runtime.GOOS=="darwin"&&errors.Is(e,syscall.EINVAL){return nil};return e
}
func loadState(dir string)(*state,error){
 path:=filepath.Join(dir,"queue.json")
 b,e:=os.ReadFile(path)
 if errors.Is(e,fs.ErrNotExist){
  id:=make([]byte,16);if _,e=rand.Read(id);e!=nil{return nil,e}
  s:=&state{schema,hex.EncodeToString(id),map[string]*record{}}
  return s,atomicJSON(path,s)
 }
 if e!=nil{return nil,e}
 var s state
 if e=json.Unmarshal(b,&s);e!=nil{return nil,fmt.Errorf("invalid queue; refusing to reset: %w",e)}
 if s.Schema!=schema||len(s.DeviceID)!=32||s.Records==nil{return nil,errors.New("unsupported queue")}
 for k,r:=range s.Records{if r==nil||r.ID!=k{return nil,errors.New("invalid queue record")}}
 return &s,nil
}
func lock(dir string)(*os.File,error){
 f,e:=os.OpenFile(filepath.Join(dir,"agent.lock"),os.O_CREATE|os.O_RDWR,0600);if e!=nil{return nil,e}
 if e=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,errors.New("another agent is running")}
 return f,nil
}

// Read-only Linux procfs inspection. This is a conservative writer hint, not proof
// that OEM save has completed. Active recordings are never sent by this preview.
func writerHints(proc,root string)(map[string]bool,bool){
 writers:=map[string]bool{}; pids,e:=os.ReadDir(proc);if e!=nil{return writers,false}
 ok:=true
 for _,pid:=range pids{
  if _,e:=strconv.Atoi(pid.Name());e!=nil{continue}
  base:=filepath.Join(proc,pid.Name());fds,e:=os.ReadDir(filepath.Join(base,"fd"))
  if e!=nil{if !errors.Is(e,fs.ErrNotExist){ok=false};continue}
  for _,fd:=range fds{
   ln:=filepath.Join(base,"fd",fd.Name());p,e:=os.Readlink(ln);if e!=nil{continue}
   p=strings.TrimSuffix(p," (deleted)");if !filepath.IsAbs(p)||format(p)==""{continue}
   real,e:=canonical(root,p);if e!=nil{if inside(root,p)||inside("/sdcard",p){ok=false};continue}
   b,e:=os.ReadFile(filepath.Join(base,"fdinfo",fd.Name()));if e!=nil{if !errors.Is(e,fs.ErrNotExist){ok=false};continue}
   found:=false
   for _,line:=range strings.Split(string(b),"\n"){if strings.HasPrefix(line,"flags:"){flags,e:=strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line,"flags:")),8,64);if e==nil{found=true;if flags&3!=0{writers[real]=true}};break}}
   if !found{ok=false}
  }
 }
 return writers,ok
}
func markAbsent(a *asset){if a!=nil{a.Present=false;a.Status="missing"}}
func assess(old *asset,p string,now time.Time,obs map[string]observation,writers map[string]bool,fdOK bool,settle time.Duration)(*asset,error){
 st,e:=os.Stat(p);if e!=nil{return nil,e};if !st.Mode().IsRegular(){return nil,errors.New("not regular")}
 n,m:=st.Size(),st.ModTime().UnixNano()
 a:=&asset{Path:p,Size:n,Modified:m,Present:true,Status:"observing"}
 if old!=nil && old.Path==p && old.Size==n && old.Modified==m{
  a.SHA256=old.SHA256;a.ConfirmedOffset=old.ConfirmedOffset;a.Receipt=old.Receipt
 } // If the underlying file changes, never inherit old transfer proof.
 if n==0||writers[p]||!fdOK{delete(obs,p);if n==0{a.Status="empty"}else if writers[p]{a.Status="writing"}else{a.Status="writer_check_unavailable"};return a,nil}
 o,ok:=obs[p];if !ok||o.size!=n||o.modified!=m{o=observation{n,m,now,1}}else{o.scans++};obs[p]=o
 if o.scans>=3 && now.Sub(o.since)>=settle{a.Status="stable_candidate"}
 return a,nil
}
func reconcile(s *state,rows []row,root string,now time.Time,obs map[string]observation,writers map[string]bool,fdOK bool,settle time.Duration){
 refs:=map[string]int{}; paths:=make([]map[string][]string,len(rows))
 for i,r:=range rows{
  paths[i]=map[string][]string{}
  seen:=map[string]bool{}
  for _,raw:=range []string{r.Playback,r.Wave}{
   p,e:=canonical(root,raw);if e!=nil||format(p)==""||seen[p]{continue};seen[p]=true
   f:=format(p);paths[i][f]=append(paths[i][f],p);refs[p]++
  }
  if len(paths[i]["mp3"])==0&&len(paths[i]["wav"])==1{
   expected:=interviewDenoisePath(paths[i]["wav"][0])
   if expected!=""{
    // A declared but different MP3 path is not evidence for this pairing.
    conflict:=false
    for _,raw:=range []string{r.Playback,r.Wave}{
     if format(raw)=="mp3"&&filepath.Base(raw)!=filepath.Base(expected){conflict=true}
    }
    // No symlink aliases or cross-directory matching.
    if !conflict{if p,e:=canonical(root,expected);e==nil&&p==expected{paths[i]["mp3"]=append(paths[i]["mp3"],p);refs[p]++}}
   }
  }
 }
 live:=map[string]bool{}
 for _,r:=range s.Records{r.Indexed=false;markAbsent(r.MP3);markAbsent(r.WAV)}
 for i,r:=range rows{
  key:=identity(s.DeviceID,r)
  rec:=s.Records[key];if rec==nil{rec=&record{ID:key,OEMID:r.ID,Type:r.Type,Created:r.Created};s.Records[key]=rec};rec.Indexed=true;rec.Type=r.Type;rec.Name=r.Name;rec.Note=""
  for _,f:=range []string{"mp3","wav"}{
   p:=paths[i][f];if len(p)!=1{if len(p)>1{rec.Note="ambiguous_format"};continue}
   if refs[p[0]]!=1{rec.Note="shared_path";continue}
   live[p[0]]=true
   old:=rec.MP3;if f=="wav"{old=rec.WAV}
   delay:=settle
   // Give known interview pairs time to finish OEM post-processing before
   // taking the genuine single-format WAV fallback. Never delay mapped MP3s.
   if f=="wav"&&len(paths[i]["mp3"])==0&&interviewDenoisePath(p[0])!=""&&delay<60*time.Second{delay=60*time.Second}
   a,e:=assess(old,p[0],now,obs,writers,fdOK,delay);if e!=nil{continue}
   if f=="mp3"{rec.MP3=a}else{rec.WAV=a}
  }
  if rec.Note=="" && (rec.MP3==nil||!rec.MP3.Present)&&(rec.WAV==nil||!rec.WAV.Present){rec.Note="no_mapped_audio"}
 }
 for p:=range obs{if !live[p]{delete(obs,p)}}
}
func stable(a *asset)bool{return a!=nil&&a.Present&&a.Status=="stable_candidate"}
func verified(a *asset)bool{if a==nil||len(a.SHA256)!=64||a.Size<=0||a.ConfirmedOffset!=a.Size||a.Receipt==""{return false};_,e:=hex.DecodeString(a.SHA256);return e==nil}
func plan(s *state)[]candidate{
 // Planner only: no production network transport is enabled. MP3 precedes WAV
 // globally; WAV requires an independently verified receipt for its own MP3.
 var mp,wv []candidate
 for _,r:=range s.Records{
  if !r.Indexed||r.Note!=""||r.Created==""{continue}
  if stable(r.MP3)&&!verified(r.MP3){mp=append(mp,candidate{r.ID,"mp3",r.MP3})}
  if stable(r.WAV)&&!verified(r.WAV){if r.MP3==nil{mp=append(mp,candidate{r.ID,"wav",r.WAV})}else if verified(r.MP3){wv=append(wv,candidate{r.ID,"wav",r.WAV})}}
 }
 less:=func(v []candidate){sort.Slice(v,func(i,j int)bool{a,b:=s.Records[v[i].RecordID],s.Records[v[j].RecordID];if a.OEMID==b.OEMID{return a.ID<b.ID};return a.OEMID<b.OEMID})}
 less(mp);less(wv);return append(mp,wv...)
}
// Persist completed candidates and known missing assets only. Live/paused recordings
// can change each scan; their transient growth is kept in RAM, not written to eMMC.
func snapshot(s,previous *state)*state{
 out:=&state{s.Schema,s.DeviceID,map[string]*record{}}
 copyAsset:=func(a *asset)*asset{if a==nil{return nil};b:=*a;return &b}
 choose:=func(a,prior *asset)*asset{
  if stable(a){return copyAsset(a)}
  if prior==nil{return nil}
  if a==nil||!a.Present{b:=copyAsset(prior);markAbsent(b);return b}
  if a.Path==prior.Path&&a.Size==prior.Size&&a.Modified==prior.Modified{return copyAsset(prior)}
  b:=copyAsset(prior);b.Status="needs_recheck";b.SHA256="";b.ConfirmedOffset=0;b.Receipt="";return b
 }
 for k,r:=range s.Records{
  var pm,pw *asset
  if previous!=nil&&previous.Records[k]!=nil{pm=previous.Records[k].MP3;pw=previous.Records[k].WAV}
  m,w:=choose(r.MP3,pm),choose(r.WAV,pw)
  if m==nil&&w==nil{continue}
  rr:=*r;rr.MP3=m;rr.WAV=w
  out.Records[k]=&rr
 }
 return out
}
func summary(s *state,root string,rows []row,writers map[string]bool,ok bool,now time.Time)scanStatus{
 st:=scanStatus{Version:version,Mode:"observe_only_no_upload",LastScan:now.Format(time.RFC3339),Rows:len(rows),IndexPaths:map[string]int{},OpenWriters:len(writers),FDCheckOK:ok,UsedPercent:-1,Recent:[]recordStatus{}}
 for _,r:=range rows{
  for i,p:=range []string{r.Playback,r.Wave}{
   field:="playback_";if i==1{field="waveform_"}
   kind:=format(p);if p==""{kind="empty"}else if kind==""{kind="other"}
   st.IndexPaths[field+kind]++
   if p!=""{shape:="relative";if strings.HasPrefix(p,"/sdcard/"){shape="sdcard_alias"}else if strings.HasPrefix(p,"/mnt/sdcard/"){shape="mnt_sdcard"}else if strings.HasPrefix(p,"file:"){shape="file_url"}else if filepath.IsAbs(p){shape="other_absolute"};st.IndexPaths[field+"location_"+shape]++}
   if p!=""&&kind!="other"{if _,err:=canonical(root,p);err!=nil{st.IndexPaths[field+"unresolved"]++}}
  }
 }
 for _,c:=range plan(s){if c.Format=="mp3"{st.PlannedMP3++}else{st.PlannedWAV++}}
 var ids []*record
 for _,r:=range s.Records{
  if r.Indexed{if stable(r.MP3){st.Candidates++};if stable(r.MP3)&&stable(r.WAV){st.Pairs++};if stable(r.WAV)&&!verified(r.MP3){st.PendingWAV++}}
  if !r.Indexed|| (r.MP3==nil||!r.MP3.Present)&&(r.WAV==nil||!r.WAV.Present){st.Missing++}
  if r.Indexed&&r.Note=="no_mapped_audio"{st.Unmapped++};if r.Indexed&&r.Note=="shared_path"{st.SharedPaths++}
  ids=append(ids,r)
 }
 sort.Slice(ids,func(i,j int)bool{return ids[i].OEMID>ids[j].OEMID})
 for i,r:=range ids{if i>=10{break};v:=recordStatus{ID:r.OEMID,Type:r.Type,MP3:"not_mapped",WAV:"not_mapped",Note:r.Note}; if r.MP3!=nil{v.MP3=r.MP3.Status;v.MP3Bytes=r.MP3.Size};if r.WAV!=nil{v.WAV=r.WAV.Status;v.WAVBytes=r.WAV.Size};st.Recent=append(st.Recent,v)}
 var stat syscall.Statfs_t
 if syscall.Statfs(root,&stat)==nil && stat.Blocks>0 {st.UsedPercent=int(100*(1-float64(stat.Bavail)/float64(stat.Blocks)));if st.UsedPercent>=90{st.Alert="critical_90_percent"}else if st.UsedPercent>=80{st.Alert="warning_80_percent"}}
 return st
}

func main(){
 db:=flag.String("db","/userdata/databases/E1-DATA.db","OEM SQLite index")
 sqlite:=flag.String("sqlite","/usr/bin/sqlite3","SQLite read-only CLI")
 rootArg:=flag.String("root","/mnt/sdcard","recording volume")
 dir:=flag.String("state-dir","/userdata/e1-agent-preview-v06/state","persistent private queue")
 runDir:=flag.String("run-dir","/run/e1-agent-preview-v06","volatile private status")
 proc:=flag.String("proc","/proc","Linux process filesystem")
 interval:=flag.Duration("interval",3*time.Second,"poll interval")
 settle:=flag.Duration("settle",6*time.Second,"minimum unchanged observation")
 statusOnly:=flag.Bool("status",false,"print redacted status and exit")
 probe:=flag.Bool("probe",false,"read-only index check, no state writes")
 showVersion:=flag.Bool("version",false,"print version")
 transferTest:=flag.Bool("transport-selftest",false,"run isolated loopback HTTPS synthetic transfer test; never read OEM recordings")
 lanServer:=flag.String("lan-server","","private test directory for temporary Mac LAN receiver")
 lanListen:=flag.String("lan-listen","","private Mac IPv4 address")
 lanPeer:=flag.String("lan-peer","","private E1 Wi-Fi IPv4 address")
 lanClient:=flag.String("lan-client","","ephemeral LAN test configuration path")
 lanVerify:=flag.String("lan-verify","","verify synthetic receiver files in private test directory")
 pairDir:=flag.String("pair-preview","","isolated pairing test directory")
 managedDir:=flag.String("managed-preview","","run persistent standalone manager (synthetic/no upload preview)")
 managedSync:=flag.Bool("managed-sync",false,"enable persistent recording synchronization with recorder state guard")
 managedInit:=flag.String("managed-init","","initialize private persistent preview state")
 managedOrigin:=flag.String("managed-origin","","initial HTTPS origin; existing state preserved")
 managedRead:=flag.String("managed-status","","read redacted persistent preview state")
 serverPair:=flag.Bool("server-pair",false,"pair via configured HTTPS server without a LAN listener")
 configDir:=flag.String("server-config","","directory for separate server configuration")
 configOrigin:=flag.String("set-server-origin","","set or change server origin in the configuration (no executable change)")
 pwaPair:=flag.Bool("pwa-pair",false,"enable short-lived real browser relay and on-device QR view")
 pairIP:=flag.String("pair-ip","","E1 Wi-Fi source IPv4")
 pairPeer:=flag.String("pair-peer","","Mac Wi-Fi peer IPv4")
 pairUpload:=flag.String("pair-upload","","upload synthetic files after saved preview binding")
 pairRevoked:=flag.String("pair-revoked","","check preview token revocation")
 sampleCapture:=flag.String("real-sample-capture","","capture one new sample in isolated directory")
 sampleSend:=flag.String("real-sample-send","","send prepared one-sample pair")
 sampleManaged:=flag.String("real-sample-managed","","existing private managed state")
 sampleOrigin:=flag.String("real-sample-origin","","fixed preview origin")
 syncInit:=flag.String("sync-preview-init","","create fresh two-recording baseline")
 syncRun:=flag.String("sync-preview-run","","run a bounded persistent sync phase")
 syncPhase:=flag.String("sync-preview-phase","","checkpoint, offline or finish")
 flag.Parse()
 if *syncInit!=""||*syncRun!=""{
  if *sampleManaged==""||*sampleOrigin==""||(*syncInit!=""&&*syncRun!=""){fatal(errors.New("explicit sync directory and fixed binding required"))}
  signalCtx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
  ctx,cancel:=context.WithTimeout(signalCtx,10*time.Minute);defer cancel()
  var e error
  if *syncInit!=""{e=initSync(ctx,*syncInit,*sampleManaged,*sampleOrigin,*db,*sqlite,*rootArg,*proc,os.Stdout)}else{e=runSyncPhase(ctx,*syncRun,*sampleManaged,*sampleOrigin,*db,*sqlite,*rootArg,*proc,*syncPhase,os.Stdout)}
  if e!=nil{fatal(e)};return
 }
 if *sampleCapture!=""||*sampleSend!="" {if *sampleManaged==""||*sampleOrigin==""||(*sampleCapture!=""&&*sampleSend!=""){fatal(errors.New("explicit sample mode, managed state and origin required"))};ctx,cancel:=context.WithTimeout(context.Background(),10*time.Minute);defer cancel();var e error;if *sampleCapture!=""{e=captureReal(ctx,*sampleCapture,*sampleManaged,*sampleOrigin,*db,*sqlite,*rootArg,*proc,os.Stdout)}else{e=sendReal(ctx,*sampleSend,*sampleManaged,*sampleOrigin,*rootArg,*proc,os.Stdout)};if e!=nil{fatal(e)};return}
 if *managedInit!=""{s,e:=initManaged(*managedInit,*managedOrigin);if e!=nil{fatal(e)};if e=ensureManagedQueue(*managedInit,s.Device);e!=nil{fatal(e)};fmt.Println("PASS: standalone persistent state initialized; existing configuration preserved");return}
 if *managedRead!=""{s,e:=readManaged(*managedRead);if e!=nil{fatal(e)};_ =json.NewEncoder(os.Stdout).Encode(map[string]any{"device_id":s.Device,"server_origin":s.Origin,"bound":s.Token!="","pending":s.Pending!=nil});return}
 if *managedDir!=""{if e:=runManagedService(*managedDir,os.Stdout,*managedSync,*db,*sqlite,*rootArg,*proc);e!=nil{fatal(e)};return}
 if *configDir!=""{if *configOrigin==""{fatal(errors.New("server origin required"))};if _,e:=setServerConfig(*configDir,*configOrigin);e!=nil{fatal(e)};fmt.Println("PASS: server configuration saved separately");return}
 if *pairDir!=""&&*serverPair{if e:=runServerPairPreview(*pairDir,*pairIP,os.Stdout);e!=nil{fatal(e)};return}
 if *pairDir!=""{if e:=runPairPreview(*pairDir,*pairIP,*pairPeer,os.Stdout,*pwaPair);e!=nil{fatal(e)};return}
 if *pairUpload!=""{if e:=runPairUpload(*pairUpload,*pairIP,os.Stdout);e!=nil{fatal(e)};return}
 if *pairRevoked!=""{if e:=runPairRevoked(*pairRevoked,*pairIP,os.Stdout);e!=nil{fatal(e)};return}
 if *lanServer!="" { if e:=runLANServer(*lanServer,*lanListen,*lanPeer,os.Stdout);e!=nil{fatal(e)};return }
 if *lanClient!="" { if e:=runLANClient(*lanClient,os.Stdout);e!=nil{fatal(e)};return }
 if *lanVerify!="" { if e:=verifyLAN(*lanVerify,os.Stdout);e!=nil{fatal(e)};return }
 if *transferTest { if e:=transportSelftest(os.Stdout);e!=nil{fatal(e)};return }
 if *showVersion{fmt.Println(version);return}
 if *statusOnly{b,e:=os.ReadFile(filepath.Join(*runDir,"status.json"));if e!=nil{fatal(e)};fmt.Println(string(b));return}
 root,e:=filepath.EvalSymlinks(*rootArg);if e!=nil{fatal(e)}
 root,e=filepath.Abs(root);if e!=nil{fatal(e)}
 st,e:=os.Stat(root);if e!=nil||!st.IsDir(){fatal(errors.New("recording root unavailable"))}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 if *probe{
  rows,e:=readRows(ctx,*db,*sqlite);if e!=nil{fatal(e)}
  // Only counts, row ids, types, sizes and classifications, never titles or paths.
  s:=&state{Schema:schema,DeviceID:"probe",Records:map[string]*record{}}
  w,ok:=writerHints(*proc,root);now:=time.Now();reconcile(s,rows,root,now,map[string]observation{},w,ok,*settle)
  v:=summary(s,root,rows,w,ok,now);v.Mode="read_only_probe"
  v.Inventory=map[string]int{}
  e=filepath.WalkDir(root,func(path string,d fs.DirEntry,err error)error{
   if err!=nil{v.Inventory["unreadable_entries"]++;return nil}
   if d.IsDir()||d.Type()&os.ModeSymlink!=0||!d.Type().IsRegular(){return nil}
   kind:=format(path);if kind==""{return nil};v.Inventory[kind+"_files"]++
   if strings.HasSuffix(strings.TrimSuffix(strings.ToLower(filepath.Base(path)),filepath.Ext(strings.ToLower(path))),"_denoise"){v.Inventory[kind+"_denoise_suffix"]++}
   return nil
  });if e!=nil{v.Inventory["walk_error"]++}
  if e=json.NewEncoder(os.Stdout).Encode(v);e!=nil{fatal(e)};return
 }
 if *interval<2*time.Second||*settle<4*time.Second{fatal(errors.New("unsafe polling interval or settle duration"))}
 if e=os.MkdirAll(*dir,0700);e!=nil{fatal(e)};if e=os.MkdirAll(*runDir,0700);e!=nil{fatal(e)};f,e:=lock(*dir);if e!=nil{fatal(e)};defer f.Close()
 s,e:=loadState(*dir);if e!=nil{fatal(e)}
 obs:=map[string]observation{};durable:=snapshot(s,s);previous,_:=json.Marshal(durable)
 fmt.Println("E1 agent "+version+" observe-only; no upload")
 scan:=func()error{
  rows,e:=readRows(ctx,*db,*sqlite);now:=time.Now()
  if cur,statErr:=os.Stat(root);statErr!=nil||!os.SameFile(st,cur){e=errors.New("recording volume changed or unmounted")}
  if e!=nil{v:=scanStatus{Version:version,Mode:"observe_only_no_upload",LastScan:now.Format(time.RFC3339),ScanError:e.Error(),UsedPercent:-1};obs=map[string]observation{};return atomicJSON(filepath.Join(*runDir,"status.json"),v)}
  w,ok:=writerHints(*proc,root)
  reconcile(s,rows,root,now,obs,w,ok,*settle)
  next:=snapshot(s,durable)
  current,e:=json.Marshal(next);if e!=nil{return e}
  if string(current)!=string(previous){if e=atomicJSON(filepath.Join(*dir,"queue.json"),next);e!=nil{return e};previous=current}
  durable=next
  // No actual audio content read, hashing, send, delete or rename in this version.
  v:=summary(s,root,rows,w,ok,now);v.DurableRecords=len(durable.Records);return atomicJSON(filepath.Join(*runDir,"status.json"),v)
 }
 if e=scan();e!=nil{fatal(e)}
 t:=time.NewTicker(*interval);defer t.Stop()
 for{select{case <-ctx.Done():return;case <-t.C:if e=scan();e!=nil{fatal(e)}}}
}
func fatal(e error){fmt.Fprintln(os.Stderr,e);os.Exit(1)}
