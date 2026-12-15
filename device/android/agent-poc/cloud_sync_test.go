package main

import (
 "context"
 "crypto/x509"
 "encoding/json"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "strconv"
 "strings"
 "sync"
 "testing"
)

func TestAndroidSyncResumeAndNoFallback(t *testing.T){
 audio:=[]byte(strings.Repeat("wav",400000))
 device,record:=strings.Repeat("a",32),strings.Repeat("b",64)
 token:=strings.Repeat("c",64)
 m:=syncRegistration{device,record,1,"2026-12-15 12:00:00","测试","local","wav",int64(len(audio)),digest(audio)}
 id:=syncAudio{1,device,record,m.Format,m.Size,m.SHA}
 var mu sync.Mutex
 offset:=int64(0);committed:=false;registered:=false;failOnce:=true;oldServer:=false;transcripts:=0
 var chunkOffsets []int64
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();defer mu.Unlock()
  if r.Header.Get("Authorization")!="Bearer "+token{t.Error("wrong token");http.Error(w,"unauthorized",401);return}
  send:=func(v any){_ =json.NewEncoder(w).Encode(v)}
  switch r.URL.Path{
  case "/v3/android/record":
   if oldServer{http.NotFound(w,r);return}
   var got syncRegistration
   if json.NewDecoder(r.Body).Decode(&got)!=nil||got!=m{t.Error("wrong registration");http.Error(w,"bad",400);return}
   registered=true;send(map[string]string{"record_id":record,"engine":"local"})
  case "/v1/uploads/status","/v1/uploads/commit":
   var got syncAudio
   if !registered||oldServer||json.NewDecoder(r.Body).Decode(&got)!=nil||got!=id{t.Error("wrong upload identity");http.Error(w,"bad",400);return}
   if r.URL.Path=="/v1/uploads/commit"{if offset!=id.Size{t.Error("premature commit");http.Error(w,"bad",409);return};committed=true}
   reply:=syncReply{syncAudio:id,Offset:offset,Verified:committed}
   if committed{reply.Receipt=strings.Repeat("d",64)};send(reply)
  case "/v1/uploads/chunk":
   b,e:=io.ReadAll(io.LimitReader(r.Body,syncChunkSize+1));n,ne:=strconv.ParseInt(r.Header.Get("X-E1-Offset"),10,64)
   if !registered||oldServer||e!=nil||ne!=nil||n!=offset||len(b)>syncChunkSize||offset+int64(len(b))>id.Size||string(b)!=string(audio[offset:offset+int64(len(b))])||r.Header.Get("X-E1-Chunk-SHA256")!=digest(b)||r.Header.Get("X-E1-SHA256")!=id.SHA{t.Error("bad chunk");http.Error(w,"bad",400);return}
   chunkOffsets=append(chunkOffsets,offset);offset+=int64(len(b))
   if failOnce{failOnce=false;http.Error(w,"reply lost after durable write",503);return}
   send(syncReply{syncAudio:id,Offset:offset})
  case "/v3/android/transcript":
   var v syncTranscript
   if !committed||oldServer||r.Header.Get("X-E1-Device")!=device||json.NewDecoder(r.Body).Decode(&v)!=nil||v.AudioSHA!=id.SHA||v.Text!="本地结果"{t.Error("bad local result");http.Error(w,"bad",400);return}
   raw,_:=json.Marshal(v);transcripts++;send(map[string]string{"record_id":record,"transcript_sha256":digest(raw)})
  default:t.Error("unexpected fallback endpoint "+r.URL.Path);http.NotFound(w,r)
  }
 }))
 defer srv.Close()
 roots:=x509.NewCertPool();roots.AddCert(srv.Certificate())
 tr,e:=newSyncTransport(cloudHTTP(roots),cloudDisk{Schema:1,Device:device,Origin:srv.URL,Token:token});if e!=nil{t.Fatal(e)}
 f,e:=os.CreateTemp(t.TempDir(),"spool");if e!=nil{t.Fatal(e)};defer f.Close()
 if _,e=f.Write(audio);e!=nil{t.Fatal(e)}
 guard:=func()error{return nil};ctx:=context.Background()
 if _,e=tr.upload(ctx,m,f,guard);e==nil{t.Fatal("lost response not detected")}
 receipt,e:=tr.upload(ctx,m,f,guard);if e!=nil||!receipt.Verified{t.Fatal(receipt,e)}
 if e=tr.submitLocal(ctx,m,receipt,"本地结果",nil,guard);e!=nil{t.Fatal(e)}
 mu.Lock();if len(chunkOffsets)!=2||chunkOffsets[0]!=0||chunkOffsets[1]!=syncChunkSize||transcripts!=1{mu.Unlock();t.Fatal("resume from wrong offset")};oldServer=true;mu.Unlock()
 if _,e=tr.upload(ctx,m,f,guard);e==nil{t.Fatal("old server was accepted")}
 bad:=m;bad.SHA=strings.Repeat("f",64)
 if _,e=tr.upload(ctx,bad,f,guard);e==nil{t.Fatal("wrong file digest accepted")}
}
