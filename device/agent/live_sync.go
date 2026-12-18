package main

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "sort"
 "sync"
 "syscall"
 "time"
)

const liveMaxAudio int64 = 8 << 30
const liveMaxQueue int64 = 16 << 20

type liveView struct {
 State string `json:"state"`
 Message string `json:"message"`
 Recorder string `json:"recorder"`
 Ready bool `json:"ready"`
 Pending int `json:"pending"`
 Synced int `json:"synced"`
 Blocked int `json:"blocked"`
 Used int `json:"used_percent"`
 History bool `json:"history"`
 Current string `json:"current_format"`
 Offset int64 `json:"offset"`
 Size int64 `json:"size"`
 BackupOriginal bool `json:"backup_original"`
 BackupPending int `json:"backup_pending"`
}
type recordHeartbeat struct {
 Session string `json:"session"`
 Seq int64 `json:"seq"`
 State string `json:"state"`
}
type liveControl struct {
 mu sync.Mutex
 heartbeat recordHeartbeat
 previewEpoch uint64
 last, idleSince time.Time
 view liveView
 historyGeneration string
 retryGeneration string
 retryRequestedAt time.Time
 library deviceLibraryView
 fileRequest *fileRequest
}
func newLiveControl()*liveControl{return &liveControl{view:liveView{State:"starting",Message:"等待录音状态",Used:-1}}}
func(c *liveControl) update(h recordHeartbeat,now time.Time)error{
 if len(h.Session)<1||len(h.Session)>80||h.Seq<=0{return errors.New("invalid recorder heartbeat")}
 switch h.State{case "idle","recording","paused","saving","unknown":default:return errors.New("invalid recorder state")}
 c.mu.Lock();defer c.mu.Unlock()
 if h.Session==c.heartbeat.Session && h.Seq<=c.heartbeat.Seq{return nil}
 if h.State!="idle"{c.idleSince=time.Time{}}else if h.Session!=c.heartbeat.Session||c.heartbeat.State!="idle"||now.Sub(c.last)>3*time.Second||c.idleSince.IsZero(){c.idleSince=now}
 if h.Session!=c.heartbeat.Session||h.State!=c.heartbeat.State||now.Sub(c.last)>3*time.Second{c.previewEpoch++}
 c.heartbeat=h;c.last=now
 return nil
}
func(c *liveControl) recorder(now time.Time)(string,bool){
 c.mu.Lock();defer c.mu.Unlock()
 if c.last.IsZero()||now.Sub(c.last)>3*time.Second{return "unknown",false}
 if c.heartbeat.State!="idle"{return c.heartbeat.State,false}
 if c.idleSince.IsZero()||now.Sub(c.idleSince)<6*time.Second{return "saving",false}
 return "idle",true
}
func(c *liveControl) previewSession()(uint64,bool){
 c.mu.Lock();defer c.mu.Unlock()
 return c.previewEpoch,c.heartbeat.State=="recording"&&!c.last.IsZero()&&time.Since(c.last)<=3*time.Second
}
func(c *liveControl) status()liveView{c.mu.Lock();v:=c.view;c.mu.Unlock();v.Recorder,_=c.recorder(time.Now());return v}
func(c *liveControl) publish(v liveView){c.mu.Lock();c.view=v;c.mu.Unlock()}
func(c *liveControl) requestHistory(g string){c.mu.Lock();c.historyGeneration=g;c.mu.Unlock()}
func(c *liveControl) wantsHistory(g string)bool{c.mu.Lock();defer c.mu.Unlock();return c.historyGeneration==g}
func(c *liveControl) requestRetry(g string,now time.Time)bool{c.mu.Lock();defer c.mu.Unlock();if g==""||now.Sub(c.retryRequestedAt)<5*time.Second{return false};c.retryGeneration=g;c.retryRequestedAt=now;return true}
func(c *liveControl) takeRetry(g string)bool{c.mu.Lock();defer c.mu.Unlock();ok:=c.retryGeneration==g;c.retryGeneration="";return ok}
func retryBinding(ctx context.Context,c *uploadClient,device string)error{
 code,v,e:=devicePost(ctx,c,"/v2/device/status",device);if e!=nil{return e}
 if code!=200{return uploadStepError{"binding",requestFailure{code,code==408||code==429||code>=500}}}
 if !v.Bound||v.Device!=device{return errors.New("binding verification response mismatch")};return nil
}
func retryMessage(err error, next,timeNow time.Time)(string,string){code,msg:=liveDescribe(err);if next.After(timeNow){sec:=int((next.Sub(timeNow)+time.Second-1)/time.Second);msg+=fmt.Sprintf(" · %d 秒后重试",sec)};return code,msg}
func recorderMessage(s string)string{
 switch s{case "recording":return "录音中，暂缓同步";case "paused":return "录音已暂停，等待录音完成";case "saving":return "等待录音保存及文件稳定";default:return "录音状态未确认，安全暂停同步"}
}

