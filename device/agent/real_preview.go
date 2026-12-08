package main

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "io/fs"
 "net/url"
 "os"
 "path/filepath"
 "time"
)

const sampleLimit=64*1024*1024
type realPrepared struct {
 Origin string `json:"origin"`
 Generation string `json:"generation"`
 Queue state `json:"queue"`
}
type realAllow struct {
 MP3 uploadIdentity `json:"mp3"`
 WAV uploadIdentity `json:"wav"`
}
func realBinding(dir,origin string)(managedDisk,error){
 d,e:=readManaged(dir);if e!=nil{return d,e}
 u,e:=url.Parse(origin)
 if e!=nil||u.Scheme!="https"||!privateIPv4(u.Hostname())||u.Port()!="18443"||origin!=d.Origin||d.Pending!=nil||!validHex(d.Token,32){return d,errors.New("E1 must be bound to the fixed LAN server")}
 return d,nil
}
func newSampleBase(rows []row,root string)(map[int64]bool,map[string]bool,error){
 old:=map[int64]bool{};for _,r:=range rows{old[r.ID]=true}
 paths:=map[string]bool{}
 e:=filepath.WalkDir(root,func(p string,d fs.DirEntry,e error)error{
  if e!=nil{return e};if d.IsDir(){return nil}
  if format(p)!=""{paths[p]=true;if real,e:=canonical(root,p);e==nil{paths[real]=true}}
  return nil
 })
 return old,paths,e
}
func newSample(s *state,old map[int64]bool,paths map[string]bool,started time.Time)(*record,error){
 var found *record
 for _,r:=range s.Records{
  if old[r.OEMID]||!r.Indexed||r.Note!=""||r.Created==""||!stable(r.MP3)||!stable(r.WAV){continue}
  if paths[r.MP3.Path]||paths[r.WAV.Path]||r.MP3.Modified<started.UnixNano()||r.WAV.Modified<started.UnixNano(){continue}
  if r.MP3.Size>sampleLimit||r.WAV.Size>sampleLimit{return nil,errors.New("test sample exceeds 64 MiB per file")}
  if found!=nil{return nil,errors.New("more than one new pair; record exactly one sample")}
  found=r
 }
 return found,nil
}
func realAllowed(p realPrepared)(realAllow,error){
 var v realAllow
 if p.Queue.Schema!=schema||len(p.Queue.Records)!=1||!validHex(p.Queue.DeviceID,16)||!validHex(p.Generation,16){return v,errors.New("invalid prepared sample")}
 for id,r:=range p.Queue.Records{
  if r==nil||r.ID!=id||!validHex(id,32)||r.MP3==nil||r.WAV==nil||!r.Indexed||r.Note!=""||r.Created==""||r.MP3.Path==r.WAV.Path||format(r.MP3.Path)!="mp3"||format(r.WAV.Path)!="wav"{return v,errors.New("invalid paired sample")}
  for _,a:=range []*asset{r.MP3,r.WAV}{if !stable(a)||!validDigest(a.SHA256)||a.Size<=0||a.Size>sampleLimit{return v,errors.New("invalid prepared asset")}}
  v=realAllow{uploadIdentity{1,p.Queue.DeviceID,id,"mp3",r.MP3.Size,r.MP3.SHA256},uploadIdentity{1,p.Queue.DeviceID,id,"wav",r.WAV.Size,r.WAV.SHA256}}
 }
 return v,nil
}
func captureReal(ctx context.Context,dir,managed,origin,db,sqlite,root,proc string,out io.Writer)error{
 if e:=privateDir(dir);e!=nil{return e}
 if _,e:=os.Lstat(filepath.Join(dir,"prepared.json"));!errors.Is(e,os.ErrNotExist){return errors.New("fresh test directory required")}
 bind,e:=realBinding(managed,origin);if e!=nil{return e}
 root,e=filepath.EvalSymlinks(root);if e!=nil{return e}
 ri,e:=os.Stat(root);if e!=nil||!ri.IsDir(){return errors.New("recording volume unavailable")}
 guard:=recordingGuard(proc,root,ri);if !guard(){return errRecordingBusy}
 rows,e:=readRows(ctx,db,sqlite);if e!=nil{return e}
 old,paths,e:=newSampleBase(rows,root);if e!=nil{return e}
 if !guard(){return errRecordingBusy}
 started:=time.Now()
 fmt.Fprintln(out,"READY: record ONE new 10-second test sample; no historical audio will be read")
 obs:=map[string]observation{}
 s:=&state{Schema:schema,DeviceID:bind.Device,Records:map[string]*record{}}
 for{
  select{case <-ctx.Done():return ctx.Err();case <-time.After(3*time.Second):}
  rows,e=readRows(ctx,db,sqlite);if e!=nil{obs=map[string]observation{};continue}
  w,ok:=writerHints(proc,root);reconcile(s,rows,root,time.Now(),obs,w,ok,6*time.Second)
  if !guard(){continue}
  r,e:=newSample(s,old,paths,started);if e!=nil{return e};if r==nil{continue}
  // Only after selecting one new complete pair is any audio content opened.
  for _,a:=range []*asset{r.MP3,r.WAV}{
   e=guarded(ctx,guard,func(c context.Context)error{
    f,e:=openSource(root,a);if e!=nil{return e};defer f.Close()
    h,e:=hashSource(c,f,a);if e!=nil{return e};if !sourceStillMatches(root,a,f){return errSourceChanged};a.SHA256=h;return nil
   })
   if e!=nil{return e}
  }
  current,e:=realBinding(managed,origin);if e!=nil||current.Generation!=bind.Generation||current.Token!=bind.Token{return errors.New("binding changed")}
  p:=realPrepared{origin,bind.Generation,state{schema,bind.Device,map[string]*record{r.ID:r}}}
  v,e:=realAllowed(p);if e!=nil{return e}
  if e=atomicJSON(filepath.Join(dir,"prepared.json"),p);e!=nil{return e}
  if e=atomicJSON(filepath.Join(dir,"admission.json"),v);e!=nil{return e}
  fmt.Fprintf(out,"PASS: exactly one new indexed MP3/WAV pair; MP3 %d bytes, WAV %d bytes; hashed, no audio transferred yet\n",r.MP3.Size,r.WAV.Size)
  return nil
 }
}
func sendReal(ctx context.Context,dir,managed,origin,root,proc string,out io.Writer)error{
 if e:=privateDir(dir);e!=nil{return e}
 l,e:=lock(dir);if e!=nil{return e};defer l.Close()
 var p realPrepared
 if e=readPrivate(filepath.Join(dir,"prepared.json"),&p);e!=nil{return e}
 v,e:=realAllowed(p);if e!=nil{return e}
 var allowed realAllow;if e=readPrivate(filepath.Join(dir,"admission.json"),&allowed);e!=nil||allowed!=v{return errors.New("sample admission mismatch")}
 bind,e:=realBinding(managed,origin);if e!=nil||p.Origin!=origin||bind.Device!=p.Queue.DeviceID||bind.Generation!=p.Generation{return errors.New("binding changed; no audio transferred")}
 root,e=filepath.EvalSymlinks(root);if e!=nil{return e}
 ri,e:=os.Stat(root);if e!=nil{return e}
 idle:=recordingGuard(proc,root,ri)
 guard:=func()bool{d,e:=realBinding(managed,origin);return e==nil&&d.Token==bind.Token&&d.Generation==bind.Generation&&idle()}
 m:=&managedService{root:managed};c,e:=m.previewClient(origin,bind.Token);if e!=nil{return e};defer c.close()
 persist:=func(s *state)error{p.Queue=*s;return atomicJSON(filepath.Join(dir,"prepared.json"),p)}
 for attempt:=0;;{
  if e=ctx.Err();e!=nil{return e}
  r:=p.Queue.Records[v.MP3.Record]
  if verified(r.MP3)&&verified(r.WAV){break}
  if v2,e:=realAllowed(p);e!=nil||v2!=allowed{return errors.New("source identity changed; no more uploads")}
  if !guard(){select{case <-ctx.Done():return ctx.Err();case <-time.After(3*time.Second):};continue}
  e=transferOne(ctx,c,&p.Queue,root,guard,persist)
  if e!=nil{if errors.Is(e,errSourceChanged){return e};delay,retry:=retryDelay(attempt,e);if !retry{return e};attempt++;select{case <-ctx.Done():return ctx.Err();case <-time.After(delay):};continue}
  attempt=0
  fmt.Fprintf(out,"MP3 %d/%d verified=%t; WAV %d/%d verified=%t\n",r.MP3.ConfirmedOffset,r.MP3.Size,verified(r.MP3),r.WAV.ConfirmedOffset,r.WAV.Size,verified(r.WAV))
  time.Sleep(150*time.Millisecond)
 }
 r:=p.Queue.Records[v.MP3.Record]
 // Return only identifiers and receipts, never source paths or authentication.
 if e=json.NewEncoder(out).Encode(map[string]any{"record_id":r.ID,"mp3_sha256":r.MP3.SHA256,"wav_sha256":r.WAV.SHA256,"mp3_verified":verified(r.MP3),"wav_verified":verified(r.WAV)});e!=nil{return e}
 fmt.Fprintln(out,"PASS: REAL_SAMPLE_MP3_THEN_WAV; no source deletion")
 return nil
}
