package main

import (
 "encoding/hex"
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func temp(t *testing.T)string{t.Helper();p,e:=filepath.EvalSymlinks(t.TempDir());if e!=nil{t.Fatal(e)};return p}
func fixture(t *testing.T,name string)string{
 t.Helper();p:=filepath.Join(t.TempDir(),name);if e:=os.WriteFile(p,[]byte("synthetic fixture; not real audio"),0600);e!=nil{t.Fatal(e)};return p
}
func write(t *testing.T,p string){t.Helper();if e:=os.WriteFile(p,[]byte("synthetic bytes"),0600);e!=nil{t.Fatal(e)}}
func fresh()*state{return &state{schema,"00000000000000000000000000000001",map[string]*record{}}}
func testRow(root string)row{return row{1,1,"2026-12-06 12:00:00","key",filepath.Join(root,"A_denoise.mp3"),filepath.Join(root,"A.wav"),""}}
func three(t *testing.T,s *state,rs []row,root string,obs map[string]observation,now time.Time){t.Helper();for i:=0;i<3;i++{reconcile(s,rs,root,now.Add(time.Duration(i)*3*time.Second),obs,map[string]bool{},true,6*time.Second)}}

func TestIndexDecode(t *testing.T){
 v:=[]string{"date","key","/中文|test\n.mp3",""}
 line:="17|2";for _,a:=range v{line+="|"+hex.EncodeToString([]byte(a))}
 rs,e:=parseRows(strings.NewReader(line+"\n"));if e!=nil||len(rs)!=1||rs[0].Playback!=v[2]||rs[0].ID!=17{t.Fatalf("decode: %v %v",rs,e)}
 if _,e=parseRows(strings.NewReader("1|2|bad"));e==nil{t.Fatal("malformed row accepted")}
}
func TestDatabasePairingAndStableDelay(t *testing.T){
 root:=temp(t);r:=testRow(root);write(t,r.Playback);write(t,r.Wave)
 s:=fresh();obs:=map[string]observation{};now:=time.Now()
 reconcile(s,[]row{r},root,now,obs,map[string]bool{r.Playback:true},true,6*time.Second)
 rec:=s.Records[identity(s.DeviceID,r)];if rec.MP3.Status!="writing"||len(plan(s))!=0{t.Fatal("open writer planned")}
 reconcile(s,[]row{r},root,now.Add(3*time.Second),obs,map[string]bool{},true,6*time.Second)
 reconcile(s,[]row{r},root,now.Add(6*time.Second),obs,map[string]bool{},true,6*time.Second)
 if len(plan(s))!=0{t.Fatal("queued before settle")}
 reconcile(s,[]row{r},root,now.Add(9*time.Second),obs,map[string]bool{},true,6*time.Second)
 if len(plan(s))!=1||plan(s)[0].Format!="mp3"||!stable(rec.WAV){t.Fatal("MP3 first / exact WAV mapping")}
 if len(snapshot(s,nil).Records)!=1{t.Fatal("not persisted")}
 if rec.MP3.Present!=true||rec.WAV.Present!=true{t.Fatal("local absent")}
 // Restart must re-observe rather than trust disk state.
 reconcile(s,[]row{r},root,now.Add(12*time.Second),map[string]observation{},map[string]bool{},true,6*time.Second)
 if len(plan(s))!=0{t.Fatal("restart skipped revalidation")}
}
func TestNoGuessOrSharedFile(t *testing.T){
 root:=temp(t);r:=testRow(root);write(t,r.Playback);write(t,r.Wave)
 s:=fresh();obs:=map[string]observation{};now:=time.Now()
 // An unindexed WAV with matching name must NOT be guessed.
 r.Wave="";three(t,s,[]row{r},root,obs,now)
 rec:=s.Records[identity(s.DeviceID,r)];if rec.WAV!=nil{t.Fatal("guessed WAV")}
 other:=r;other.ID=2;three(t,s,[]row{r,other},root,obs,now.Add(9*time.Second))
 if len(plan(s))!=0||rec.Note!="shared_path"{t.Fatal("shared paths accepted")}
 // Symlink outside volume rejected.
 outside:=fixture(t,"external.mp3");link:=filepath.Join(root,"escape.mp3");if e:=os.Symlink(outside,link);e!=nil{t.Fatal(e)}
 if _,e:=canonical(root,link);e==nil{t.Fatal("escaped volume")}
}
func TestPlannerReceiptsAndDeletion(t *testing.T){
 root:=temp(t);a:=testRow(root);b:=row{2,2,a.Created,"key2",filepath.Join(root,"B.mp3"),filepath.Join(root,"B.wav"),""}
 for _,p:=range []string{a.Playback,a.Wave,b.Playback,b.Wave}{write(t,p)}
 s:=fresh();obs:=map[string]observation{};now:=time.Now();three(t,s,[]row{a,b},root,obs,now)
 ra:=s.Records[identity(s.DeviceID,a)];rb:=s.Records[identity(s.DeviceID,b)]
 ra.MP3.SHA256=strings.Repeat("b",64);ra.MP3.ConfirmedOffset=ra.MP3.Size;ra.MP3.Receipt="test-verified-receipt"
 p:=plan(s);if len(p)!=2||p[0].RecordID!=rb.ID||p[0].Format!="mp3"||p[1].Format!="wav"{t.Fatal("global MP3 priority not enforced")}
 if e:=os.Remove(a.Playback);e!=nil{t.Fatal(e)}
 reconcile(s,[]row{a,b},root,now.Add(9*time.Second),obs,map[string]bool{},true,6*time.Second)
 if ra.MP3.Present||!verified(ra.MP3)||!ra.WAV.Present{t.Fatal("local missing lost receipt or other asset")}
 if e:=os.WriteFile(b.Playback,[]byte("changed bytes different size"),0600);e!=nil{t.Fatal(e)}
 reconcile(s,[]row{a,b},root,now.Add(12*time.Second),obs,map[string]bool{},true,6*time.Second)
 if stable(rb.MP3)||verified(rb.MP3){t.Fatal("modified source retained transfer proof")}
}
func TestDurabilityAndPrivacy(t *testing.T){
 dir:=t.TempDir();root:=temp(t);s,e:=loadState(dir);if e!=nil{t.Fatal(e)}
 r:=testRow(root);write(t,r.Playback);write(t,r.Wave);now:=time.Now();obs:=map[string]observation{}
 reconcile(s,[]row{r},root,now,obs,map[string]bool{r.Playback:true},true,6*time.Second)
 if len(snapshot(s,nil).Records)!=0{t.Fatal("unstable persisted")}
 three(t,s,[]row{r},root,obs,now.Add(3*time.Second));q:=snapshot(s,nil)
 if e=atomicJSON(filepath.Join(dir,"queue.json"),q);e!=nil{t.Fatal(e)}
 restored,e:=loadState(dir);if e!=nil||restored.DeviceID!=s.DeviceID||len(restored.Records)!=1{t.Fatal("restart state")}
 status:=summary(s,root,[]row{r},map[string]bool{},true,now);raw,_:=json.Marshal(status)
 if strings.Contains(string(raw),root)||strings.Contains(string(raw),"A_denoise")||strings.Contains(string(raw),s.DeviceID){t.Fatal("private data leaked in diagnostics")}
 if e=os.WriteFile(filepath.Join(dir,"queue.json"),[]byte("corrupt"),0600);e!=nil{t.Fatal(e)}
 if _,e=loadState(dir);e==nil{t.Fatal("corrupt state silently reset")}
}
func TestWriterHints(t *testing.T){
 root:=temp(t);f:=filepath.Join(root,"a.mp3");write(t,f);proc:=t.TempDir();base:=filepath.Join(proc,"100")
 for _,d:=range []string{"fd","fdinfo"}{if e:=os.MkdirAll(filepath.Join(base,d),0700);e!=nil{t.Fatal(e)}}
 if e:=os.Symlink(f,filepath.Join(base,"fd","3"));e!=nil{t.Fatal(e)}
 info:=filepath.Join(base,"fdinfo","3");if e:=os.WriteFile(info,[]byte("pos:\t0\nflags:\t0100001\n"),0600);e!=nil{t.Fatal(e)}
 w,ok:=writerHints(proc,root);if !ok||!w[f]{t.Fatal("writer not detected")}
 if e:=os.WriteFile(info,[]byte("flags:\t0100000\n"),0600);e!=nil{t.Fatal(e)}
 w,ok=writerHints(proc,root);if !ok||len(w)!=0{t.Fatal("read handle mistaken for writer")}
}
func TestFDUnknownAndIdentity(t *testing.T){
 root:=temp(t);r:=testRow(root);write(t,r.Playback);write(t,r.Wave);s:=fresh();obs:=map[string]observation{};now:=time.Now()
 for i:=0;i<4;i++{reconcile(s,[]row{r},root,now.Add(time.Duration(i)*3*time.Second),obs,map[string]bool{},false,6*time.Second)}
 if len(plan(s))!=0{t.Fatal("unavailable FD check incorrectly stable")}
 k:=identity(s.DeviceID,r);r.Key="assigned later";if identity(s.DeviceID,r)!=k{t.Fatal("identity changed with late filekey")}
}

func TestInterviewDenoiseSiblingAndDelayedWAVFallback(t *testing.T){
 root:=temp(t);r:=testRow(root);r.Playback=filepath.Join(root,"20261219120000_interview.wav");r.Wave=r.Playback
 write(t,r.Playback);s:=fresh();obs:=map[string]observation{};now:=time.Now()
 three(t,s,[]row{r},root,obs,now)
 if len(plan(s))!=0{t.Fatal("WAV planned before denoise grace period")}
 mp:=filepath.Join(root,"20261219120000_interview_denoise.mp3");write(t,mp)
 three(t,s,[]row{r},root,obs,now.Add(9*time.Second))
 rec:=s.Records[identity(s.DeviceID,r)]
 if rec.MP3==nil||rec.MP3.Path!=mp||len(plan(s))!=1||plan(s)[0].Format!="mp3"{t.Fatal("OEM denoise pair not preferred")}
 d:=&liveDisk{Queue:*s};rec.MP3.SHA256=strings.Repeat("a",64);rec.MP3.ConfirmedOffset=rec.MP3.Size;rec.MP3.Receipt="verified"
 if len(plan(liveTransferView(d,s)))!=0{t.Fatal("default uploaded optional WAV")}
 d.BackupOriginal=true
 if p:=plan(liveTransferView(d,s));len(p)!=1||p[0].Format!="wav"{t.Fatal("explicit original backup not eligible")}
 // A truly single-format recording remains eligible after bounded observation.
 if e:=os.Remove(mp);e!=nil{t.Fatal(e)}
 s=fresh();obs=map[string]observation{}
 for _,seconds:=range []int{0,30,60}{reconcile(s,[]row{r},root,now.Add(time.Duration(seconds)*time.Second),obs,map[string]bool{},true,6*time.Second)}
 if p:=plan(s);len(p)!=1||p[0].Format!="wav"{t.Fatal("single WAV fallback lost")}
}
func TestInterviewDenoiseSiblingSharedAndSymlinkRejected(t *testing.T){
 root:=temp(t);r:=testRow(root);r.Playback=filepath.Join(root,"20261219120000_interview.wav");r.Wave=r.Playback;write(t,r.Playback)
 mp:=interviewDenoisePath(r.Playback);if e:=os.Symlink(fixture(t,"outside.mp3"),mp);e!=nil{t.Fatal(e)}
 s:=fresh();three(t,s,[]row{r},root,map[string]observation{},time.Now())
 if s.Records[identity(s.DeviceID,r)].MP3!=nil{t.Fatal("accepted symlink outside volume")}
 if e:=os.Remove(mp);e!=nil{t.Fatal(e)};write(t,mp)
 other:=r;other.ID=2;other.Playback=mp;other.Wave=""
 s=fresh();three(t,s,[]row{r,other},root,map[string]observation{},time.Now())
 if len(plan(s))!=0||s.Records[identity(s.DeviceID,r)].Note!="shared_path"{t.Fatal("accepted ambiguous MP3 ownership")}
}
