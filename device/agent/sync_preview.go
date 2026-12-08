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
 "time"
)

const syncLimit = 2
type syncPermit struct {
 Version int `json:"version"`
 Device string `json:"device"`
 Session string `json:"session"`
 Pairs []realAllow `json:"pairs"`
}
type syncRequest struct {
 Session string `json:"session"`
 Pair realAllow `json:"pair"`
}
type syncDisk struct {
 Version int `json:"version"`
 Origin string `json:"origin"`
 Generation string `json:"generation"`
 Session string `json:"session"`
 Started int64 `json:"started_ns"`
 OldIDs map[int64]bool `json:"historical_rows"`
 OldPaths map[string]bool `json:"historical_paths"`
 Queue state `json:"queue"`
 Phase string `json:"phase"`
}
var errSyncOffline = errors.New("sync preview HTTPS unavailable")
func syncPath(dir string)string{return filepath.Join(dir,"sync.json")}
func saveSync(dir string,s *syncDisk)error{return atomicJSON(syncPath(dir),s)}
func loadSync(dir string)(*syncDisk,error){
 if e:=privateDir(dir);e!=nil{return nil,e}
 p:=syncPath(dir);fi,e:=os.Lstat(p)
 if e!=nil||!fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>4*1024*1024{return nil,errors.New("invalid private sync queue; no reset")}
 raw,e:=os.ReadFile(p);if e!=nil{return nil,e}
 var s syncDisk
 if e=json.Unmarshal(raw,&s);e!=nil{return nil,e}
 if s.Version!=1||s.Started<=0||s.OldIDs==nil||s.OldPaths==nil||!validHex(s.Session,16)||!validHex(s.Generation,16)||s.Queue.Schema!=schema||!validHex(s.Queue.DeviceID,16)||s.Queue.Records==nil||len(s.Queue.Records)>syncLimit{return nil,errors.New("invalid sync queue")}
 for id,r:=range s.Queue.Records{
  if r==nil||r.ID!=id||!newSyncRecord(&s,r)||!validDigest(r.MP3.SHA256)||!validDigest(r.WAV.SHA256){return nil,errors.New("invalid sync record; queue preserved")}
  for _,a:=range []*asset{r.MP3,r.WAV}{
   if a.ConfirmedOffset<0||a.ConfirmedOffset>a.Size||(a.Receipt!=""&&(!verified(a)||!validHex(a.Receipt,32))){return nil,errors.New("invalid durable progress")}
  }
 }
 return &s,nil
}
func initSync(ctx context.Context,dir,managed,origin,db,sqlite,root,proc string,out io.Writer)error{
 if e:=privateDir(dir);e!=nil{return e}
 l,e:=lock(dir);if e!=nil{return e};defer l.Close()
 for _,n:=range []string{"sync.json","permit.json"}{if _,e=os.Lstat(filepath.Join(dir,n));!errors.Is(e,os.ErrNotExist){return errors.New("fresh sync directory required")}}
 b,e:=realBinding(managed,origin);if e!=nil{return e}
 root,e=filepath.EvalSymlinks(root);if e!=nil{return e}
 ri,e:=os.Stat(root);if e!=nil||!ri.IsDir(){return errors.New("recording volume unavailable")}
 idle:=recordingGuard(proc,root,ri);if !idle(){return errRecordingBusy}
 rows,e:=readRows(ctx,db,sqlite);if e!=nil{return e}
 old,paths,e:=newSampleBase(rows,root);if e!=nil{return e}
 if !idle(){return errRecordingBusy}
 session,e:=randomHex(16);if e!=nil{return e}
 s:=&syncDisk{1,origin,b.Generation,session,time.Now().UnixNano(),old,paths,state{schema,b.Device,map[string]*record{}},"new"}
 if e=saveSync(dir,s);e!=nil{return e}
 if e=atomicJSON(filepath.Join(dir,"permit.json"),syncPermit{1,b.Device,session,[]realAllow{}});e!=nil{return e}
 fmt.Fprintln(out,"PASS: durable new-recording baseline; historical audio excluded; no audio read")
 return nil
}
func newSyncRecord(s *syncDisk,r *record)bool{
 return r!=nil&&validHex(r.ID,32)&&r.OEMID>0&&!s.OldIDs[r.OEMID]&&r.Type!=7&&r.Indexed&&r.Note==""&&r.Created!=""&&stable(r.MP3)&&stable(r.WAV)&&r.MP3.Path!=r.WAV.Path&&format(r.MP3.Path)=="mp3"&&format(r.WAV.Path)=="wav"&&!s.OldPaths[r.MP3.Path]&&!s.OldPaths[r.WAV.Path]&&r.MP3.Modified>=s.Started&&r.WAV.Modified>=s.Started&&r.MP3.Size>0&&r.WAV.Size>0&&r.MP3.Size<=sampleLimit&&r.WAV.Size<=sampleLimit
}
func sameSyncFile(a,b *asset)bool{return a!=nil&&b!=nil&&a.Path==b.Path&&a.Size==b.Size&&a.Modified==b.Modified}
func syncReady(s *syncDisk,seen *state)([]*record,*state,error){
 var fresh []*record
 eligible:=&state{schema,s.Queue.DeviceID,map[string]*record{}}
 for k,r:=range seen.Records{
  if prev:=s.Queue.Records[k];prev!=nil{
   if !r.Indexed||r.Note!=""||!sameSyncFile(prev.MP3,r.MP3)||!sameSyncFile(prev.WAV,r.WAV){return nil,nil,errors.New("queued recording changed or disappeared; no further transfers")}
   if stable(r.MP3)&&stable(r.WAV){eligible.Records[k]=prev}
   continue
  }
  if newSyncRecord(s,r){fresh=append(fresh,r)}
 }
 for k:=range s.Queue.Records{if seen.Records[k]==nil{return nil,nil,errors.New("queued recording no longer indexed; no upload")}}
 if len(s.Queue.Records)+len(fresh)>syncLimit{return nil,nil,errors.New("more than two new recordings; no further samples admitted")}
 sort.Slice(fresh,func(i,j int)bool{return fresh[i].OEMID<fresh[j].OEMID})
 return fresh,eligible,nil
}
func syncAllow(s *syncDisk,r *record)(realAllow,error){
 return realAllowed(realPrepared{s.Origin,s.Generation,state{schema,s.Queue.DeviceID,map[string]*record{r.ID:r}}})
}
func syncAdmit(ctx context.Context,c *uploadClient,s *syncDisk,r *record)error{
 pair,e:=syncAllow(s,r);if e!=nil{return e}
 raw,e:=json.Marshal(syncRequest{s.Session,pair});if e!=nil{return e}
 req,e:=http.NewRequestWithContext(ctx,"POST",c.base+"/preview/sync/admit",bytes.NewReader(raw));if e!=nil{return e}
 req.Header.Set("Authorization","Bearer "+c.token)
 req.Header.Set("Content-Type","application/json")
 req.Header.Set("Accept","application/json")
 res,e:=c.client.Do(req);if e!=nil{if ctx.Err()!=nil{return ctx.Err()};return errSyncOffline}
 defer res.Body.Close()
 if res.StatusCode!=200{return requestFailure{res.StatusCode,res.StatusCode>=500||res.StatusCode==429}}
 var reply struct{Session string `json:"session"`;Record string `json:"record"`}
 body,e:=io.ReadAll(io.LimitReader(res.Body,16385));if e!=nil||len(body)>16384{return errors.New("invalid admission reply")}
 if e=json.Unmarshal(body,&reply);e!=nil||reply.Session!=s.Session||reply.Record!=r.ID{return errors.New("admission acknowledgement mismatch")}
 return nil
}
func runSyncPhase(ctx context.Context,dir,managed,origin,db,sqlite,root,proc,phase string,out io.Writer)error{
 if e:=privateDir(dir);e!=nil{return e}
 l,e:=lock(dir);if e!=nil{return e};defer l.Close()
 s,e:=loadSync(dir);if e!=nil{return e}
 expected:=map[string]string{"checkpoint":"new","offline":"checkpoint","finish":"offline"}
 if expected[phase]==""||s.Phase!=expected[phase]||s.Origin!=origin{return errors.New("unexpected durable sync phase; no reset")}
 b,e:=realBinding(managed,origin);if e!=nil||s.Queue.DeviceID!=b.Device||s.Generation!=b.Generation{return errors.New("binding changed; no uploads")}
 root,e=filepath.EvalSymlinks(root);if e!=nil{return e}
 ri,e:=os.Stat(root);if e!=nil||!ri.IsDir(){return errors.New("recording volume unavailable")}
 idle:=recordingGuard(proc,root,ri)
 sameBinding:=func()bool{d,e:=realBinding(managed,origin);return e==nil&&d.Token==b.Token&&d.Device==b.Device&&d.Generation==b.Generation}
 guard:=func()bool{return sameBinding()&&idle()}
 m:=&managedService{root:managed};c,e:=m.previewClient(origin,b.Token);if e!=nil{return e};defer c.close()
 obs:=map[string]observation{}
 admitted:=map[string]bool{}
 retries:=transferSchedule{}
 if phase=="checkpoint"{fmt.Fprintln(out,"READY 1/2: record one normal 10-second sample, then STOP and save")}
 if phase=="offline"{fmt.Fprintln(out,"READY 2/2: server offline. Record one more normal 10-second sample, then STOP and save")}
 if phase=="finish"{fmt.Fprintln(out,"RESUMING: reload persistent queue; rediscover stable sources and server offsets")}
 for{
  if !sameBinding(){return errors.New("binding changed; no uploads")}
  if e=ctx.Err();e!=nil{return e}
  rows,e:=readRows(ctx,db,sqlite)
  if e!=nil{obs=map[string]observation{};time.Sleep(3*time.Second);continue}
  seen:=&state{schema,s.Queue.DeviceID,map[string]*record{}}
  w,ok:=writerHints(proc,root);reconcile(seen,rows,root,time.Now(),obs,w,ok,6*time.Second)
  if !guard(){time.Sleep(3*time.Second);continue}
  fresh,eligible,e:=syncReady(s,seen);if e!=nil{return e}
  if phase=="checkpoint"&&len(s.Queue.Records)+len(fresh)>1{return errors.New("record only first sample until second READY")}
  for _,r:=range fresh{
   for _,a:=range []*asset{r.MP3,r.WAV}{
    e=guarded(ctx,guard,func(ctx context.Context)error{
     f,e:=openSource(root,a);if e!=nil{return e};defer f.Close()
     h,e:=hashSource(ctx,f,a);if e!=nil{return e};if !sourceStillMatches(root,a,f){return errSourceChanged};a.SHA256=h;return nil
    });if e!=nil{return e}
   }
   s.Queue.Records[r.ID]=r
   if e=saveSync(dir,s);e!=nil{return e}
   eligible.Records[r.ID]=r
   fmt.Fprintf(out,"QUEUED: new recording %d/%d; MP3 %d bytes; WAV %d bytes; durable queue\n",len(s.Queue.Records),syncLimit,r.MP3.Size,r.WAV.Size)
  }
  if phase=="offline"{
   if len(s.Queue.Records)==syncLimit&&len(eligible.Records)==syncLimit{
    for _,r:=range eligible.Records{
     if r.MP3.ConfirmedOffset!=0{continue}
     e=guarded(ctx,guard,func(ctx context.Context)error{return syncAdmit(ctx,c,s,r)})
     if !errors.Is(e,errSyncOffline){if e==nil{return errors.New("expected server offline but admission succeeded")};return e}
     s.Phase="offline";if e=saveSync(dir,s);e!=nil{return e}
     fmt.Fprintln(out,"PASS: OFFLINE_QUEUE_PERSISTED; second recording saved through actual HTTPS connection failure")
     return nil
    }
    return errors.New("offline checkpoint inconsistent")
   }
  }else{
   // After the offline run, wait for both sources to be stable again; all MP3s take priority.
   if phase=="finish"&&len(eligible.Records)!=syncLimit{select{case <-ctx.Done():return ctx.Err();case <-time.After(3*time.Second):};continue}
   candidates:=plan(eligible)
   if len(candidates)>0{
    item:=candidates[0];r:=eligible.Records[item.RecordID]
    ran,err:=retries.tick(time.Now(),func()error{
     if !admitted[r.ID]{
      if e:=guarded(ctx,guard,func(ctx context.Context)error{return syncAdmit(ctx,c,s,r)});e!=nil{return e}
      admitted[r.ID]=true
     }
     // transferOne updates the same asset pointers in the durable queue.
     return transferOne(ctx,c,eligible,root,guard,func(*state)error{return saveSync(dir,s)})
    })
    if err!=nil{
     if retries.blocked||errors.Is(err,errSourceChanged){return err}
     if ran{fmt.Fprintln(out,"RETRY: sync paused; durable queue retained")}
    }else if ran{
     fmt.Fprintf(out,"PROGRESS: row=%d MP3 %d/%d verified=%t; WAV %d/%d verified=%t\n",r.OEMID,r.MP3.ConfirmedOffset,r.MP3.Size,verified(r.MP3),r.WAV.ConfirmedOffset,r.WAV.Size,verified(r.WAV))
     if phase=="checkpoint"&&r.MP3.ConfirmedOffset>0&&!verified(r.MP3)&&r.WAV.ConfirmedOffset==0{
      s.Phase="checkpoint";if e=saveSync(dir,s);e!=nil{return e}
      fmt.Fprintln(out,"PASS: SYNC_CHECKPOINT; first MP3 chunk durable, not committed, WAV untouched")
      return nil
     }
    }
   }
   if phase=="finish"&&len(s.Queue.Records)==syncLimit{
    n:=0;for _,r:=range s.Queue.Records{if verified(r.MP3)&&verified(r.WAV){n++}}
    if n==syncLimit{
     s.Phase="done";if e=saveSync(dir,s);e!=nil{return e}
     fmt.Fprintln(out,"PASS: SYNC_TWO_RECORDINGS_VERIFIED; persisted progress recovered; no source deletion")
     return nil
    }
   }
  }
  select{case <-ctx.Done():return ctx.Err();case <-time.After(3*time.Second):}
 }
}