type liveDisk struct {
 Version int `json:"version"`
 Origin string `json:"origin"`
 Generation string `json:"generation"`
 Started int64 `json:"started_ns"`
 OldIDs map[int64]bool `json:"historical_rows"`
 OldPaths map[string]bool `json:"historical_paths"`
 History bool `json:"history"`
 Queue state `json:"queue"`
 BackupOriginal bool `json:"backup_original"`
}
func liveLoad(path string,b managedDisk)(*liveDisk,error){
 st,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>liveMaxQueue{return nil,errors.New("unsafe live queue")}
 raw,e:=os.ReadFile(path);if e!=nil{return nil,e}
 var d liveDisk
 if e=json.Unmarshal(raw,&d);e!=nil{return nil,e}
 if d.Version!=1||d.Origin!=b.Origin||d.Generation!=b.Generation||d.Started<=0||d.OldIDs==nil||d.OldPaths==nil||d.Queue.DeviceID!=b.Device||d.Queue.Schema!=schema||d.Queue.Records==nil{return nil,errors.New("wrong live queue identity")}
 for k,r:=range d.Queue.Records{
  if r==nil||r.ID!=k||!validHex(k,32)||r.OEMID<=0||r.MP3==nil&&r.WAV==nil{return nil,errors.New("damaged live queue")}
  for _,a:=range []*asset{r.MP3,r.WAV}{
   if a==nil{continue}
   if a.Size<=0||a.Size>liveMaxAudio||a.ConfirmedOffset<0||a.ConfirmedOffset>a.Size||(a.SHA256!=""&&!validDigest(a.SHA256))||(a.ConfirmedOffset>0&&!validDigest(a.SHA256))||(a.Receipt!=""&&(!verified(a)||!validHex(a.Receipt,32))){return nil,errors.New("damaged live receipt")}
  }
 }
 return &d,nil
}
func liveSave(path string,d *liveDisk)error{
 b,e:=json.Marshal(d);if e!=nil{return e}
 if int64(len(b))*2>liveMaxQueue{return errors.New("live queue capacity reached; retained")}
 return atomicJSON(path,d)
}
func primaryAsset(r *record)*asset{if r==nil{return nil};if r.MP3!=nil{return r.MP3};return r.WAV}
func liveComplete(r *record)bool{return verified(primaryAsset(r))}
func liveFullyComplete(d *liveDisk,r *record)bool{return liveComplete(r)&&(!d.BackupOriginal||r.MP3==nil||r.WAV==nil||verified(r.WAV))}
func liveTransferView(d *liveDisk,s *state)*state{
 if d.BackupOriginal{return s}
 v:=&state{s.Schema,s.DeviceID,map[string]*record{}}
 for k,r:=range s.Records{cp:=*r;if cp.MP3!=nil{cp.WAV=nil};v.Records[k]=&cp}
 return v
}
// Baselines identify pre-existing OEM rows and every existing audio path.
// Device wall time can jump backwards on Wi-Fi/NTP or at reboot. Absolute
// modification time is therefore NOT evidence that a new row is historical.
// Require a row beyond the captured OEM high-water mark AND new canonical paths.
// File size/mtime still determine stability and detect changes during transfer.
func liveBaselineMax(d *liveDisk)int64{
 var max int64
 for id,old:=range d.OldIDs{if old&&id>max{max=id}}
 return max
}
func liveAdmission(d *liveDisk,r *record,max int64)string{
 if !d.History{
  if d.OldIDs[r.OEMID]||r.OEMID<=max{return "historical_row"}
  for _,a:=range []*asset{r.MP3,r.WAV}{if a!=nil&&d.OldPaths[a.Path]{return "historical_path"}}
 }
 if r.Type<0||r.Type>32||r.OEMID<=0||len(r.Created)>128||!r.Indexed||r.Note!=""||r.Created==""{return "metadata"}
 a:=primaryAsset(r)
 if a==nil||!a.Present||a.Size<=0||a.Size>liveMaxAudio{return "missing_audio"}
 if r.MP3!=nil&&format(r.MP3.Path)!="mp3"||r.WAV!=nil&&format(r.WAV.Path)!="wav"{return "invalid_audio"}
 if !stable(a){return "observing"}
 return "eligible"
}
func livePairMatches(a,b *record)bool{
 if a==nil||b==nil||a.Type!=b.Type||!sameSyncFile(primaryAsset(a),primaryAsset(b)){return false}
 return true
}
type liveScanStats struct{
 Historical, Observing, Blocked, Eligible, ClockEarlier int
}
func liveSelectDetailed(d *liveDisk,seen *state)(*state,bool,liveScanStats){
 view:=&state{schema,d.Queue.DeviceID,map[string]*record{}}
 changed:=false;stats:=liveScanStats{};max:=liveBaselineMax(d)
 for k,r:=range seen.Records{
  prev:=d.Queue.Records[k]
  if prev!=nil{
   if prev.Note==cloudDeletedNote||prev.Note==localDeletedNote{continue}
   // Keep optional WAV metadata when it arrives after the primary. Do not
   // let an unstable or missing original block MP3 synchronization.
   if prev.MP3!=nil&&r.WAV!=nil&&stable(r.WAV){
    if prev.WAV==nil{prev.WAV=r.WAV;changed=true}else if !verified(prev.WAV)&&prev.WAV.ConfirmedOffset==0&&prev.WAV.Receipt==""&&prev.WAV.Status!="needs_recheck"{if !sameSyncFile(prev.WAV,r.WAV)||prev.WAV.Status!="stable_candidate"{prev.WAV=r.WAV;changed=true}}
   }
   if prev.Name!=r.Name&&r.Name!=""{prev.Name=r.Name;changed=true}
   if liveFullyComplete(d,prev){continue}
   if prev.Note!=""||primaryAsset(prev).Status=="needs_recheck"||!r.Indexed||r.Note!=""||!livePairMatches(prev,r){stats.Blocked++;continue}
   if !stable(primaryAsset(r)){stats.Observing++;continue}
   if liveComplete(prev)&&prev.MP3!=nil&&prev.WAV!=nil&&!verified(prev.WAV){
    if !stable(r.WAV)||!sameSyncFile(prev.WAV,r.WAV)||prev.WAV.Status=="needs_recheck"{continue}
   }
   if prev.MP3!=nil&&prev.WAV!=nil&&!verified(prev.WAV)&&(!stable(r.WAV)||!sameSyncFile(prev.WAV,r.WAV)){cp:=*prev;cp.WAV=nil;view.Records[k]=&cp}else{view.Records[k]=prev};stats.Eligible++
   continue
  }
  switch liveAdmission(d,r,max){
  case "eligible":
   d.Queue.Records[k]=r;view.Records[k]=r;changed=true;stats.Eligible++
   if primaryAsset(r).Modified<d.Started||(r.WAV!=nil&&r.WAV.Modified<d.Started){stats.ClockEarlier++}
  case "historical_row","historical_path":stats.Historical++
  case "observing":stats.Observing++
  default:stats.Blocked++
  }
 }
 for k,r:=range d.Queue.Records{if !liveComplete(r)&&r.Note!=cloudDeletedNote&&r.Note!=localDeletedNote&&seen.Records[k]==nil{stats.Blocked++}}
 return view,changed,stats
}
func liveSelect(d *liveDisk,seen *state)(*state,bool,int){
 view,changed,stats:=liveSelectDetailed(d,seen);return view,changed,stats.Blocked
}
func liveDirectory(root,g string)(string,error){
 if !validHex(g,16){return "",errors.New("invalid queue generation")}
 base:=filepath.Join(root,"live-queues")
 for _,d:=range []string{base,filepath.Join(base,g)}{
  if e:=os.Mkdir(d,0700);e!=nil&&!errors.Is(e,os.ErrExist){return "",e}
  if e:=privateDir(d);e!=nil{return "",e}
 }
 return filepath.Join(base,g,"queue.json"),nil
}
func liveDescribe(e error)(string,string){
 if errors.Is(e,errRecordingBusy){return "recording_guard","录音或文件写入检查未通过，暂缓同步"}
 if errors.Is(e,errSourceChanged){return "source_changed","文件已变化，保留队列，等待检查"}
 var f requestFailure
 if errors.As(e,&f){
  step,_:=uploadHTTPStage(e);stage:=map[string]string{"binding":"绑定核验","register":"录音登记","status":"进度查询","chunk":"音频传输","commit":"文件验证"}[step];if stage==""{stage="同步"}
  prefix:=fmt.Sprintf("%s HTTP %d：",stage,f.status)
  switch f.status{case 401:return "auth",prefix+"认证未通过，保留绑定";case 403:return "auth",prefix+"请求被拒绝，保留队列";case 409:return "conflict",prefix+"文件状态冲突，等待核对";case 413:return "request_size",prefix+"上传大小受限";case 429:return "rate_limit",prefix+"服务器限流";case 507:return "server_storage",prefix+"服务器存储不足"}
  return "server_error",prefix+"服务器请求未成功"
 }
 if errors.Is(e,context.Canceled)||errors.Is(e,context.DeadlineExceeded)||errors.Is(e,errSyncOffline)||e.Error()=="HTTPS request failed"{return "network","服务器暂不可达，队列保留"}
 return "error","同步未确认，队列保留并重试"
}
type liveMetadata struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Type int `json:"record_type"`
 Created string `json:"created"`
 Name string `json:"name,omitempty"`
 Primary string `json:"primary_format,omitempty"`
}
func liveRegister(ctx context.Context,c *uploadClient,device string,r *record)error{
 a:=primaryAsset(r);if a==nil||!a.Present||format(a.Path)==""{return errors.New("record primary audio unavailable")}
 data,e:=json.Marshal(liveMetadata{device,r.ID,r.Type,r.Created,r.Name,format(a.Path)});if e!=nil{return e}
 req,e:=http.NewRequestWithContext(ctx,"POST",c.base+"/v3/sync/record",bytes.NewReader(data));if e!=nil{return e}
 req.Header.Set("Content-Type","application/json");req.Header.Set("Authorization","Bearer "+c.token)
 res,e:=c.client.Do(req);if e!=nil{if ctx.Err()!=nil{return ctx.Err()};return errSyncOffline}
 defer res.Body.Close()
 if res.StatusCode!=200{return uploadStepError{"register",requestFailure{res.StatusCode,res.StatusCode==408||res.StatusCode==409||res.StatusCode==429||res.StatusCode>=500}}}
 var reply struct{Record string `json:"record_id"`}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,8193));if e!=nil||len(raw)>8192||json.Unmarshal(raw,&reply)!=nil||reply.Record!=r.ID{return errors.New("invalid live record acknowledgement")}
 return nil
}
func(m *managedService) bindingSnapshot()(managedDisk,bool){
 m.mu.Lock();defer m.mu.Unlock()
 return m.disk,m.disk.Token!=""&&m.disk.Pending==nil&&m.phase!="unbinding"&&m.phase!="migrating"&&!m.migrationBlocked
}
func(m *managedService) liveWorker(db,sqlite,rootArg,proc string,out io.Writer){
 var d *liveDisk
 var path string
 var client *uploadClient
 var prevBinding managedDisk
 var wasBound bool
 var root string
 var identity os.FileInfo
 obs:=map[string]observation{}
 registered:=map[string]bool{}
 schedule:=transferSchedule{}
 var lastLog string
 var lastScanLog string
 librarySync:=librarySyncState{}
 files:=remoteFileCache{}
 var candidates []candidate
 blocked:=0
 defer func(){if client!=nil{client.close()}}()
 publish:=func(code,msg string,ready bool){
  v:=liveView{State:code,Message:msg,Ready:ready,Blocked:blocked,Used:-1}
  if d!=nil{v.History=d.History;v.BackupOriginal=d.BackupOriginal;for _,r:=range d.Queue.Records{if r.Note==cloudDeletedNote||r.Note==localDeletedNote{continue};if remote,ok:=files.entries[r.ID];ok&&(remote.CloudState=="complete"||remote.CloudState=="mp3_ready")&&remote.CloudDeleted==0{v.Synced++}else{v.Pending++};if d.BackupOriginal&&r.MP3!=nil&&r.WAV!=nil&&!verified(r.WAV){v.BackupPending++}}}
  if len(candidates)>0{a:=candidates[0];v.Current=a.Format;v.Offset=a.Asset.ConfirmedOffset;v.Size=a.Asset.Size}
  if root!=""{var st syscall.Statfs_t;if syscall.Statfs(root,&st)==nil&&st.Blocks>0{v.Used=int(100*(1-float64(st.Bavail)/float64(st.Blocks)))}}
  m.live.publish(v)
  if code!=lastLog{fmt.Fprintf(out,"%s LIVE_STATE %s pending=%d synced=%d blocked=%d\n",time.Now().Format(time.RFC3339Nano),code,v.Pending,v.Synced,v.Blocked);lastLog=code}
 }
 for {
  if m.ctx.Err()!=nil{return}
  delay:=3*time.Second
  func(){
   m.migrationGate.Lock();defer m.migrationGate.Unlock()
   m.mu.Lock();paused:=m.phase=="migrating"||m.migrationBlocked;m.mu.Unlock()
   if paused{return}
   b,bound:=m.bindingSnapshot()
   if !bound{
    if client!=nil{client.close();client=nil}
    d=nil;path="";obs=map[string]observation{};candidates=nil;blocked=0;files=remoteFileCache{}
    if wasBound {m.live.resetLibrary();wasBound=false}
    // Local read-only index is independent of account and network. Keep the
    // previous valid snapshot while recording or during a temporary IO error.
    var err error
    if root=="" {root,err=filepath.EvalSymlinks(rootArg);if err==nil{identity,err=os.Stat(root)};if err!=nil||identity==nil||!identity.IsDir(){root="";publish("volume","录音存储不可用",false);return}}
    _,idle:=m.live.recorder(time.Now())
    if idle&&recordingGuard(proc,root,identity)(){
     rows,err:=readRows(m.ctx,db,sqlite)
     if err==nil{
      writers,ok:=writerHints(proc,root)
      if ok&&len(writers)==0&&recordingGuard(proc,root,identity)(){
       seen:=&state{schema,b.Device,map[string]*record{}}
       reconcile(seen,rows,root,time.Now(),obs,writers,true,6*time.Second)
       m.live.librarySet(makeDeviceLibrary(seen,nil,files))
      }
     } else {m.live.libraryMessage("本机录音索引暂不可用，稍后重试")}
    }
    publish("unbound","未绑定服务器，录音保留在本机",m.live.libraryStatus().Ready);return
   }
   if !wasBound||b.Generation!=prevBinding.Generation||b.Origin!=prevBinding.Origin||b.Token!=prevBinding.Token{
    if client!=nil{client.close();client=nil}
    d=nil;path="";obs=map[string]observation{};registered=map[string]bool{};schedule=transferSchedule{};librarySync=librarySyncState{};files=remoteFileCache{};m.live.resetLibrary();blocked=0;candidates=nil;prevBinding=b;wasBound=true
   }
   var e error
   if root==""{root,e=filepath.EvalSymlinks(rootArg);if e!=nil{root="";publish("volume","录音存储不可用",false);return};identity,e=os.Stat(root);if e!=nil||!identity.IsDir(){root="";publish("volume","录音存储不可用",false);return}}
   guard:=func()bool{
    cur,ok:=m.bindingSnapshot();if !ok||cur.Generation!=b.Generation||cur.Token!=b.Token||cur.Origin!=b.Origin{return false}
    _,idle:=m.live.recorder(time.Now());if !idle{return false}
    return recordingGuard(proc,root,identity)()
   }
   rs,idle:=m.live.recorder(time.Now())
   if !idle{obs=map[string]observation{};librarySync.absentSince=nil;publish(rs,recorderMessage(rs),d!=nil);return}
   if !guard(){obs=map[string]observation{};librarySync.absentSince=nil;publish("writer_guard","文件写入或检查未完成，暂缓同步",d!=nil);return}
   if path==""{
    path,e=liveDirectory(m.root,b.Generation);if e!=nil{path="";publish("storage","同步队列目录不可用",false);return}
   }
   if d==nil{
    d,e=liveLoad(path,b)
    if errors.Is(e,os.ErrNotExist){
     rows,er:=readRows(m.ctx,db,sqlite);if er!=nil{publish("index","无法读取录音索引，等待重试",false);return}
     ids,paths,er:=newSampleBase(rows,root);if er!=nil||!guard(){publish("baseline","正在等待安全建立初始基线",false);return}
     next:=&liveDisk{1,b.Origin,b.Generation,time.Now().UnixNano(),ids,paths,false,state{schema,b.Device,map[string]*record{}},false}
     if er=liveSave(path,next);er!=nil{publish("storage","无法保存同步基线",false);return}
     d=next
     fmt.Fprintf(out,"%s LIVE_BASELINE historical_rows=%d\n",time.Now().Format(time.RFC3339Nano),len(ids))
    }else if e!=nil{d=nil;publish("queue_error","同步队列异常，原文件保留，请检查",false);return}
   }
   if m.live.wantsHistory(b.Generation)&&!d.History{
    d.History=true;if e=liveSave(path,d);e!=nil{d.History=false;publish("storage","历史同步设置无法保存",true);return}
   }
   rows,e:=readRows(m.ctx,db,sqlite);if e!=nil{obs=map[string]observation{};librarySync.absentSince=nil;publish("index","无法读取录音索引，等待重试",true);return}
   w,ok:=writerHints(proc,root)
   if !ok||len(w)>0||!guard(){obs=map[string]observation{};librarySync.absentSince=nil;publish("writer_guard","文件仍在写入，暂缓同步",true);return}
   seen:=&state{schema,b.Device,map[string]*record{}}
   reconcile(seen,rows,root,time.Now(),obs,w,ok,6*time.Second)
   if !guard(){obs=map[string]observation{};publish("writer_guard","录音状态已变化，暂缓同步",true);return}
   elig,changed,scan:=liveSelectDetailed(d,seen);blocked=scan.Blocked
   scanLog:=fmt.Sprintf("indexed=%d baseline_max=%d excluded_history=%d observing=%d eligible=%d blocked=%d earlier_clock=%d",len(seen.Records),liveBaselineMax(d),scan.Historical,scan.Observing,scan.Eligible,scan.Blocked,scan.ClockEarlier)
   if scanLog!=lastScanLog{fmt.Fprintf(out,"%s LIVE_SCAN %s\n",time.Now().Format(time.RFC3339Nano),scanLog);lastScanLog=scanLog}
   if changed{
    if e=liveSave(path,d);e!=nil{d=nil;publish("storage","无法保存新录音队列，暂停同步",false);return}
    fmt.Fprintf(out,"%s LIVE_QUEUE records=%d\n",time.Now().Format(time.RFC3339Nano),len(d.Queue.Records))
   }
   // Poll metadata on the same serial worker, before any upload. A server
   // without library endpoints remains compatible with the accepted LAN fixture.
   m.live.librarySet(makeDeviceLibrary(seen,d,files))
   if client==nil{client,e=m.dial(b.Origin,b.Token);if e!=nil{files.fresh=false;m.live.librarySet(makeDeviceLibrary(seen,d,files));publish("tls","服务器证书或地址不可用，文件保留",true);return}}
   if e=librarySync.tick(m.ctx,client,b,d,seen,root,path,guard,time.Now());e!=nil{
    // Advisory sync failures never block the existing receipt-based upload.
    // A failed tombstone save is an exception: retain the queue and reload.
    if errors.Is(e,errCloudTombstoneSave){d=nil;publish("storage","无法保存云端删除状态，暂停同步",false);return}
    if !guard(){return}
   }
   if !guard(){return}
   files.step(m.ctx,client,b.Device,time.Now())
   m.processFile(m.ctx,b,client,d,seen,path,&files,guard)
   m.live.librarySet(makeDeviceLibrary(seen,d,files))
   if !guard(){return}
   for id,r:=range elig.Records{if r.Note==cloudDeletedNote||r.Note==localDeletedNote{delete(elig.Records,id)}}
   elig=liveTransferView(d,elig)
   candidates=plan(elig)
   // No WAV from an older record may overtake any pending MP3, even one
   // temporarily awaiting reobservation. Permanently changed files are excluded.
   if len(candidates)>0&&candidates[0].Format=="wav"&&elig.Records[candidates[0].RecordID].MP3!=nil{
    for _,r:=range d.Queue.Records{if r.Note==""&&r.MP3!=nil&&r.MP3.Status!="needs_recheck"&&!verified(r.MP3)&&seen.Records[r.ID]!=nil&&livePairMatches(r,seen.Records[r.ID]){publish("waiting_files","等待其他 MP3 优先处理",true);return}}
   }
   if len(candidates)==0{
    if scan.Observing>0{publish("observing",fmt.Sprintf("检测到 %d 条录音，等待文件稳定",scan.Observing),true)}else if blocked>0{publish("source_changed","部分录音缺失、变化或格式异常，请检查",true)}else if len(d.Queue.Records)>0{publish("idle","后台已就绪 · 等待新录音",true)}else{publish("idle","后台已就绪 · 仅同步新录音",true)}
    return
   }
   if client==nil{client,e=m.dial(b.Origin,b.Token);if e!=nil{publish("tls","服务器证书或地址不可用，文件保留",true);return}}
   item:=candidates[0];r:=elig.Records[item.RecordID]
   if m.live.takeRetry(b.Generation){schedule.next=time.Time{};schedule.blocked=false}
   if schedule.blocked||time.Now().Before(schedule.next){if schedule.lastError!=nil{code,msg:=retryMessage(schedule.lastError,schedule.next,time.Now());publish(code,msg,true)};return}
   publish("uploading","正在同步 "+item.Format,true)
   ran,er:=schedule.tick(time.Now(),func()error{
    if libraryHTTP(schedule.lastError,401)||libraryHTTP(schedule.lastError,403){
     if e:=guarded(m.ctx,guard,func(ctx context.Context)error{return retryBinding(ctx,client,b.Device)});e!=nil{return e}
    }
    if !registered[r.ID]{
     if e:=guarded(m.ctx,guard,func(ctx context.Context)error{return liveRegister(ctx,client,b.Device,r)});e!=nil{return e}
     registered[r.ID]=true
    }
    return transferOne(m.ctx,client,elig,root,guard,func(*state)error{return liveSave(path,d)})
   })
   if ran&&er!=nil{
    if libraryHTTP(er,410){
     if e=suppressCloudRecord(d,path,r.ID);e!=nil{d=nil;publish("storage","无法保存云端删除状态，暂停同步",false);return}
     schedule=transferSchedule{};candidates=nil
     publish("idle","云端录音已删除，本地录音保留",true);return
    }
    if libraryHTTP(er,401)||libraryHTTP(er,403){delete(registered,r.ID)}
    code,msg:=retryMessage(er,schedule.next,time.Now())
    if item.Format=="wav"&&r.MP3!=nil{msg="原始录音备份："+msg}
    if errors.Is(er,errSourceChanged){obs=map[string]observation{};if item.Asset==primaryAsset(r){if saved:=d.Queue.Records[r.ID];saved!=nil{saved.Note="source_changed"}};if e=liveSave(path,d);e!=nil{d=nil;publish("storage","队列保存失败，暂停同步",false);return}}
    publish(code,msg,true)
    stage,status:=uploadHTTPStage(er);if stage==""{stage="local"}
    fmt.Fprintf(out,"%s LIVE_RETRY reason=%s stage=%s http=%d retry_after_s=%d row=%d format=%s\n",time.Now().Format(time.RFC3339Nano),code,stage,status,int(time.Until(schedule.next)/time.Second),r.OEMID,item.Format)
   }else if ran{
    delay=20*time.Millisecond
    if verified(item.Asset)||item.Asset.ConfirmedOffset<=chunkSize||item.Asset.ConfirmedOffset%(8<<20)==0 {fmt.Fprintf(out,"%s LIVE_PROGRESS row=%d format=%s offset=%d size=%d verified=%t\n",time.Now().Format(time.RFC3339Nano),r.OEMID,item.Format,item.Asset.ConfirmedOffset,item.Asset.Size,verified(item.Asset))}
    publish("uploading","同步进度已保存",true)
   }
  }()
  // Bounded, serial per-device worker; no goroutine per file.
  select{case <-m.ctx.Done():return;case <-time.After(delay):}
 }
}

// Stable ordering for redacted diagnostics if needed by UI tests.
func liveRecordIDs(d *liveDisk)[]string{v:=make([]string,0,len(d.Queue.Records));for k:=range d.Queue.Records{v=append(v,k)};sort.Strings(v);return v}
