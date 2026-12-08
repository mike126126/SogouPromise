package main

import (
 "bytes"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

const testUser="fixture-admin"
const testPass="Synthetic-T3st!2026"
type testAPI struct{t *testing.T; s *store; ts *httptest.Server; csrf string; cookie *http.Cookie}
func makeTestAPI(t *testing.T,s *store)*testAPI{
 t.Helper();ts:=httptest.NewUnstartedServer(nil)
 a,e:=newAPI(s,"https://"+ts.Listener.Addr().String());if e!=nil{t.Fatal(e)}
 ts.Config.Handler=a;ts.StartTLS()
 return &testAPI{t:t,s:s,ts:ts}
}
func(a *testAPI)close(){a.ts.Close()}
func(a *testAPI)call(path string,body any,token string,admin,csrf bool,want int,out any)*http.Response{
 a.t.Helper()
 var payload []byte;var e error
 chunk,raw:=body.(uploadChunk)
 if raw{payload=chunk.Data}else{payload,e=json.Marshal(body);if e!=nil{a.t.Fatal(e)}}
 req,e:=http.NewRequest("POST",a.ts.URL+path,bytes.NewReader(payload));if e!=nil{a.t.Fatal(e)}
 req.Header.Set("Content-Type","application/json")
 if raw{
  id:=chunk.uploadIdentity;req.Header.Set("Content-Type","application/octet-stream")
  for k,v:=range map[string]string{"X-E1-Protocol":fmt.Sprint(id.Protocol),"X-E1-Device":id.Device,"X-E1-Record":id.Record,"X-E1-Format":id.Format,"X-E1-Size":fmt.Sprint(id.Bytes),"X-E1-SHA256":id.SHA,"X-E1-Offset":fmt.Sprint(chunk.Offset),"X-E1-Chunk-SHA256":chunk.ChunkSHA}{req.Header.Set(k,v)}
 }
 if token!=""{req.Header.Set("Authorization","Bearer "+token)}
 if admin&&a.cookie!=nil{req.AddCookie(a.cookie)}
 if csrf{req.Header.Set("X-CSRF-Token",a.csrf)}
 resp,e:=a.ts.Client().Do(req);if e!=nil{a.t.Fatal(e)}
 defer resp.Body.Close()
 rawBody,e:=io.ReadAll(resp.Body);if e!=nil{a.t.Fatal(e)}
 if resp.StatusCode!=want{a.t.Fatalf("%s got HTTP %d, want %d (%s)",path,resp.StatusCode,want,string(rawBody))}
 if out!=nil{if e=json.Unmarshal(rawBody,out);e!=nil{a.t.Fatal(e)}}
 return resp
}
func(a *testAPI)login(password string){
 a.t.Helper();var result map[string]string
 resp:=a.call("/v1/admin/login",loginRequest{testUser,password},"",false,false,200,&result)
 cs:=resp.Cookies()
 if len(cs)!=1||cs[0].Name!="__Host-e1_session"||!cs[0].Secure||!cs[0].HttpOnly||cs[0].SameSite!=http.SameSiteStrictMode||!validHex(result["csrf_token"],32){a.t.Fatal("session safeguards missing")}
 a.csrf=result["csrf_token"];a.cookie=cs[0]
}
func(a *testAPI)pair(device string)(string,enrollRequest){
 a.t.Helper();c,e:=createChallenge(device,"http://192.168.9.20:8765",time.Now());if e!=nil{a.t.Fatal(e)}
 a.call("/v1/admin/pair/grant",c.descriptor,"",false,false,403,nil)
 a.call("/v1/admin/pair/grant",c.descriptor,"",true,false,403,nil)
 var env pairEnvelope
 a.call("/v1/admin/pair/grant",c.descriptor,"",true,true,200,&env)
 bad:=env
 box:=[]byte(bad.Ciphertext);if box[len(box)-1]=='0'{box[len(box)-1]='1'}else{box[len(box)-1]='0'};bad.Ciphertext=string(box)
 if _,e=c.open(bad,time.Now());e==nil{a.t.Fatal("tampered envelope accepted")}
 p,e:=c.open(env,time.Now());if e!=nil||p.Origin!=a.ts.URL||p.Device!=device{a.t.Fatalf("envelope: %v",e)}
 if _,e=c.open(env,time.Now());e==nil{a.t.Fatal("local replay accepted")}
 token,e:=randomHex(32);if e!=nil{a.t.Fatal(e)}
 req:=enrollRequest{p.Device,p.Nonce,p.Grant,hashHex([]byte(token))}
 a.call("/v1/devices/enroll",req,"",false,false,200,nil)
 a.call("/v1/devices/enroll",req,"",false,false,200,nil) // same enrollment response can be retried
 replay:=req;replay.TokenHash=strings.Repeat("e",64)
 a.call("/v1/devices/enroll",replay,"",false,false,409,nil)
 return token,req
}
func fixture(n int,seed byte)[]byte{b:=make([]byte,n);for i:=range b{b[i]=byte(i%251)^seed};return b}
func TestServerCore(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)}
 defer func(){if s!=nil{s.close()}}()
 if e=s.assertWAL();e!=nil{t.Fatal(e)}
 if other,e:=openStore(dir);e==nil{other.close();t.Fatal("second server acquired database")}
 if e=s.setAdmin(testUser,"weak",false);e==nil{t.Fatal("weak password accepted")}
 if e=s.setAdmin(testUser,testPass,false);e!=nil{t.Fatal(e)}
 if e=s.setAdmin(testUser,testPass,false);e==nil{t.Fatal("second administrator accepted")}
 a:=makeTestAPI(t,s)
 defer func(){if a!=nil{a.close()}}()
 a.call("/v1/admin/login",loginRequest{testUser,"invalid"},"",false,false,401,nil)
 a.login(testPass)
 d1,d2:=strings.Repeat("1",32),strings.Repeat("2",32)
 tok1,oldGrant:=a.pair(d1)
 tok2,_:=a.pair(d2)
 fresh,e:=createChallenge(d1,"http://192.168.9.20:8765",time.Now());if e!=nil{t.Fatal(e)}
 a.call("/v1/admin/pair/grant",fresh.descriptor,"",true,true,409,nil)
 data:=fixture(2*chunkSize+123,0x5a);wave:=fixture(chunkSize+97,0xa5)
 rec:=strings.Repeat("b",64)
 mp:=uploadIdentity{1,d1,rec,"mp3",int64(len(data)),hashHex(data)}
 wv:=uploadIdentity{1,d1,rec,"wav",int64(len(wave)),hashHex(wave)}
 var r uploadReply
 a.call("/v1/uploads/status",mp,tok2,false,false,401,nil)
 a.call("/v1/uploads/status",wv,tok1,false,false,409,nil)
 a.call("/v1/uploads/status",mp,tok1,false,false,200,&r)
 if r.Offset!=0||r.Verified{t.Fatal("initial offset incorrect")}
 c:=uploadChunk{mp,0,hashHex(data[:chunkSize]),data[:chunkSize]}
 a.call("/v1/uploads/chunk",c,tok1,false,false,200,&r)
 if r.Offset!=chunkSize{t.Fatal("first offset not durable")}
 a.call("/v1/uploads/chunk",c,tok1,false,false,409,nil) // cannot append duplicate
 // Simulate crash after disk fsync, before SQLite offset commit.
 f,e:=os.OpenFile(s.objectPath(mp),os.O_WRONLY|os.O_APPEND,0600);if e!=nil{t.Fatal(e)}
 if _,e=f.Write([]byte("uncommitted tail"));e!=nil{f.Close();t.Fatal(e)}
 if e=f.Sync();e!=nil{f.Close();t.Fatal(e)};f.Close()
 a.close();a=nil;s.close();s=nil
 s,e=openStore(dir);if e!=nil{t.Fatal(e)}
 if e=s.assertWAL();e!=nil{t.Fatal(e)}
 a=makeTestAPI(t,s);a.login(testPass)
 a.call("/v1/uploads/status",mp,tok1,false,false,200,&r)
 if r.Offset!=chunkSize{t.Fatal("uncommitted bytes counted as received")}
 c=uploadChunk{mp,chunkSize,hashHex(data[chunkSize:2*chunkSize]),data[chunkSize:2*chunkSize]}
 a.call("/v1/uploads/chunk",c,tok1,false,false,200,&r)
 // Discarded response simulation: client queries server's committed offset.
 a.call("/v1/uploads/status",mp,tok1,false,false,200,&r)
 if r.Offset!=2*chunkSize{t.Fatal("ack loss recovery failed")}
 c=uploadChunk{mp,2*chunkSize,hashHex(data[2*chunkSize:]),data[2*chunkSize:]}
 a.call("/v1/uploads/chunk",c,tok1,false,false,200,&r)
 a.call("/v1/uploads/commit",mp,tok1,false,false,200,&r)
 if !r.Verified||r.Offset!=mp.Bytes||!validHex(r.Receipt,32){t.Fatal("verified MP3 receipt missing")}
 receipt:=r.Receipt;a.call("/v1/uploads/commit",mp,tok1,false,false,200,&r)
 if r.Receipt!=receipt{t.Fatal("commit not idempotent")}
 a.call("/v1/uploads/status",wv,tok1,false,false,200,&r)
 for off:=0;off<len(wave);{
  end:=off+chunkSize;if end>len(wave){end=len(wave)}
  c=uploadChunk{wv,int64(off),hashHex(wave[off:end]),wave[off:end]}
  a.call("/v1/uploads/chunk",c,tok1,false,false,200,&r);if r.Offset!=int64(end){t.Fatal("WAV offset")};off=end
 }
 a.call("/v1/uploads/commit",wv,tok1,false,false,200,&r)
 if !r.Verified||!verifyObject(s.objectPath(mp),mp.Bytes,mp.SHA)||!verifyObject(s.objectPath(wv),wv.Bytes,wv.SHA){t.Fatal("physical bytes verification failed")}
 // Device 2 cannot use its own token to access device 1 even with known record ID.
 a.call("/v1/uploads/status",mp,tok2,false,false,401,nil)
 // Password reset invalidates admin sessions, but the existing devices remain paired.
 newPass:="Fixture-N3w!Password"
 if e=s.setAdmin(testUser,newPass,true);e!=nil{t.Fatal(e)}
 a.call("/v1/admin/devices/revoke",map[string]string{"device_id":d1},"",true,true,403,nil)
 a.call("/v1/uploads/status",mp,tok1,false,false,200,&r)
 if r.Receipt!=receipt{t.Fatal("password reset lost recording or binding")}
 a.call("/v1/admin/login",loginRequest{testUser,testPass},"",false,false,401,nil)
 a.login(newPass)
 a.call("/v1/admin/devices/revoke",map[string]string{"device_id":d1},"",true,true,200,nil)
 a.call("/v1/uploads/status",mp,tok1,false,false,401,nil)
 a.call("/v1/devices/enroll",oldGrant,"",false,false,403,nil)
 newToken,_:=a.pair(d1)
 a.call("/v1/uploads/status",mp,newToken,false,false,200,&r)
 if r.Receipt!=receipt{t.Fatal("rebind destroyed prior recording")}
 // Simulate same-size local object corruption: do not return a verified receipt.
 if e=os.WriteFile(s.objectPath(mp),bytes.Repeat([]byte{0},int(mp.Bytes)),0600);e!=nil{t.Fatal(e)}
 a.call("/v1/uploads/status",mp,newToken,false,false,409,nil)
 // File database exists; tokens are hashes, not raw credentials.
 var count int
 if e=s.db.QueryRow("SELECT count(*) FROM devices WHERE token_hash IN (?,?)",tok1,newToken).Scan(&count);e!=nil||count!=0{t.Fatal("raw device token stored")}
 if _,e=os.Stat(filepath.Join(dir,"app.sqlite"));e!=nil{t.Fatal(e)}
 t.Log("PASS: SQLite WAL/FULL, exclusive store, admin/session reset, encrypted pairing and replay protection, device isolation, durable chunk resume, MP3/WAV order, idempotent commit, revoke/rebind, object integrity")
}
func TestPairExpiryAndWrongChallenge(t *testing.T){
 now:=time.Now();d:=strings.Repeat("a",32)
 c,e:=createChallenge(d,"http://192.168.1.8:9999",now);if e!=nil{t.Fatal(e)}
 p:=pairPayload{"https://example.invalid",strings.Repeat("b",64),d,c.descriptor.Nonce,now.Add(time.Minute).Unix()}
 env,e:=sealPair(c.descriptor,p);if e!=nil{t.Fatal(e)}
 if _,e=c.open(env,now.Add(6*time.Minute));e==nil{t.Fatal("expired local challenge accepted")}
 other,e:=createChallenge(d,c.descriptor.LAN,now);if e!=nil{t.Fatal(e)}
 if _,e=other.open(env,now);e==nil{t.Fatal("wrong challenge accepted")}
}
func TestPlainHTTPForbidden(t *testing.T){
 s:=&api{}
 w:=httptest.NewRecorder();s.ServeHTTP(w,httptest.NewRequest("POST","http://localhost/v1/admin/login",nil))
 if w.Code!=400{t.Fatal("plaintext request accepted")}
}
