package main

import(
 "bufio"
 "context"
 "crypto/x509"
 "encoding/json"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "sync/atomic"
 "testing"
 "time"
)

func TestAuthorizedSyncPermitAndRecovery(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 audio:=[]byte(strings.Repeat("wav",200));txt:=[]byte("本地文字")
 offer:=spoolOffer{"1797315053",strings.Repeat("a",64),"local",int64(len(audio)),digest(audio),int64(len(txt)),digest(txt),"",0,""}
 s:=state{Config:config{Schema:1,Revision:1,Engine:"local"},Recordings:[]recordingTask{{offer.ID,offer.Fingerprint,"local","local_done"}}}
 if e:=persist(dir,s);e!=nil{t.Fatal(e)}
 var calls atomic.Int32
 var hold atomic.Bool
 cancelled:=make(chan struct{},1)
 entered:=make(chan struct{},1)
 var m spoolManifest
 var offset atomic.Int64
 var verified atomic.Bool
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1)
  if r.Header.Get("Authorization")!="Bearer "+strings.Repeat("c",64){http.Error(w,"bad auth",401);return}
  send:=func(v any){_ =json.NewEncoder(w).Encode(v)}
  id:=syncAudio{1,m.Device,m.Record,"wav",offer.Size,offer.SHA}
  switch r.URL.Path{
  case "/v2/device/identity":
   if hold.Load(){
    // Drain the small request body so HTTP/1.1 can observe peer closure.
    _,_=io.Copy(io.Discard,r.Body)
    entered<-struct{}{}
    select{case <-r.Context().Done():cancelled<-struct{}{};case <-time.After(8*time.Second):t.Error("HTTP cancellation not observed")}
    return
   }
   send(map[string]string{"device_id":m.Device,"model":"E2"})
  case "/v3/android/record":
   var v syncRegistration
   if json.NewDecoder(r.Body).Decode(&v)!=nil||v.Record!=m.Record||v.Engine!="local"||v.Name!="测试"{http.Error(w,"bad registration",400);return}
   send(map[string]string{"record_id":m.Record,"engine":"local"})
  case "/v1/uploads/status":send(syncReply{syncAudio:id,Offset:offset.Load()})
  case "/v1/uploads/chunk":offset.Store(offer.Size);send(syncReply{syncAudio:id,Offset:offset.Load()})
  case "/v1/uploads/commit":verified.Store(true);send(syncReply{syncAudio:id,Offset:offset.Load(),Verified:true,Receipt:strings.Repeat("d",64)})
  case "/v3/android/transcript":
   var v syncTranscript
   if !verified.Load()||json.NewDecoder(r.Body).Decode(&v)!=nil||v.Text!=string(txt){http.Error(w,"bad transcript",400);return}
   b,_:=json.Marshal(v);send(map[string]string{"record_id":m.Record,"transcript_sha256":digest(b)})
  default:t.Error("unexpected route",r.URL.Path);http.NotFound(w,r)
  }
 }))
 defer srv.Close()
 roots:=x509.NewCertPool();roots.AddCert(srv.Certificate())
 b:=cloudDisk{Schema:1,Device:strings.Repeat("b",32),Origin:srv.URL,Token:strings.Repeat("c",64)}
 if e:=atomicJSON(filepath.Join(dir,"cloud-binding.json"),b);e!=nil{t.Fatal(e)}
 var e error;m,e=spoolIdentity(dir,offer);if e!=nil{t.Fatal(e)}
 root:=filepath.Join(dir,"sync-spool-v19","ready");if e=os.MkdirAll(root,0700);e!=nil{t.Fatal(e)}
 for name,data:=range map[string][]byte{"audio.wav":audio,"transcript.txt":txt}{if e=os.WriteFile(filepath.Join(root,name),data,0600);e!=nil{t.Fatal(e)}}
 if e=atomicJSON(filepath.Join(root,"manifest.json"),m);e!=nil{t.Fatal(e)}
 cloud,e:=newCloud(dir,cloudHTTP(roots));if e!=nil{t.Fatal(e)}
 runner:=&syncRunner{dir:dir,cloud:cloud}
 if _,e=runner.command(request{Op:"sync_arm",ID:m.Record},1000);e==nil{t.Fatal("OEM arm allowed")}
 if _,e=runner.command(request{Op:"sync_arm",ID:m.Record},0);e!=nil{t.Fatal(e)}
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:filepath.Join(dir,"permit"),Net:"unix"});if e!=nil{t.Fatal(e)};defer l.Close()
 connect:=func()(*net.UnixConn,chan struct{}){
  t.Helper();done:=make(chan struct{})
  go func(){defer close(done);c,e:=l.AcceptUnix();if e==nil{defer c.Close();runner.permittedConnection(c)}}()
  c,e:=net.DialUnix("unix",nil,l.Addr().(*net.UnixAddr));if e!=nil{t.Fatal(e)}
  c.SetDeadline(time.Now().Add(6*time.Second))
  if e=json.NewEncoder(c).Encode(syncStart{m.Record,"测试","2026-12-15 14:11:00","20261215_141100_会议.wav"});e!=nil{t.Fatal(e)}
  return c,done
 }
 c,done:=connect();c.Close();<-done
 if calls.Load()!=0{t.Fatal("network before first permit")}
 hold.Store(true);c,done=connect()
 if _,e=c.Write([]byte{1});e!=nil{t.Fatal(e)}
 select{case <-entered:case <-time.After(5*time.Second):t.Fatal("request not started")}
 c.Close();<-done
 select{case <-cancelled:case <-time.After(5*time.Second):t.Fatal("in-flight HTTP not cancelled")}
 p,e:=runner.read();if e!=nil||p.Phase!="retry"{t.Fatal(p,e)}
 hold.Store(false)
 // Reopen runner state to simulate a process restart. No second authorization.
 runner=&syncRunner{dir:dir,cloud:cloud}
 c,done=connect();r:=bufio.NewReader(c)
 for{
  if _,e=c.Write([]byte{1});e!=nil{t.Fatal(e)}
  n,e:=r.ReadByte();if e!=nil{t.Fatal(e)}
  if n==1{break};if n!=0{t.Fatal("upload failed",n)}
  time.Sleep(20*time.Millisecond)
 }
 c.Close();<-done
 p,e=runner.read();if e!=nil||p.Phase!="done"||p.Receipt!=strings.Repeat("d",64){t.Fatal(p,e)}
 if _,e=runner.command(request{Op:"sync_arm",ID:m.Record},0);e!=nil{t.Fatal(e)}
 before:=calls.Load();c,done=connect();c.Close();<-done
 if calls.Load()!=before{t.Fatal("completed upload repeated")}
 // Even an intact spool must not run against a replacement binding.
 if _,e=runner.upload(context.Background(),m,p,b,func()error{return context.Canceled});e==nil{t.Fatal("guard ignored")}
}

