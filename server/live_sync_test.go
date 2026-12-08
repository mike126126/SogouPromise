package main
import(
 "bytes"
 "crypto/tls"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
func TestLiveGateMultipleAndDurable(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 db:=filepath.Join(dir,"db")
 s,e:=openStore(db);if e!=nil{t.Fatal(e)}
 defer func(){if s!=nil{s.close()}}()
 if e=s.setAdmin(testUser,testPass,false);e!=nil{t.Fatal(e)}
 a:=makeTestAPI(t,s);a.login(testPass)
 dev:=strings.Repeat("a",32);tok,_:=a.pair(dev);a.close()
 var out bytes.Buffer
 api,e:=newAPI(s,"https://192.168.1.10:18443");if e!=nil{t.Fatal(e)}
 gate,e:=newLiveGate(http.NotFoundHandler(),api,"192.168.1.11",dev,&out);if e!=nil{t.Fatal(e)}
 call:=func(endpoint string,body any,token,peer string,want int)[]byte{
  t.Helper()
  raw,e:=json.Marshal(body);if e!=nil{t.Fatal(e)}
  chunk,isChunk:=body.(uploadChunk);if isChunk{raw=chunk.Data}
  req:=httptest.NewRequest("POST","https://192.168.1.10:18443"+endpoint,bytes.NewReader(raw));req.TLS=&tls.ConnectionState{};req.RemoteAddr=peer+":1234"
  req.Header.Set("Authorization","Bearer "+token);req.Header.Set("Content-Type","application/json")
  if isChunk{
   id:=chunk.uploadIdentity;req.Header.Set("Content-Type","application/octet-stream")
   for k,v:=range map[string]string{"X-E1-Protocol":fmt.Sprint(id.Protocol),"X-E1-Device":id.Device,"X-E1-Record":id.Record,"X-E1-Format":id.Format,"X-E1-Size":fmt.Sprint(id.Bytes),"X-E1-SHA256":id.SHA,"X-E1-Offset":fmt.Sprint(chunk.Offset),"X-E1-Chunk-SHA256":chunk.ChunkSHA}{req.Header.Set(k,v)}
  }
  w:=httptest.NewRecorder();gate.ServeHTTP(w,req)
  if w.Code!=want{t.Fatalf("%s got %d want %d: %s",endpoint,w.Code,want,w.Body.String())}
  return w.Body.Bytes()
 }

 mk:=func(key string)realAllow{return realAllow{uploadIdentity{1,dev,strings.Repeat(key,64),"mp3",5,hashHex([]byte("audio"))},uploadIdentity{1,dev,strings.Repeat(key,64),"wav",4,hashHex([]byte("wave"))}}}
 upload:=func(action string,body any,want int)[]byte{return call("/v1/uploads/"+action,body,tok,"192.168.1.11",want)}
 p:=mk("c");upload("status",p.MP3,403)
 md:=liveMetadata{dev,p.MP3.Record,1,"2026-12-07"}
 call("/v3/sync/record",md,tok,"192.168.1.12",403)
 call("/v3/sync/record",md,strings.Repeat("f",64),"192.168.1.11",401)
 for i,key:=range []string{"c","d","e"}{
  p:=mk(key);typ:=1;if i==2{typ=7}
  md:=liveMetadata{dev,p.MP3.Record,typ,"2026-12-07"}
  call("/v3/sync/record",md,tok,"192.168.1.11",200);call("/v3/sync/record",md,tok,"192.168.1.11",200)
  changed:=md;changed.Created="other";call("/v3/sync/record",changed,tok,"192.168.1.11",409)
  if typ==7{upload("status",p.WAV,403)}else{upload("status",p.WAV,409)}
  upload("status",p.MP3,200)
  upload("chunk",uploadChunk{p.MP3,0,hashHex([]byte("audio")),[]byte("audio")},200)
  upload("commit",p.MP3,200);upload("commit",p.MP3,200)
  other:=p.MP3;other.SHA=strings.Repeat("f",64);upload("status",other,409)
  if typ!=7{
   upload("status",p.WAV,200)
   upload("chunk",uploadChunk{p.WAV,0,hashHex([]byte("wave")),[]byte("wave")},200)
   upload("commit",p.WAV,200)
  }
 }
 s.close();s=nil
 if e=verifyLive(dir,dev,&out);e!=nil{t.Fatal(e)}
 if !strings.Contains(out.String(),"records=3 complete=3 pending=0 verified_assets=5"){t.Fatal(out.String())}
 t.Log("PASS: one authorized E1; three recordings, memo, idempotency, isolation, MP3 before WAV, durable SHA256")
}
