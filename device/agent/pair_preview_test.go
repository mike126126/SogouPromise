package main
import(
 "bytes"
 "encoding/json"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)
func TestActualPairRelayHandler(t *testing.T){
 now:=time.Now()
 d:=strings.Repeat("1",32)
 ch,e:=createChallenge(d,"http://192.168.1.10:9999",now);if e!=nil{t.Fatal(e)}
 p:=pairPayload{"https://192.168.1.11:9998",strings.Repeat("b",64),d,ch.descriptor.Nonce,now.Add(time.Minute).Unix()}
 env,e:=sealPair(ch.descriptor,p);if e!=nil{t.Fatal(e)}
 h:=&envelopeReceiver{challenge:ch,host:"192.168.1.10:9999",peer:"192.168.1.11",payload:make(chan pairPayload,1)}
 call:=func(peer string,v pairEnvelope,want int){t.Helper();raw,_:=json.Marshal(v);req:=httptest.NewRequest("POST",ch.descriptor.LAN+"/v1/pair/envelope",bytes.NewReader(raw));req.RemoteAddr=peer+":1234";req.Header.Set("Content-Type","application/json");w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=want{t.Fatalf("relay status %d want %d",w.Code,want)}}
 call("192.168.1.12",env,403)
 bad:=env;bad.Ciphertext="00";call("192.168.1.11",bad,403)
 call("192.168.1.11",env,202)
 select{case got:=<-h.payload:if got!=p{t.Fatal("wrong decrypted payload")};default:t.Fatal("missing envelope")}
 call("192.168.1.11",env,403)
}
