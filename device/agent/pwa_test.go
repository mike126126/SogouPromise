package main
import(
 "bytes"
 "encoding/json"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)
func TestCompactBrowserPairing(t *testing.T){
 ch,e:=createChallenge(strings.Repeat("a",32),"http://192.168.1.11:1234",time.Now());if e!=nil{t.Fatal(e)}
 txt,e:=compactDescriptor(ch.descriptor);if e!=nil||len(txt)!=141{t.Fatal("compact descriptor")}
 d,e:=expandDescriptor(txt);if e!=nil||d!=ch.descriptor{t.Fatal("round trip")}
 o:="https://192.168.1.10:5678"
 p:=pairPayload{o,strings.Repeat("b",64),d.Device,d.Nonce,time.Now().Add(time.Minute).Unix()}
 env,e:=sealPair(d,p);if e!=nil{t.Fatal(e)}
 h:=&envelopeReceiver{challenge:ch,host:"192.168.1.11:1234",browser:true,payload:make(chan pairPayload,1)}
 call:=func(method,origin string,want int){
  raw,_:=json.Marshal(env);r:=httptest.NewRequest(method,d.LAN+"/v1/pair/envelope",bytes.NewReader(raw))
  r.RemoteAddr="192.168.1.12:2000";r.Header.Set("Origin",origin);r.Header.Set("Content-Type","application/json")
  r.Header.Set("Access-Control-Request-Method","POST");r.Header.Set("Access-Control-Request-Private-Network","true")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s %s status %d expected %d",method,origin,w.Code,want)}
  if want==204&&w.Header().Get("Access-Control-Allow-Private-Network")!="true"{t.Fatal("missing PNA")}
 }
 call("OPTIONS",o,204)
 call("POST","https://192.168.1.20:5678",403)
 call("POST",o,202)
 call("POST",o,403)
}
