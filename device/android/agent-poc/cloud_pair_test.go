package main

import (
 "crypto/x509"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 qrcode "github.com/skip2/go-qrcode"
)

func waitPair(t *testing.T,m *cloudManager,want string)pairView{
 t.Helper()
 end:=time.Now().Add(12*time.Second)
 for time.Now().Before(end){
  v,e:=m.command(request{Op:"pair_status"},1000)
  if e!=nil{t.Fatal(e)}
  if v.State==want{return v};time.Sleep(20*time.Millisecond)
 }
 v,_:=m.command(request{Op:"pair_status"},1000);t.Fatalf("wanted %s: state=%s message=%s",want,v.State,v.Message);return v
}
func TestE1P2PairingProtocol(t *testing.T){
 var mu sync.Mutex
 var start pairStart
 var approval *pairEnvelope
 var origin,tokenHash,grant string
 var bound,revoked bool
 var counts=map[string]int{}
 server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();defer mu.Unlock();counts[r.URL.Path]++
  fail:=func(){http.Error(w,"rejected",403)}
  write:=func(v any){w.Header().Set("Content-Type","application/json");_ =json.NewEncoder(w).Encode(v)}
  if r.Method!="POST"{fail();return}
  switch r.URL.Path{
  case "/v2/pair/start":
   if json.NewDecoder(r.Body).Decode(&start)!=nil||!validHex(start.Device,16)||!validHex(start.Public,32)||!validHex(start.PollHash,32){fail();return}
   write(map[string]int64{"expires":time.Now().Add(5*time.Minute).Unix()})
  case "/v2/pair/poll":
   var p pairPoll
   if json.NewDecoder(r.Body).Decode(&p)!=nil||p.Nonce!=start.Nonce||digest([]byte(p.Token))!=start.PollHash{fail();return}
   if approval==nil{write(pairPollReply{State:"waiting"})}else{write(pairPollReply{State:"approved",Envelope:approval})}
  case "/v1/devices/enroll":
   var p enrollRequest
   if json.NewDecoder(r.Body).Decode(&p)!=nil||p.Nonce!=start.Nonce||p.Device!=start.Device||p.Grant!=grant||!validHex(p.TokenHash,32){fail();return}
   tokenHash=p.TokenHash;bound=true;revoked=false;write(deviceReply{Device:p.Device,Bound:true})
  case "/v2/device/status","/v2/device/unbind":
   var p map[string]string
   if json.NewDecoder(r.Body).Decode(&p)!=nil||p["device_id"]!=start.Device||!bound||revoked||digest([]byte(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")))!=tokenHash{http.Error(w,"unauthorized",401);return}
   if r.URL.Path=="/v2/device/unbind"{revoked=true;write(deviceReply{Revoked:true})}else{write(deviceReply{Device:p["device_id"],Bound:true})}
  case "/v2/device/identity":
   var p map[string]string
   if json.NewDecoder(r.Body).Decode(&p)!=nil||p["device_id"]!=start.Device||p["model"]!="E2"||!bound||revoked||digest([]byte(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")))!=tokenHash{http.Error(w,"unauthorized",401);return}
   write(p)
  case "/v2/pair/cancel":write(map[string]bool{"cancelled":true})
  default:t.Error("unexpected endpoint "+r.URL.Path);http.Error(w,"unexpected",404)
  }
 }))
 defer server.Close();origin=server.URL
 roots:=x509.NewCertPool();roots.AddCert(server.Certificate())
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)};m,e:=newCloud(dir,cloudHTTP(roots));if e!=nil{t.Fatal(e)}
 initial:=m.disk.Device
 if _,e=m.command(request{Op:"pair_config",Origin:"http://example.com"},1000);e==nil{t.Fatal("HTTP allowed")}
 if _,e=m.command(request{Op:"pair_config",Origin:origin},2000);e==nil{t.Fatal("unauthorized peer")}
 if _,e=m.command(request{Op:"pair_config",Origin:origin},1000);e!=nil{t.Fatal(e)}
 code:=make(chan string,1)
 m.encodeQR=func(s string,l qrcode.RecoveryLevel,n int)([]byte,error){code<-s;return qrcode.Encode(s,l,n)}
 if _,e=m.command(request{Op:"pair_start"},1000);e!=nil{t.Fatal(e)}
 var txt string;select{case txt=<-code:case <-time.After(10*time.Second):t.Fatal("QR not emitted")}
 d,e:=expandDescriptor(txt);if e!=nil||d.Version!=2||d.Device!=initial{t.Fatal("invalid E1P2 descriptor")}
 v:=waitPair(t,m,"ready");if len(v.PNG)==0||v.Bound{t.Fatal("QR state")}
 rootView,e:=m.command(request{Op:"pair_status"},0);if e!=nil||len(rootView.PNG)!=0{t.Fatal("root diagnostic leaked QR")}
 mu.Lock()
 if d.Nonce!=start.Nonce||d.Public!=start.Public||digest([]byte(d.Secret))!=start.SecretHash{mu.Unlock();t.Fatal("descriptor not registered")}
 grant,e=randomHex(32);if e!=nil{mu.Unlock();t.Fatal(e)}
 env,e:=sealPair(d,pairPayload{Origin:origin,Grant:grant,Device:d.Device,Nonce:d.Nonce,Expires:time.Now().Add(2*time.Minute).Unix()})
 approval=&env;mu.Unlock();if e!=nil{t.Fatal(e)}
 v=waitPair(t,m,"bound");if !v.Bound||!v.Online||len(v.PNG)!=0{t.Fatal("binding unconfirmed")}
 raw,e:=json.Marshal(v);if e!=nil||strings.Contains(string(raw),"device_token")||strings.Contains(string(raw),grant){t.Fatal("secret in view")}
 st,e:=os.Stat(filepath.Join(dir,"cloud-binding.json"));if e!=nil||st.Mode().Perm()!=0600{t.Fatal("binding permissions")}
 saved,e:=newCloud(dir,cloudHTTP(roots));if e!=nil||saved.disk.Device!=initial||!validHex(saved.disk.Token,32)||saved.disk.Pending!=nil{t.Fatal("binding not durable",e)}
 saved.restore();v=waitPair(t,saved,"bound");if !v.Online{t.Fatal("restart verification")}
 if _,e=saved.command(request{Op:"pair_config",Origin:"https://other.example"},1000);e==nil{t.Fatal("bound origin silently changed")}
 if _,e=saved.command(request{Op:"pair_unbind"},1000);e==nil{t.Fatal("unconfirmed unbind")}
 if _,e=saved.command(request{Op:"pair_unbind",Confirm:true},1000);e!=nil{t.Fatal(e)}
 v=waitPair(t,saved,"unbound");if v.Bound{t.Fatal("unbind failed")}
 mu.Lock();defer mu.Unlock();if !revoked||counts["/v1/devices/enroll"]!=1||counts["/v2/device/identity"]<2{t.Fatal("unexpected enrollment or revocation")}
}
func TestPendingBindingRecovery(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path=="/v2/device/identity"{http.NotFound(w,r);return}
  if r.URL.Path!="/v2/device/status"{t.Error("unexpected retry of expired enrollment");http.Error(w,"bad",400);return}
  var req map[string]string;_ =json.NewDecoder(r.Body).Decode(&req)
  _=json.NewEncoder(w).Encode(deviceReply{Device:req["device_id"],Bound:true})
 }))
 defer server.Close()
 roots:=x509.NewCertPool();roots.AddCert(server.Certificate())
 m,e:=newCloud(dir,cloudHTTP(roots));if e!=nil{t.Fatal(e)}
 s:=m.disk;s.Origin=server.URL;s.Pending=&pendingPair{Payload:pairPayload{Origin:s.Origin,Device:s.Device,Nonce:strings.Repeat("a",32),Grant:strings.Repeat("b",64),Expires:time.Now().Add(-time.Minute).Unix()},Token:strings.Repeat("c",64)}
 if e=m.save(s);e!=nil{t.Fatal(e)}
 recovered,e:=newCloud(dir,cloudHTTP(roots));if e!=nil{t.Fatal(e)}
 recovered.restore();v:=waitPair(t,recovered,"bound");if !v.Bound||!v.Online||recovered.disk.Pending!=nil{t.Fatal("recovery failed")}
}

