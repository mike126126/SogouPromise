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
func TestSyncPreviewPermitCheckpointAndResume(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 db:=filepath.Join(dir,"db")
 s,e:=openStore(db);if e!=nil{t.Fatal(e)}
 defer func(){if s!=nil{s.close()}}()
 if e=s.setAdmin(testUser,testPass,false);e!=nil{t.Fatal(e)}
 a:=makeTestAPI(t,s);a.login(testPass)
 dev:=strings.Repeat("a",32);tok,_:=a.pair(dev);a.close()
 path:=filepath.Join(dir,"permit.json")
 p:=syncPermit{1,dev,strings.Repeat("b",32),[]realAllow{}}
 if e=saveSyncPermit(path,p);e!=nil{t.Fatal(e)}
 mk:=func(key string)realAllow{
  return realAllow{uploadIdentity{1,dev,strings.Repeat(key,64),"mp3",5,hashHex([]byte("audio"))},uploadIdentity{1,dev,strings.Repeat(key,64),"wav",4,hashHex([]byte("wave"))}}
 }
 pair,second,third:=mk("c"),mk("d"),mk("e")
 api,e:=newAPI(s,"https://192.168.1.10:18443");if e!=nil{t.Fatal(e)}
 gate,e:=newSyncGate(http.NotFoundHandler(),api,"192.168.1.11",path);if e!=nil{t.Fatal(e)}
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
 admit:=func(pair realAllow,want int){call("/preview/sync/admit",syncRequest{p.Session,pair},tok,"192.168.1.11",want)}
 upload:=func(action string,body any,want int)[]byte{return call("/v1/uploads/"+action,body,tok,"192.168.1.11",want)}
 upload("status",pair.MP3,403)
 call("/preview/sync/admit",syncRequest{p.Session,pair},tok,"192.168.1.12",403)
 call("/preview/sync/admit",syncRequest{p.Session,pair},strings.Repeat("f",64),"192.168.1.11",401)
 call("/preview/sync/admit",syncRequest{strings.Repeat("f",32),pair},tok,"192.168.1.11",403)
 // A preexisting indexed upload is not admitted as a new test recording.
 historical:=mk("1")
 if _,e=s.db.Exec("INSERT INTO uploads(device_id,record_id,format,sha256,size) VALUES(?,?,?,?,?)",dev,historical.MP3.Record,"mp3",historical.MP3.SHA,historical.MP3.Bytes);e!=nil{t.Fatal(e)}
 admit(historical,403)
 admit(pair,200);admit(pair,200)
 changed:=pair;changed.MP3.SHA=strings.Repeat("f",64);admit(changed,409)
 upload("status",pair.WAV,409)
 upload("status",pair.MP3,200)
 c:=uploadChunk{pair.MP3,0,hashHex([]byte("audio")),[]byte("audio")}
 upload("chunk",c,200)
 s.close();s=nil
 var out bytes.Buffer
 if e=verifySync(dir,path,"checkpoint",&out);e!=nil{t.Fatal(e)}
 s,e=openStore(db);if e!=nil{t.Fatal(e)}
 api,e=newAPI(s,"https://192.168.1.10:18443");if e!=nil{t.Fatal(e)}
 gate,e=newSyncGate(http.NotFoundHandler(),api,"192.168.1.11",path);if e!=nil{t.Fatal(e)}
 admit(pair,200);admit(second,200);admit(third,403)
 var reply uploadReply
 if e=json.Unmarshal(upload("status",pair.MP3,200),&reply);e!=nil||reply.Offset!=5||reply.Verified{t.Fatal("restart offset incorrect")}
 upload("chunk",c,409)
 upload("commit",pair.MP3,200)
 upload("status",second.MP3,200)
 upload("chunk",uploadChunk{second.MP3,0,hashHex([]byte("audio")),[]byte("audio")},200)
 upload("commit",second.MP3,200)
 for _,v:=range []realAllow{pair,second}{
  upload("status",v.WAV,200)
  upload("chunk",uploadChunk{v.WAV,0,hashHex([]byte("wave")),[]byte("wave")},200)
  upload("commit",v.WAV,200)
 }
 s.close();s=nil
 if e=verifySync(dir,path,"done",&out);e!=nil{t.Fatal(e)}
 t.Log("PASS: session/peer/auth, historical and third admission refused; persisted ledger, checkpoint offset, no duplicate chunk; four assets independently verified")
}
