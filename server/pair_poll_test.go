package main

import (
 "bytes"
 "encoding/json"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"
 qrcodegen "github.com/skip2/go-qrcode"
)

// Run real TLS, SQLite WAL and the actual PWA router with fixture peer
// identities. The HTTP client never visits E1's IP or a non-HTTPS endpoint.
func TestHTTPSPairPollingPWA(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(root);if e!=nil{t.Fatal(e)};defer s.close()
 if e=s.setAdmin(testUser,testPass,false);e!=nil{t.Fatal(e)}
 ts:=httptest.NewUnstartedServer(nil)
 origin:="https://"+ts.Listener.Addr().String()
 a,e:=newAPI(s,origin);if e!=nil{t.Fatal(e)}
 web,e:=newPWA(a,"192.168.1.10","192.168.1.11");if e!=nil{t.Fatal(e)}
 ts.Config.Handler=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("X-Test-Peer")=="device"{r.RemoteAddr="192.168.1.11:5678"}else{r.RemoteAddr="192.168.1.12:6789"}
  web.ServeHTTP(w,r)
 });ts.StartTLS();defer ts.Close()
 var cookie *http.Cookie;var csrf string
 post:=func(path string,body any,device,admin,withCSRF bool,want int,out any)*http.Response{
  t.Helper();data,e:=json.Marshal(body);if e!=nil{t.Fatal(e)}
  req,e:=http.NewRequest("POST",origin+path,bytes.NewReader(data));if e!=nil{t.Fatal(e)}
  req.Header.Set("Content-Type","application/json")
  if device{req.Header.Set("X-Test-Peer","device")}else{req.Header.Set("Origin",origin)}
  if admin&&cookie!=nil{req.AddCookie(cookie)};if withCSRF{req.Header.Set("X-CSRF-Token",csrf)}
  res,e:=ts.Client().Do(req);if e!=nil{t.Fatal(e)};defer res.Body.Close()
  raw,e:=io.ReadAll(res.Body);if e!=nil{t.Fatal(e)}
  if res.StatusCode!=want{t.Fatalf("%s: %d want %d: %s",path,res.StatusCode,want,raw)}
  if out!=nil{if e=json.Unmarshal(raw,out);e!=nil{t.Fatal(e)}}
  return res
 }
 ch,e:=createChallenge(strings.Repeat("a",32),"",time.Now());if e!=nil{t.Fatal(e)}
 d:=ch.descriptor;txt,e:=compactDescriptor(d);if e!=nil||len(txt)!=133{t.Fatal("bad E1P2 QR")}
 png,e:=qrcodegen.Encode(txt,qrcodegen.Medium,224);if e!=nil{t.Fatal(e)}
 qr,e:=decodeQRImage(png);if e!=nil||qr!=txt{t.Fatalf("could not decode real QR: %v",e)}
 scanned,e:=expandDescriptor(qr);if e!=nil||scanned!=d||scanned.LAN!=""{t.Fatal("invalid decoded session")}
 poll:=strings.Repeat("b",64)
 start:=pairStart{d.Device,d.Nonce,d.Public,hashHex([]byte(d.Secret)),hashHex([]byte(poll))}
 q:=pairPoll{d.Nonce,poll}
 var expiry map[string]int64
 post("/v2/pair/start",start,false,false,false,403,nil)
 post("/v2/pair/start",start,true,false,false,200,&expiry)
 var again map[string]int64;post("/v2/pair/start",start,true,false,false,200,&again);if again["expires"]!=expiry["expires"]{t.Fatal("duplicate start extended expiry")}
 badStart:=start;badStart.Public=strings.Repeat("d",64);post("/v2/pair/start",badStart,true,false,false,409,nil)
 var reply pairPollReply
 post("/v2/pair/poll",q,true,false,false,200,&reply);if reply.State!="waiting"||reply.Envelope!=nil{t.Fatal("premature authorization")}
 post("/v2/pair/poll",pairPoll{d.Nonce,d.Secret},true,false,false,403,nil) // QR secret is not poll credential
 post("/v2/pair/poll",q,false,false,false,403,nil)
 post("/v2/admin/pair/approve",scanned,false,false,false,403,nil)
 var login map[string]string
 res:=post("/v1/admin/login",loginRequest{testUser,testPass},false,false,false,200,&login)
 cookie=res.Cookies()[0];csrf=login["csrf_token"]
 post("/v2/admin/pair/approve",scanned,false,true,false,403,nil)
 wrong:=scanned;wrong.Secret=strings.Repeat("f",64)
 post("/v2/admin/pair/approve",wrong,false,true,true,403,nil)
 wrong=scanned;wrong.Nonce=strings.Repeat("e",32)
 post("/v2/admin/pair/approve",wrong,false,true,true,403,nil)
 post("/v2/admin/pair/approve",scanned,false,true,true,200,nil)
 post("/v2/admin/pair/approve",scanned,false,true,true,200,nil)
 post("/v2/pair/poll",q,true,false,false,200,&reply)
 if reply.State!="approved"||reply.Envelope==nil{t.Fatal("approval not delivered")}
 var againPoll pairPollReply;post("/v2/pair/poll",q,true,false,false,200,&againPoll)
 if againPoll.Envelope==nil||*againPoll.Envelope!=*reply.Envelope{t.Fatal("non-idempotent envelope")}
 var grantCount int
 if e=s.db.QueryRow("SELECT count(*) FROM pair_grants WHERE nonce=?",d.Nonce).Scan(&grantCount);e!=nil||grantCount!=1{t.Fatal("duplicate grant")}
 badEnv:=*reply.Envelope;badEnv.IV=strings.Repeat("0",24)
 if _,e=ch.open(badEnv,time.Now());e==nil{t.Fatal("accepted altered envelope")}
 payload,e:=ch.open(*reply.Envelope,time.Now());if e!=nil||payload.Origin!=origin||payload.Device!=d.Device{t.Fatalf("invalid decrypted grant: %v",e)}
 if _,e=ch.open(*reply.Envelope,time.Now());e==nil{t.Fatal("replay accepted")}
 token:=strings.Repeat("1",64)
 enrollment:=enrollRequest{d.Device,d.Nonce,payload.Grant,hashHex([]byte(token))}
 post("/v1/devices/enroll",enrollment,true,false,false,200,nil)
 post("/v1/devices/enroll",enrollment,true,false,false,200,nil)
 wrongEnrollment:=enrollment;wrongEnrollment.TokenHash=strings.Repeat("f",64)
 post("/v1/devices/enroll",wrongEnrollment,true,false,false,409,nil)
 if _,e=s.db.Exec("UPDATE pair_sessions SET expires=? WHERE nonce=?",time.Now().Unix()-1,d.Nonce);e!=nil{t.Fatal(e)}
 post("/v2/pair/poll",q,true,false,false,403,nil)
 post("/v2/admin/pair/approve",scanned,false,true,true,403,nil)
 post("/v1/admin/pair/grant",scanned,false,true,true,404,nil)
 req,_:=http.NewRequest("GET",origin+"/v1/admin/devices",nil);req.AddCookie(cookie)
 res,e=ts.Client().Do(req);if e!=nil{t.Fatal(e)};defer res.Body.Close()
 var devices []deviceView;if e=json.NewDecoder(res.Body).Decode(&devices);e!=nil||len(devices)!=1||devices[0].ID!=d.Device{t.Fatal("device not registered")}
 t.Log("PASS: same-origin HTTPS PWA approval, QR proof, separate polling secret, one grant, idempotent enrollment, expiry and isolation")
}
