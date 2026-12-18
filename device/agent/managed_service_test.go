package main

import (
 "bytes"
 "context"
 "crypto/x509"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "testing"
 "time"
)

func TestPersistentManagerConfigAndLocalAPI(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 st,e:=initManaged(dir,"https://example.com");if e!=nil{t.Fatal(e)}
 st.Token=strings.Repeat("b",64);if e=saveManaged(dir,st);e!=nil{t.Fatal(e)}
 same,e:=initManaged(dir,"https://different.example.com");if e!=nil||same!=st{t.Fatal("installer replaced persisted state")}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 m,e:=newManagedService(ctx,dir);if e!=nil{t.Fatal(e)}
 q:=filepath.Join(dir,"queue","queue.json");before,e:=os.ReadFile(q);if e!=nil{t.Fatal(e)}
 call:=func(method,path,body,peer,origin,header string,want int)*httptest.ResponseRecorder{
  t.Helper();r:=httptest.NewRequest(method,"http://127.0.0.1:18862"+path,strings.NewReader(body));r.RemoteAddr=peer
  if origin!=""{r.Header.Set("Origin",origin)}
  if header!=""{r.Header.Set("X-E1-Local-Control",header);r.Header.Set("Content-Type","application/json; charset=UTF-8")}
  w:=httptest.NewRecorder();m.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s %d want %d: %s",path,w.Code,want,w.Body.String())};return w
 }
 peer:="127.0.0.1:1234"
 w:=call("GET","/control/status","",peer,"","",200)
 if strings.Contains(w.Body.String(),st.Token){t.Fatal("credential exposed")}
 call("POST","/control/config",`{"origin":"https://new.example.com","confirm":true}`,peer,"https://evil.example","1",403)
 call("POST","/control/config",`{"origin":"https://new.example.com","confirm":true}`,"192.168.1.2:1234","","1",403)
 call("POST","/control/config",`{"origin":"https://new.example.com","confirm":true}`,peer,"","",403)
 call("POST","/control/config",`{"origin":"http://example.com","confirm":true}`,peer,"","1",409)
 call("POST","/control/config",`{"origin":"https://new.example.com"}`,peer,"","1",409)
 call("POST","/control/config",`{"origin":"https://example.com/","confirm":true}`,peer,"","1",200)
 loaded,e:=readManaged(dir);if e!=nil||loaded!=st{t.Fatal("same address changed binding")}
 call("POST","/control/config",`{"origin":"https://new.example.com","confirm":true}`,peer,"","1",200)
 loaded,e=readManaged(dir);if e!=nil||loaded.Device!=st.Device||loaded.Token!=""||loaded.Origin!="https://new.example.com"||loaded.Generation==st.Generation{t.Fatal("domain change not atomic")}
 call("POST","/control/config",`{"origin":"https://example.com","confirm":true}`,peer,"","1",200)
 loaded,e=readManaged(dir);if e!=nil||loaded.Token!=""||loaded.Generation==st.Generation{t.Fatal("old binding restored")}
 call("POST","/control/clock",`{"enabled":false}`,peer,"","1",200)
 restored,e:=newManagedService(ctx,dir);if e!=nil||restored.disk.Device!=st.Device||restored.disk.Origin!=st.Origin{t.Fatal("restart lost settings")}
 if restored.disk.AutoClock==nil||*restored.disk.AutoClock{t.Fatal("disabled clock setting lost after restart")}
 after,e:=os.ReadFile(q);if e!=nil||!bytes.Equal(before,after){t.Fatal("queue changed")}
 t.Log("PASS: persistent ID/config, local-only control, confirmation, same-domain preservation, changed-domain invalidation, queue unchanged")
}

// Real loopback TLS with a small protocol fixture, no recorder files.
func TestManagedPendingRecoveryAndUnbind(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 var mu sync.Mutex
 token:=strings.Repeat("e",64);bound:=true
 var dev string
 ts:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();defer mu.Unlock()
  var body map[string]string;_ =json.NewDecoder(r.Body).Decode(&body)
  if body["device_id"]!=dev||r.Header.Get("Authorization")!="Bearer "+token||!bound{w.WriteHeader(401);return}
  w.Header().Set("Content-Type","application/json")
  switch r.URL.Path{
  case "/v2/device/status":_ =json.NewEncoder(w).Encode(deviceReply{Device:dev,Bound:true})
  case "/v2/device/unbind":bound=false;_ =json.NewEncoder(w).Encode(deviceReply{Revoked:true})
  default:w.WriteHeader(404)
  }
 }));defer ts.Close()
 st,e:=initManaged(dir,ts.URL);if e!=nil{t.Fatal(e)}
 mu.Lock();dev=st.Device;mu.Unlock()
 st.Pending=&pendingPair{pairPayload{ts.URL,strings.Repeat("a",64),st.Device,strings.Repeat("b",32),time.Now().Add(-time.Minute).Unix()},token}
 if e=saveManaged(dir,st);e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 m,e:=newManagedService(ctx,dir);if e!=nil{t.Fatal(e)}
 roots:=x509.NewCertPool();roots.AddCert(ts.Certificate())
 m.dial=func(origin,tok string)(*uploadClient,error){return newUploadClient(origin,tok,roots)}
 m.mu.Lock();id,c:=m.beginLocked(10*time.Second);m.mu.Unlock()
 msg:=m.recoverPending(c,id,st);m.finish(id,msg)
 next,e:=readManaged(dir);if e!=nil||next.Token!=token||next.Pending!=nil{t.Fatalf("lost reply recovery failed: %s",msg)}
 m.mu.Lock();e=m.unbindLocked();m.mu.Unlock();if e!=nil{t.Fatal(e)}
 deadline:=time.Now().Add(5*time.Second)
 for time.Now().Before(deadline){
  m.mu.Lock();done:=!m.active;m.mu.Unlock();if done{break};time.Sleep(20*time.Millisecond)
 }
 next,e=readManaged(dir);if e!=nil||next.Token!=""||next.Device!=st.Device{t.Fatal("self unbind failed")}
 mu.Lock();defer mu.Unlock();if bound{t.Fatal("server still bound")}
 t.Log("PASS: power loss after successful enrollment recovered with candidate token after grant expiry; device unbind persisted")
}