func TestAutoRunnerPermitAndRecovery(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 audio:=[]byte(strings.Repeat("wav",200));txt:=[]byte("本地文字")
 offer:=spoolOffer{"1797315053",strings.Repeat("a",64),"local",int64(len(audio)),digest(audio),int64(len(txt)),digest(txt),"mp3",0,""}
 s:=state{Config:config{Schema:1,Revision:1,Engine:"local"},Recordings:[]recordingTask{{offer.ID,offer.Fingerprint,"local","local_done"}}}
 if e:=persist(dir,s);e!=nil{t.Fatal(e)}
 var calls atomic.Int32
 var hold atomic.Bool
 cancelled:=make(chan struct{},1)
 entered:=make(chan struct{},1)
 var m spoolManifest
 var offset atomic.Int64
 var verified atomic.Bool
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1)
  if r.Header.Get("Authorization")!="Bearer "+strings.Repeat("c",64){http.Error(w,"bad auth",401);return}
  send:=func(v any){_ =json.NewEncoder(w).Encode(v)}
  id:=syncAudio{1,m.Device,m.Record,"mp3",offer.Size,offer.SHA}
  switch r.URL.Path{
  case "/v2/device/identity":
   if hold.Load(){
    // Drain the small request body so HTTP/1.1 can observe peer closure.
    _,_=io.Copy(io.Discard,r.Body)
    entered<-struct{}{}
    select{case <-r.Context().Done():cancelled<-struct{}{};case <-time.After(8*time.Second):t.Error("HTTP cancellation not observed")}
    return
   }
   send(map[string]string{"device_id":m.Device,"model":"E2"})
  case "/v3/android/record":
   var v syncRegistration
   if json.NewDecoder(r.Body).Decode(&v)!=nil||v.Record!=m.Record||v.Engine!="local"||v.Format!="mp3"||v.Name!="测试"{http.Error(w,"bad registration",400);return}
   send(map[string]string{"record_id":m.Record,"engine":"local"})
  case "/v1/uploads/status":if !strings.Contains(r.Header.Get("X-Sogou-Original-Filename"),"_denoise.mp3"){t.Error("MP3 name not preserved")};send(syncReply{syncAudio:id,Offset:offset.Load()})
  case "/v1/uploads/chunk":offset.Store(offer.Size);send(syncReply{syncAudio:id,Offset:offset.Load()})
  case "/v1/uploads/commit":verified.Store(true);send(syncReply{syncAudio:id,Offset:offset.Load(),Verified:true,Receipt:strings.Repeat("d",64)})
  case "/v3/android/transcript":
   var v syncTranscript
   if !verified.Load()||json.NewDecoder(r.Body).Decode(&v)!=nil||v.Text!=string(txt){http.Error(w,"bad transcript",400);return}
   b,_:=json.Marshal(v);send(map[string]string{"record_id":m.Record,"transcript_sha256":digest(b)})
  default:t.Error("unexpected route",r.URL.Path);http.NotFound(w,r)
  }
 }))
 defer srv.Close()
 roots:=x509.NewCertPool();roots.AddCert(srv.Certificate())
 b:=cloudDisk{Schema:1,Device:strings.Repeat("b",32),Origin:srv.URL,Token:strings.Repeat("c",64)}
 if e:=atomicJSON(filepath.Join(dir,"cloud-binding.json"),b);e!=nil{t.Fatal(e)}
 var e error;m,e=spoolIdentity(dir,offer);if e!=nil{t.Fatal(e)}
 q,e:=openAutoQueue(dir);if e!=nil{t.Fatal(e)}
 root:=q.recordDir(m.Record);if e=os.MkdirAll(root,0700);e!=nil{t.Fatal(e)}
 for name,data:=range map[string][]byte{"audio.mp3":audio,"transcript.txt":txt}{if e=os.WriteFile(filepath.Join(root,name),data,0600);e!=nil{t.Fatal(e)}}
 if e=atomicJSON(filepath.Join(root,"manifest.json"),m);e!=nil{t.Fatal(e)}
 cloud,e:=newCloud(dir,cloudHTTP(roots));if e!=nil{t.Fatal(e)}
 runner:=&syncRunner{dir:dir,cloud:cloud,auto:q}
 if p,e:=runner.command(request{Op:"sync_auto_status"},1000);e!=nil||p.Phase!="disabled"{t.Fatal(p,e)}
 if _,e=runner.command(request{Op:"sync_auto_enable"},1000);e==nil{t.Fatal("OEM authorization allowed")}
 if _,e=runner.command(request{Op:"sync_auto_enable"},0);e!=nil{t.Fatal(e)}
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:filepath.Join(dir,"permit"),Net:"unix"});if e!=nil{t.Fatal(e)};defer l.Close()
 connect:=func()(*net.UnixConn,chan struct{}){
  t.Helper();done:=make(chan struct{})
  go func(){defer close(done);c,e:=l.AcceptUnix();if e==nil{defer c.Close();runner.permittedConnection(c)}}()
  c,e:=net.DialUnix("unix",nil,l.Addr().(*net.UnixAddr));if e!=nil{t.Fatal(e)}
  c.SetDeadline(time.Now().Add(6*time.Second))
  if e=json.NewEncoder(c).Encode(syncStart{m.Record,"测试","2026-12-15 14:11:00","20261215_141100_会议.wav"});e!=nil{t.Fatal(e)}
  return c,done
 }
 c,done:=connect();c.Close();<-done
 if calls.Load()!=0{t.Fatal("network before first permit")}
 p,e:=q.progress(m.Record);if e!=nil||p.NextAttempt<=time.Now().Unix(){t.Fatal("missing persistent backoff",p,e)}
 p.NextAttempt=0;if e=q.saveProgress(p);e!=nil{t.Fatal(e)}
 hold.Store(true);c,done=connect()
 if _,e=c.Write([]byte{1});e!=nil{t.Fatal(e)}
 select{case <-entered:case <-time.After(5*time.Second):t.Fatal("request not started")}
 c.Close();<-done
 select{case <-cancelled:case <-time.After(5*time.Second):t.Fatal("in-flight HTTP not cancelled")}
 p,e=q.progress(m.Record);if e!=nil||p.Phase!="retry"||p.NextAttempt<=time.Now().Unix(){t.Fatal(p,e)}
 p.NextAttempt=0;if e=q.saveProgress(p);e!=nil{t.Fatal(e)}
 hold.Store(false)
 // Reopen runner state to simulate a process restart. No second authorization.
 q,e=openAutoQueue(dir);if e!=nil{t.Fatal(e)}
 runner=&syncRunner{dir:dir,cloud:cloud,auto:q}
 c,done=connect();r:=bufio.NewReader(c)
 for{
  if _,e=c.Write([]byte{1});e!=nil{t.Fatal(e)}
  n,e:=r.ReadByte();if e!=nil{t.Fatal(e)}
  if n==1{break};if n!=0{t.Fatal("upload failed",n)}
  time.Sleep(20*time.Millisecond)
 }
 c.Close();<-done
 p,e=q.progress(m.Record);if e!=nil||p.Phase!="done"||p.Receipt!=strings.Repeat("d",64)||p.NextAttempt!=0{t.Fatal(p,e)}
 if _,e=os.Stat(filepath.Join(root,"audio.mp3"));!os.IsNotExist(e){t.Fatal("verified copy retained",e)}
 if _,e=runner.command(request{Op:"sync_auto_enable"},0);e!=nil{t.Fatal(e)}
 before:=calls.Load();c,done=connect();c.Close();<-done
 if calls.Load()!=before{t.Fatal("completed upload repeated")}
 // Even an intact spool must not run against a replacement binding.
 if _,e=runner.upload(context.Background(),m,p,b,func()error{return context.Canceled});e==nil{t.Fatal("guard ignored")}
}
