package main

import (
 "bytes"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "syscall"
)

const syncLimit=2
type syncPermit struct {
 Version int `json:"version"`
 Device string `json:"device"`
 Session string `json:"session"`
 Pairs []realAllow `json:"pairs"`
}
type syncRequest struct{
 Session string `json:"session"`
 Pair realAllow `json:"pair"`
}
func validSyncPair(p realAllow,device string)bool{
 return validUpload(p.MP3)&&validUpload(p.WAV)&&p.MP3.Format=="mp3"&&p.WAV.Format=="wav"&&p.MP3.Device==device&&p.WAV.Device==device&&p.MP3.Record==p.WAV.Record
}
func loadSyncPermit(path string)(syncPermit,error){
 var p syncPermit
 if e:=readPrivateJSON(path,&p);e!=nil{return p,e}
 if p.Version!=1||!validHex(p.Device,16)||!validHex(p.Session,16)||p.Pairs==nil||len(p.Pairs)>syncLimit{return p,errors.New("invalid sync permit")}
 seen:=map[string]bool{}
 for _,pair:=range p.Pairs{if !validSyncPair(pair,p.Device)||seen[pair.MP3.Record]{return p,errors.New("invalid or duplicate admitted pair")};seen[pair.MP3.Record]=true}
 return p,nil
}
func saveSyncPermit(path string,p syncPermit)error{
 if e:=writePrivateJSON(path,p);e!=nil{return e}
 d,e:=os.Open(filepath.Dir(path));if e!=nil{return e};defer d.Close()
 e=d.Sync();if errors.Is(e,syscall.EINVAL){return nil};return e
}
type syncGate struct{
 base http.Handler
 api *api
 peer,path string
 permit syncPermit
 mu sync.Mutex
}
func newSyncGate(base http.Handler,a *api,peer,path string)(*syncGate,error){
 p,e:=loadSyncPermit(path);if e!=nil{return nil,e}
 var count int
 if e=a.s.db.QueryRow("SELECT count(*) FROM devices WHERE id=? AND revoked=0",p.Device).Scan(&count);e!=nil||count!=1{return nil,errors.New("sync preview requires existing bound device")}
 return &syncGate{base:base,api:a,peer:peer,path:path,permit:p},nil
}
func(g *syncGate)ServeHTTP(w http.ResponseWriter,r *http.Request){
 admission:=r.URL.Path=="/preview/sync/admit"
 if !admission&&!strings.HasPrefix(r.URL.Path,"/v1/uploads/"){g.base.ServeHTTP(w,r);return}
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 if e!=nil||r.TLS==nil||peer!=g.peer||r.Method!="POST"{http.Error(w,"sync preview peer rejected",403);return}
 w.Header().Set("Cache-Control","no-store")
 g.mu.Lock();defer g.mu.Unlock()
 if admission{
  var v syncRequest
  if readJSON(w,r,&v)!=nil||v.Session!=g.permit.Session||!validSyncPair(v.Pair,g.permit.Device){http.Error(w,"invalid sync admission",403);return}
  g.api.s.mu.Lock();defer g.api.s.mu.Unlock()
  if !g.api.s.deviceOK(r,g.permit.Device){http.Error(w,"device token invalid or revoked",401);return}
  for _,p:=range g.permit.Pairs{
   if p.MP3.Record==v.Pair.MP3.Record{
    if p!=v.Pair{http.Error(w,"record identity changed",409);return}
    writeJSON(w,map[string]string{"session":g.permit.Session,"record":p.MP3.Record});return
   }
  }
  if len(g.permit.Pairs)>=syncLimit{http.Error(w,"two new samples only",403);return}
  var n int
  if e=g.api.s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=?",g.permit.Device,v.Pair.MP3.Record).Scan(&n);e!=nil{http.Error(w,"storage unavailable",500);return}
  if n!=0{http.Error(w,"historical record refused",403);return}
  next:=g.permit;next.Pairs=append(append([]realAllow{},g.permit.Pairs...),v.Pair)
  if e=saveSyncPermit(g.path,next);e!=nil{http.Error(w,"admission persistence failed",500);return}
  g.permit=next
  writeJSON(w,map[string]string{"session":g.permit.Session,"record":v.Pair.MP3.Record});return
 }
 action:=strings.TrimPrefix(r.URL.Path,"/v1/uploads/")
 limit:=int64(16384);if action=="chunk"{limit=chunkSize}
 raw,e:=io.ReadAll(io.LimitReader(r.Body,limit+1));if e!=nil||int64(len(raw))>limit{http.Error(w,"invalid upload size",400);return}
 r.Body=io.NopCloser(bytes.NewReader(raw))
 c,e:=decodeUploadRequest(w,r,action)
 allowed:=false
 for _,p:=range g.permit.Pairs{if c.uploadIdentity==p.MP3||c.uploadIdentity==p.WAV{allowed=true;break}}
 if e!=nil||!allowed{http.Error(w,"only admitted preview pairs permitted",403);return}
 // The real receiver authenticates every request, compares identity, and
 // enforces durable MP3-before-WAV for the same record.
 r.Body=io.NopCloser(bytes.NewReader(raw))
 g.api.ServeHTTP(w,r)
}
func verifySync(dir,path,phase string,out io.Writer)error{
 p,e:=loadSyncPermit(path);if e!=nil{return e}
 if phase!="checkpoint"&&phase!="done"{return errors.New("invalid inspection phase")}
 fi,e:=os.Lstat(filepath.Join(dir,"db","app.sqlite"));if e!=nil||!fi.Mode().IsRegular(){return errors.New("existing SQLite required")}
 s,e:=openStore(filepath.Join(dir,"db"));if e!=nil{return e};defer s.close()
 if e=s.assertWAL();e!=nil{return e}
 if phase=="checkpoint"{
  if len(p.Pairs)!=1{return errors.New("one admitted pair required at checkpoint")}
  pair:=p.Pairs[0];r,e:=s.uploadStatus(pair.MP3)
  expected:=pair.MP3.Bytes;if expected>chunkSize{expected=chunkSize}
  if e!=nil||r.Verified||r.Offset!=expected{return errors.New("first uncommitted chunk not durable")}
  var n int
  if e=s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=?",p.Device,pair.MP3.Record).Scan(&n);e!=nil||n!=1{return errors.New("checkpoint WAV or extra upload state present")}
  fmt.Fprintf(out,"PASS: SYNC_SERVER_CHECKPOINT; SQLite reopened; first MP3 offset=%d; WAV absent\n",r.Offset)
  return nil
 }
 if len(p.Pairs)!=syncLimit{return errors.New("two admitted recordings required")}
 for i,pair:=range p.Pairs{
  var n int
  if e=s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=?",p.Device,pair.MP3.Record).Scan(&n);e!=nil||n!=2{return errors.New("unexpected or duplicate asset rows")}
  for _,id:=range []uploadIdentity{pair.MP3,pair.WAV}{
   v,e:=s.uploadStatus(id)
   if e!=nil||!v.Verified||v.Offset!=id.Bytes||!validHex(v.Receipt,32)||!verifyObject(s.objectPath(id),id.Bytes,id.SHA){return errors.New("verified sync asset not durable")}
   fmt.Fprintf(out,"PASS: recording %d %s %d bytes SHA256=%s; SQLite and disk verified\n",i+1,id.Format,id.Bytes,id.SHA)
  }
 }
 fmt.Fprintln(out,"PASS: SYNC_SERVER_TWO_PAIRS_VERIFIED; exactly four assets, no duplicate versions")
 return nil
}
