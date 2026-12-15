package main

import (
 "bufio"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "os"
 "path/filepath"
 "sync"
 "time"
 "unicode/utf8"
 "strings"
)

const syncSocket="@org.sogoupromise.agent.upload.v192"
type syncProgress struct{
 Schema int `json:"schema"`
 Record string `json:"record_id"`
 Phase string `json:"phase"`
 Attempts int `json:"attempts"`
 Name string `json:"name,omitempty"`
 Created string `json:"created,omitempty"`
 Error string `json:"error,omitempty"`
 Receipt string `json:"receipt,omitempty"`
}
type syncStart struct{
 Record string `json:"record_id"`
 Name string `json:"name"`
 Created string `json:"created"`
}
type syncRunner struct{
 mu sync.Mutex
 dir string
 cloud *cloudManager
 active bool
 broken bool
}
func (r *syncRunner) path()string{return filepath.Join(r.dir,"sync-v192.json")}
func (r *syncRunner) ready()(spoolManifest,error){
 var m spoolManifest
 root:=filepath.Join(r.dir,"sync-spool-v19","ready")
 if e:=privateDir(root);e!=nil{return m,e}
 if e:=readPrivate(filepath.Join(root,"manifest.json"),&m);e!=nil{return m,e}
 if m.Schema!=1||!spoolValid(m.Offer)||m.Offer.Engine!="local"{return m,errors.New("invalid test spool")}
 fresh,e:=spoolIdentity(r.dir,m.Offer);if e!=nil||fresh!=m{return m,errors.New("spool binding or ledger mismatch")}
 return m,nil
}
func(r *syncRunner) read()(syncProgress,error){
 var p syncProgress
 e:=readPrivate(r.path(),&p)
 if os.IsNotExist(e){return syncProgress{Schema:1,Phase:"not_armed"},nil}
 if e!=nil||p.Schema!=1||!validHex(p.Record,32)||p.Attempts<0||p.Attempts>12||(p.Phase!="armed"&&p.Phase!="retry"&&p.Phase!="done")||(p.Phase=="done"&&!validHex(p.Receipt,32)){return p,errors.New("invalid sync state")}
 return p,nil
}
func(r *syncRunner) save(p syncProgress)error{
 if e:=atomicJSON(r.path(),p);e!=nil{r.broken=true;return errors.New("sync persistence failed; restart required")};return nil
}
func(r *syncRunner) command(req request,uid uint32)(syncProgress,error){
 r.mu.Lock();defer r.mu.Unlock()
 if r.broken{return syncProgress{},errors.New("sync state unavailable")}
 p,e:=r.read();if e!=nil{return p,e}
 if req.Op=="sync_status"{if r.active{p.Phase="uploading"};return p,nil}
 if req.Op!="sync_arm"||uid!=0||!validHex(req.ID,32){return p,errors.New("root explicit record authorization required")}
 if r.active{return p,errors.New("upload active")}
 m,e:=r.ready();if e!=nil||req.ID!=m.Record{return p,errors.New("test record mismatch")}
 if p.Phase=="done"{return p,nil}
 if p.Record!=""&&p.Record!=m.Record{return p,errors.New("another record authorized")}
 p.Schema=1;p.Record=m.Record;p.Phase="armed";p.Attempts=0;p.Error=""
 return p,r.save(p)
}
func(r *syncRunner) start()( *net.UnixListener,error){
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:syncSocket,Net:"unix"});if e!=nil{return nil,e}
 go func(){for{c,e:=l.AcceptUnix();if e!=nil{return};r.connection(c)}}()
 return l,nil
}
func(r *syncRunner) connection(c *net.UnixConn){
 defer c.Close()
 uid,e:=peer(c);if e!=nil||uid!=1000{return}
 r.permittedConnection(c)
}
func(r *syncRunner) permittedConnection(c *net.UnixConn){
 c.SetDeadline(time.Now().Add(3*time.Second))
 reader:=bufio.NewReaderSize(c,maxFrame)
 raw,e:=reader.ReadSlice('\n');if e!=nil{return}
 var in syncStart
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 if d.Decode(&in)!=nil||d.Decode(new(any))!=io.EOF||!validHex(in.Record,32)||len(in.Name)<1||len(in.Name)>256||!utf8.ValidString(in.Name)||strings.ContainsAny(in.Name,"\x00\r\n"){return}
 if _,e=time.Parse("2006-01-02 15:04:05",in.Created);e!=nil{return}
 r.mu.Lock()
 p,e:=r.read()
 if e!=nil||r.broken||r.active||p.Record!=in.Record||p.Phase=="not_armed"||p.Phase=="done"||p.Attempts>=12{r.mu.Unlock();return}
 m,e:=r.ready();if e!=nil||m.Record!=p.Record{r.mu.Unlock();return}
 if p.Created==""{p.Created=in.Created;p.Name=in.Name}else if p.Created!=in.Created{r.mu.Unlock();return}
 p.Attempts++;p.Phase="retry";p.Error="interrupted";if e=r.save(p);e!=nil{r.mu.Unlock();return}
 r.active=true;r.mu.Unlock()
 defer func(){r.mu.Lock();r.active=false;r.mu.Unlock()}()
 // Wait for first live recording/power permit before any network request.
 c.SetReadDeadline(time.Now().Add(2*time.Second))
 if b,e:=reader.ReadByte();e!=nil||b!=1{return}
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute);defer cancel()
 r.cloud.mu.Lock()
 binding:=r.cloud.disk
 if r.cloud.active||r.cloud.storageFailed||binding.Device!=m.Device||binding.Token==""||digest([]byte(binding.Device+"\n"+binding.Origin+"\n"+binding.Token))!=m.Binding{r.cloud.mu.Unlock();return}
 r.cloud.syncCancel=cancel;r.cloud.mu.Unlock()
 defer func(){r.cloud.mu.Lock();r.cloud.syncCancel=nil;r.cloud.mu.Unlock()}()
 guard:=func()error{
  if e:=ctx.Err();e!=nil{return e}
  r.cloud.mu.Lock();defer r.cloud.mu.Unlock()
  if r.cloud.active||r.cloud.storageFailed||r.cloud.disk!=binding{return errors.New("binding operation or identity changed")};return nil
 }
 done:=make(chan byte,1)
 go func(){
  receipt,err:=r.upload(ctx,m,p,binding,guard)
  r.mu.Lock();defer r.mu.Unlock()
  p.Phase="retry";p.Error="upload interrupted or server unavailable"
  if err==nil{p.Phase="done";p.Error="";p.Receipt=receipt}
  if err!=nil&&ctx.Err()==nil{p.Error=err.Error();if len(p.Error)>160{p.Error="upload failed"}}
  if r.save(p)!=nil{done<-2}else if err==nil{done<-1}else{done<-2}
 }()
 // Socket loss, a missing permit, or recording/power block cancels in-flight HTTP.
 // Wait for worker exit before releasing the single active slot.
 finished:=false
 defer func(){cancel();if !finished{<-done}}()
 for{
  c.SetWriteDeadline(time.Now().Add(2*time.Second))
  select{case code:=<-done:finished=true;_,_=c.Write([]byte{code});return;default:}
  if _,e=c.Write([]byte{0});e!=nil{return}
  c.SetReadDeadline(time.Now().Add(2*time.Second))
  if b,e:=reader.ReadByte();e!=nil||b!=1{return}
  if guard()!=nil{return}
 }
}
func(r *syncRunner) upload(ctx context.Context,m spoolManifest,p syncProgress,b cloudDisk,guard func()error)(string,error){
 return r.uploadFrom(ctx,filepath.Join(r.dir,"sync-spool-v19","ready"),m,p,b,guard)
}
func(r *syncRunner) uploadFrom(ctx context.Context,root string,m spoolManifest,p syncProgress,b cloudDisk,guard func()error)(string,error){
 if e:=guard();e!=nil{return "",e}
 if !verifySpoolFile(filepath.Join(root,"transcript.txt"),m.Offer.TextSize,m.Offer.TextSHA){return "",errors.New("local transcript integrity failed")}
 raw,e:=os.ReadFile(filepath.Join(root,"transcript.txt"));if e!=nil||!utf8.Valid(raw)||digest(raw)!=m.Offer.TextSHA{return "",errors.New("local transcript unavailable")}
 f,e:=os.Open(filepath.Join(root,"audio.wav"));if e!=nil{return "",errors.New("private audio unavailable")};defer f.Close()
 t,e:=newSyncTransport(r.cloud.client,b);if e!=nil{return "",e}
 if e=guard();e!=nil{return "",e}
 var model map[string]string
 if e=t.json(ctx,"/v2/device/identity",map[string]string{"device_id":m.Device,"model":"E2"},&model,nil);e!=nil{return "",e}
 if model["model"]!="E2"||model["device_id"]!=m.Device{return "",errors.New("model confirmation failed")}
 meta:=syncRegistration{m.Device,m.Record,1,p.Created,p.Name,"local","wav",m.Offer.Size,m.Offer.SHA}
 ack,e:=t.upload(ctx,meta,f,guard);if e!=nil{return "",e}
 if e=t.submitLocal(ctx,meta,ack,string(raw),nil,guard);e!=nil{return "",e}
 return ack.Receipt,nil
}