func TestRejectedVerificationRetainsBinding(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 var denied atomic.Bool;denied.Store(true)
 dev:=strings.Repeat("b",32);tok:=strings.Repeat("c",64)
 ts:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+tok{t.Error("credential changed");w.WriteHeader(401);return}
  if denied.Load(){w.WriteHeader(401);return}
  switch r.URL.Path{
  case "/v2/device/status":json.NewEncoder(w).Encode(deviceReply{Device:dev,Bound:true})
  case "/v2/device/identity":json.NewEncoder(w).Encode(map[string]string{"device_id":dev,"model":"E2"})
  default:t.Error("unexpected endpoint");w.WriteHeader(404)
  }
 }));defer ts.Close()
 m,e:=newCloud(dir,ts.Client());if e!=nil{t.Fatal(e)}
 saved:=cloudDisk{Schema:1,Device:dev,Origin:ts.URL,Token:tok}
 if e=m.save(saved);e!=nil{t.Fatal(e)}
 m.restore();v:=waitPair(t,m,"bound");if !v.Bound||v.Online{t.Fatal("401 lost binding or reported online")}
 var disk cloudDisk
 if e=readPrivate(filepath.Join(dir,"cloud-binding.json"),&disk);e!=nil||disk!=saved{t.Fatal("401 changed identity")}
 denied.Store(false)
 if _,e=m.command(request{Op:"pair_verify"},1000);e!=nil{t.Fatal(e)}
 v=waitPair(t,m,"bound");if !v.Bound||!v.Online{t.Fatal("original credentials did not recover")}
}
