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
)
const liveMaxAudio int64=8<<30
type liveMetadata struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Type int `json:"record_type"`
 Created string `json:"created"`
}
type liveGate struct{
 base http.Handler
 api *api
 peer,device string
 out io.Writer
 mu sync.Mutex
}
func newLiveGate(base http.Handler,a *api,peer,device string,out io.Writer)(*liveGate,error){
 if !privateIPv4(peer)||!validHex(device,16){return nil,errors.New("specific private E1 required")}
 var n int
 if e:=a.s.db.QueryRow("SELECT count(*) FROM devices WHERE id=? AND revoked=0",device).Scan(&n);e!=nil||n!=1{return nil,errors.New("live sync requires existing bound device")}
 a.maxUploadBytes=liveMaxAudio
 return &liveGate{base:base,api:a,peer:peer,device:device,out:out},nil
}
type liveResponse struct{http.ResponseWriter;status int}
func(w *liveResponse)WriteHeader(n int){if w.status==0{w.status=n;w.ResponseWriter.WriteHeader(n)}}
func(w *liveResponse)Write(b []byte)(int,error){if w.status==0{w.WriteHeader(200)};return w.ResponseWriter.Write(b)}
func(g *liveGate)ServeHTTP(w http.ResponseWriter,r *http.Request){
 register:=r.URL.Path=="/v3/sync/record"
 if !register&&!strings.HasPrefix(r.URL.Path,"/v1/uploads/"){g.base.ServeHTTP(w,r);return}
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 if e!=nil||peer!=g.peer||r.TLS==nil||r.Method!="POST"{http.Error(w,"live sync peer refused",403);return}
 w.Header().Set("Cache-Control","no-store")
 g.mu.Lock();defer g.mu.Unlock()
 s:=g.api.s
 if register{
  var m struct{liveMetadata;Name string `json:"name,omitempty"`;Primary string `json:"primary_format,omitempty"`}
  if readJSON(w,r,&m)!=nil||m.Device!=g.device||!validHex(m.Record,32)||m.Type<0||m.Type>32||len(m.Created)==0||len(m.Created)>128{http.Error(w,"invalid record metadata",400);return}
  s.mu.Lock();defer s.mu.Unlock()
  if !s.deviceOK(r,g.device){http.Error(w,"device token invalid or revoked",401);return}
  if _,e=s.db.Exec("INSERT OR IGNORE INTO live_records(device_id,record_id,record_type,created) VALUES(?,?,?,?)",m.Device,m.Record,m.Type,m.Created);e!=nil{http.Error(w,"record storage unavailable",500);return}
  var t int;var created string
  if e=s.db.QueryRow("SELECT record_type,created FROM live_records WHERE device_id=? AND record_id=?",m.Device,m.Record).Scan(&t,&created);e!=nil||t!=m.Type||created!=m.Created{http.Error(w,"record metadata changed",409);return}
  if m.Primary!=""{
   if m.Primary!="mp3"&&m.Primary!="wav"{http.Error(w,"invalid primary format",400);return}
   if _,e=s.db.Exec("INSERT OR IGNORE INTO record_primary(device_id,record_id,format) VALUES(?,?,?)",m.Device,m.Record,m.Primary);e!=nil{http.Error(w,"storage unavailable",503);return}
   var f string;if e=s.db.QueryRow("SELECT format FROM record_primary WHERE device_id=? AND record_id=?",m.Device,m.Record).Scan(&f);e!=nil||f!=m.Primary{http.Error(w,"primary format changed",409);return}
  }
  writeJSON(w,map[string]string{"record_id":m.Record});return
 }
 action:=strings.TrimPrefix(r.URL.Path,"/v1/uploads/")
 limit:=int64(16384);if action=="chunk"{limit=chunkSize}
 raw,e:=io.ReadAll(io.LimitReader(r.Body,limit+1));if e!=nil||int64(len(raw))>limit{http.Error(w,"invalid body size",400);return}
 r.Body=io.NopCloser(bytes.NewReader(raw))
 c,e:=decodeUploadRequest(w,r,action);id:=c.uploadIdentity
 if e!=nil||!validUploadLimit(id,liveMaxAudio)||id.Device!=g.device{http.Error(w,"wrong live identity",403);return}
 s.mu.Lock()
 if !s.deviceOK(r,id.Device){s.mu.Unlock();http.Error(w,"device token invalid or revoked",401);return}
 var t,n int
 e=s.db.QueryRow("SELECT record_type FROM live_records WHERE device_id=? AND record_id=?",id.Device,id.Record).Scan(&t)
 if e!=nil{s.mu.Unlock();http.Error(w,"record not admitted or invalid format",403);return}
 var primary string;if e=safePrimaryFormat(s,id,&primary);e!=nil||primary=="wav"&&id.Format!="wav"||t==7&&id.Format=="wav"&&primary==""{s.mu.Unlock();http.Error(w,"record not admitted or invalid format",403);return}
 e=s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=? AND format=? AND sha256<>?",id.Device,id.Record,id.Format,id.SHA).Scan(&n)
 s.mu.Unlock()
 if e!=nil||n!=0{http.Error(w,"asset identity conflict",409);return}
 r.Body=io.NopCloser(bytes.NewReader(raw))
 rw:=&liveResponse{ResponseWriter:w}
 g.api.ServeHTTP(rw,r)
 if rw.status==200&&(action=="chunk"||action=="commit"){
  var offset int64;var receipt string
  if s.db.QueryRow("SELECT offset,receipt FROM uploads WHERE device_id=? AND record_id=? AND format=? AND sha256=?",id.Device,id.Record,id.Format,id.SHA).Scan(&offset,&receipt)==nil{
   if action=="commit"&&receipt!=""{fmt.Fprintf(g.out,"LIVE_RECEIPT record=%s format=%s bytes=%d sha256=%s\n",id.Record[:12],id.Format,id.Bytes,id.SHA)}else if offset<=chunkSize||offset==id.Bytes||offset%(8<<20)==0{fmt.Fprintf(g.out,"LIVE_PROGRESS record=%s format=%s %d/%d\n",id.Record[:12],id.Format,offset,id.Bytes)}
  }
 }
}
func verifyLive(dir,device string,out io.Writer)error{
 if !validHex(device,16){return errors.New("device required")}
 if st,e:=os.Lstat(filepath.Join(dir,"db","app.sqlite"));e!=nil||!st.Mode().IsRegular(){return errors.New("existing SQLite required")}
 s,e:=openStore(filepath.Join(dir,"db"));if e!=nil{return e};defer s.close()
 if e=s.assertWAL();e!=nil{return e}
 rows,e:=s.db.Query("SELECT r.record_id,r.record_type,u.format,u.sha256,u.size,u.offset,u.receipt FROM live_records r LEFT JOIN uploads u ON u.device_id=r.device_id AND u.record_id=r.record_id WHERE r.device_id=? ORDER BY r.record_id,u.format",device);if e!=nil{return e};defer rows.Close()
 type counts struct{typ int;mp3,wav bool}
 recs:=map[string]counts{};assets:=0
 for rows.Next(){
  var record string;var typ int;var f,h,receipt *string;var size,offset *int64
  if e=rows.Scan(&record,&typ,&f,&h,&size,&offset,&receipt);e!=nil{return e}
  v:=recs[record];v.typ=typ
  if receipt!=nil&&*receipt!=""{
   if f==nil||h==nil||size==nil||offset==nil||*size!=*offset||!validHex(*receipt,32)||!verifyObject(s.objectPath(uploadIdentity{1,device,record,*f,*size,*h}),*size,*h){return errors.New("verified live object integrity failed")}
   if *f=="mp3"{if v.mp3{return errors.New("duplicate MP3")};v.mp3=true}else if *f=="wav"{if v.wav{return errors.New("duplicate WAV")};v.wav=true}
   assets++
  }
  recs[record]=v
 }
 if e=rows.Err();e!=nil{return e}
 complete:=0;for _,v:=range recs{if v.mp3&&(v.typ==7||v.wav){complete++};if v.wav&&!v.mp3{return errors.New("WAV without MP3")}}
 fmt.Fprintf(out,"LIVE_REPORT records=%d complete=%d pending=%d verified_assets=%d; SQLite and committed disk SHA256 checked\n",len(recs),complete,len(recs)-complete,assets)
 return nil
}
