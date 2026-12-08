package main
import("bytes";"crypto/tls";"encoding/json";"net/http";"net/http/httptest";"os";"strings";"testing")
func TestRealGateExplicitAdmission(t *testing.T){
 d:=t.TempDir();if e:=os.Chmod(d,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(d);if e!=nil{t.Fatal(e)};defer s.close()
 if e=s.setAdmin(testUser,testPass,false);e!=nil{t.Fatal(e)}
 a:=makeTestAPI(t,s);defer a.close();a.login(testPass)
 dev:=strings.Repeat("a",32);tok,_:=a.pair(dev)
 key:=strings.Repeat("b",64);m:=[]byte("new MP3 test");w:=[]byte("new WAV test")
 allow:=realAllow{uploadIdentity{1,dev,key,"mp3",int64(len(m)),hashHex(m)},uploadIdentity{1,dev,key,"wav",int64(len(w)),hashHex(w)}}
 api,e:=newAPI(s,a.ts.URL);if e!=nil{t.Fatal(e)}
 gate:=&realGate{http.NotFoundHandler(),api,"192.168.55.142",allow}
 call:=func(id uploadIdentity,peer,token string,want int){
  t.Helper();b,_:=json.Marshal(id);r:=httptest.NewRequest("POST","https://192.168.55.183:18443/v1/uploads/status",bytes.NewReader(b));r.TLS=&tls.ConnectionState{};r.RemoteAddr=peer+":1234";r.Header.Set("Content-Type","application/json");r.Header.Set("Authorization","Bearer "+token)
  res:=httptest.NewRecorder();gate.ServeHTTP(res,r);if res.Code!=want{t.Fatalf("got %d want %d",res.Code,want)}
 }
 other:=allow.MP3;other.Record=strings.Repeat("c",64)
 call(other,"192.168.55.142",tok,403)
 call(allow.MP3,"192.168.55.143",tok,403)
 call(allow.MP3,"192.168.55.142",strings.Repeat("e",64),401)
 call(allow.WAV,"192.168.55.142",tok,409)
 call(allow.MP3,"192.168.55.142",tok,200)
 t.Log("PASS: explicitly admitted pair only, E1 peer/auth required and WAV blocked until MP3 receipt")
}