func TestManagedQRRefreshCancelAndOfflineRevocation(t *testing.T) {
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 var mu sync.Mutex
 started:=map[string]string{};cancelled:=map[string]bool{}
 ts:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();defer mu.Unlock()
  switch r.URL.Path{
  case "/v2/pair/start":
   var v pairStart;if json.NewDecoder(r.Body).Decode(&v)!=nil{w.WriteHeader(400);return}
   started[v.Nonce]=v.PollHash;_ =json.NewEncoder(w).Encode(map[string]int64{"expires":time.Now().Add(5*time.Minute).Unix()})
  case "/v2/pair/poll","/v2/pair/cancel":
   var v pairPoll;if json.NewDecoder(r.Body).Decode(&v)!=nil||started[v.Nonce]!=digest([]byte(v.Token)){w.WriteHeader(403);return}
   if r.URL.Path=="/v2/pair/cancel"{cancelled[v.Nonce]=true;_ =json.NewEncoder(w).Encode(map[string]bool{"cancelled":true});return}
   _ =json.NewEncoder(w).Encode(pairPollReply{State:"waiting"})
  case "/v2/device/status":w.WriteHeader(401)
  default:w.WriteHeader(404)
  }
 }));defer ts.Close()
 st,e:=initManaged(dir,ts.URL);if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 m,e:=newManagedService(ctx,dir);if e!=nil{t.Fatal(e)}
 roots:=x509.NewCertPool();roots.AddCert(ts.Certificate())
 m.dial=func(origin,tok string)(*uploadClient,error){return newUploadClient(origin,tok,roots)}
 waitReady:=func()string{
  t.Helper()
  for i:=0;i<250;i++{m.mu.Lock();phase,id,png:=m.phase,m.qrID,len(m.png);m.mu.Unlock();if phase=="ready"&&id!=""&&png>0{return id};time.Sleep(20*time.Millisecond)}
  t.Fatal("QR did not become ready");return ""
 }
 m.mu.Lock();e=m.startPairLocked();m.mu.Unlock();if e!=nil{t.Fatal(e)}
 first:=waitReady()
 m.mu.Lock();e=m.startPairLocked();m.mu.Unlock();if e!=nil{t.Fatal(e)}
 second:=waitReady();if first==second{t.Fatal("QR was not refreshed")}
 m.mu.Lock();m.stopLocked();m.idleLocked("cancelled");m.mu.Unlock()
 for i:=0;i<250;i++{mu.Lock();done:=cancelled[first]&&cancelled[second];mu.Unlock();if done{break};time.Sleep(20*time.Millisecond)}
 mu.Lock();done:=cancelled[first]&&cancelled[second];mu.Unlock();if !done{t.Fatal("QR cancellation not delivered")}
 m.mu.Lock();if len(m.png)!=0||m.phase!="unbound"{m.mu.Unlock();t.Fatal("stale QR")};st.Token=strings.Repeat("f",64);e=m.commitLocked(st);m.mu.Unlock();if e!=nil{t.Fatal(e)}
 // Offline or rejected status must preserve credentials and generation.
 // Explicit unbind remains covered by TestManagedPendingRecoveryAndUnbind.
 m.dial=func(string,string)(*uploadClient,error){return nil,os.ErrNotExist}
 m.mu.Lock();id,c:=m.beginLocked(time.Second);m.mu.Unlock();m.verifyBinding(c,id,st)
 offline,e:=readManaged(dir);if e!=nil||offline.Token!=st.Token{t.Fatal("offline binding lost")}
 m.dial=func(origin,tok string)(*uploadClient,error){return newUploadClient(origin,tok,roots)}
 m.mu.Lock();id,c=m.beginLocked(time.Second);m.mu.Unlock();m.verifyBinding(c,id,st)
 revoked,e:=readManaged(dir);if e!=nil||revoked!=st{t.Fatal("status 401 destroyed binding or queue generation")}
 m.mu.Lock();online:=m.online;m.mu.Unlock();if online{t.Fatal("401 incorrectly reported online")}
 t.Log("PASS: QR refresh/cancel, offline and HTTP 401 preserve binding; revoked server credentials cannot authenticate")
}
