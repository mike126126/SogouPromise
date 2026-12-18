package main

import (
 "bytes"
 "context"
 "crypto/x509"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "sync"
 "sync/atomic"
 "time"
)

const fixtureToken = "synthetic-loopback-token-only-0001"

type fixtureUpload struct{
 id uploadIdentity
 data []byte
 committed bool
}
type fixtureServer struct{
 mu sync.Mutex
 uploads map[string]*fixtureUpload
 requests int
 events []string
 loseNext bool
 wrongReply bool
 deny bool
 denyChunk bool
 slowNext bool
 started chan struct{}
}
func newFixtureServer()*fixtureServer{return &fixtureServer{uploads:map[string]*fixtureUpload{}}}
func (s *fixtureServer) ServeHTTP(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost||r.Header.Get("Authorization")!="Bearer "+fixtureToken{http.Error(w,"unauthorized",401);return}
 s.mu.Lock();s.requests++
 if s.deny{s.mu.Unlock();http.Error(w,"unauthorized",401);return}
 if s.slowNext{
  s.slowNext=false;ch:=s.started;s.mu.Unlock();close(ch)
  // The client must cancel the in-flight network call on the recording guard.
  // This handler does not accept any audio bytes in the slow request.
  select{case <-r.Context().Done():case <-time.After(5*time.Second):}
  return
 }
 defer s.mu.Unlock()
 var id uploadIdentity;var payload uploadChunk
 action:=strings.TrimPrefix(r.URL.Path,"/v1/uploads/")
 if action=="chunk"&&s.denyChunk{http.Error(w,"simulated gateway denial",403);return}
 switch action{
 case "chunk":
  var e error
  if r.Header.Get("Content-Type")!="application/octet-stream"{http.Error(w,"bad content type",400);return}
  id.Protocol,e=strconv.Atoi(r.Header.Get("X-E1-Protocol"));if e!=nil{http.Error(w,"bad protocol",400);return}
  id.Device=r.Header.Get("X-E1-Device");id.Record=r.Header.Get("X-E1-Record");id.Format=r.Header.Get("X-E1-Format");id.SHA=r.Header.Get("X-E1-SHA256")
  id.Bytes,e=strconv.ParseInt(r.Header.Get("X-E1-Size"),10,64);if e!=nil{http.Error(w,"bad size",400);return}
  payload.Offset,e=strconv.ParseInt(r.Header.Get("X-E1-Offset"),10,64);if e!=nil{http.Error(w,"bad offset",400);return}
  payload.ChunkSHA=r.Header.Get("X-E1-Chunk-SHA256")
  payload.Data,e=io.ReadAll(http.MaxBytesReader(w,r.Body,chunkSize))
  if e!=nil{http.Error(w,"bad body",400);return};payload.uploadIdentity=id
 case "status","commit":
  dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384));dec.DisallowUnknownFields()
  if dec.Decode(&id)!=nil{http.Error(w,"bad identity",400);return}
  var extra any;if dec.Decode(&extra)!=io.EOF{http.Error(w,"bad body",400);return}
 default:http.NotFound(w,r);return
 }
 if id.Protocol!=1||len(id.Device)!=32||!validDigest(id.Record)||!validDigest(id.SHA)||(id.Format!="mp3"&&id.Format!="wav")||id.Bytes<=0||id.Bytes>4*1024*1024{http.Error(w,"bad identity",400);return}
 key:=id.Device+":"+id.Record+":"+id.Format+":"+id.SHA
 u:=s.uploads[key]
 if u==nil{u=&fixtureUpload{id:id};s.uploads[key]=u}
 if u.id!=id{http.Error(w,"conflict",409);return}
 if action=="chunk"{
  n:=int64(len(payload.Data))
  if u.committed||payload.Offset!=int64(len(u.data))||n<=0||n>chunkSize||payload.Offset+n>id.Bytes||digest(payload.Data)!=payload.ChunkSHA{http.Error(w,"invalid chunk",409);return}
  u.data=append(u.data,payload.Data...)
  s.events=append(s.events,id.Format+":chunk")
  if s.loseNext{s.loseNext=false;http.Error(w,"simulated lost acknowledgement",503);return}
 }
 if action=="commit"{
  if int64(len(u.data))!=id.Bytes||digest(u.data)!=id.SHA{http.Error(w,"whole hash disagreement",409);return}
  if !u.committed{s.events=append(s.events,id.Format+":commit")}
  u.committed=true
 }
 reply:=uploadReply{uploadIdentity:id,Offset:int64(len(u.data)),Verified:u.committed}
 if u.committed{reply.Receipt="fixture-receipt-"+id.SHA}
 if s.wrongReply{reply.SHA=strings.Repeat("f",64)}
 w.Header().Set("Content-Type","application/json")
 _=json.NewEncoder(w).Encode(reply)
}
func fixtureHTTPS(s *fixtureServer)(*httptest.Server,*uploadClient,error){
 ts:=httptest.NewTLSServer(s)
 roots:=x509.NewCertPool();roots.AddCert(ts.Certificate())
 c,e:=newUploadClient(ts.URL,fixtureToken,roots)
 if e!=nil{ts.Close();return nil,nil,e};return ts,c,nil
}
func fixtureData(n int, seed byte)[]byte{b:=make([]byte,n);for i:=range b{b[i]=byte(i%251)^seed};return b}
func transportSelftest(out io.Writer)error{
 tmp,e:=os.MkdirTemp("","e1-transport-selftest-");if e!=nil{return e};defer os.RemoveAll(tmp)
 tmp,e=filepath.EvalSymlinks(tmp);if e!=nil{return e}
 root:=filepath.Join(tmp,"synthetic");qdir:=filepath.Join(tmp,"queue")
 for _,p:=range []string{root,qdir}{if e=os.Mkdir(p,0700);e!=nil{return e}}
 r:=row{ID:1,Type:1,Created:"fixture-date",Playback:filepath.Join(root,"synthetic.mp3"),Wave:filepath.Join(root,"synthetic.wav")}
 mp:=fixtureData(chunkSize*2+123,0x5a);wv:=fixtureData(chunkSize+97,0xa5)
 if e=os.WriteFile(r.Playback,mp,0600);e!=nil{return e}
 if e=os.WriteFile(r.Wave,wv,0600);e!=nil{return e}
 s,e:=loadState(qdir);if e!=nil{return e}
 observe:=func(){now:=time.Now();obs:=map[string]observation{};for i:=0;i<3;i++{reconcile(s,[]row{r},root,now.Add(time.Duration(i)*3*time.Second),obs,map[string]bool{},true,6*time.Second)}}
 observe()
 save:=func(v *state)error{return atomicJSON(filepath.Join(qdir,"queue.json"),snapshot(v,v))}
 if e=save(s);e!=nil{return e}
 fixture:=newFixtureServer();ts,c,e:=fixtureHTTPS(fixture);if e!=nil{return e};defer ts.Close();defer c.close()
 ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 var blocked int32
 guard:=func()bool{return atomic.LoadInt32(&blocked)==0}
 step:=func()error{return transferOne(ctx,c,s,root,guard,save)}
 recID:=identity(s.DeviceID,r)
 rec:=func()*record{return s.Records[recID]}
 if p:=plan(s);len(p)!=1||p[0].Format!="mp3"{return errors.New("MP3-only initial plan failed")}
 // Verify HTTPS trust and redirect policy (no insecure TLS fallback).
 untrusted,e:=newUploadClient(ts.URL,fixtureToken,x509.NewCertPool());if e!=nil{return e}
 e=transferOne(ctx,untrusted,s,root,guard,save);untrusted.close()
 if e==nil{return errors.New("untrusted HTTPS certificate accepted")}
 if _,e=newUploadClient("http://127.0.0.1",fixtureToken,nil);e==nil{return errors.New("plain HTTP accepted")}
 fmt.Fprintln(out,"PASS: HTTPS certificate verification; HTTP rejected")
 // Real recovery test: the upload status is valid, but the gateway rejects
 // the first chunk. The original record ID and bytes must remain intact.
 fixture.mu.Lock();fixture.denyChunk=true;fixture.mu.Unlock()
 q:=transferSchedule{};now:=time.Now()
 if ran,err:=q.tick(now,step);!ran||err==nil||q.blocked||rec().MP3.ConfirmedOffset!=0{return errors.New("chunk denial not recoverable")}
 stage,status:=uploadHTTPStage(q.lastError);if stage!="chunk"||status!=403{return errors.New("wrong chunk diagnostics")}
 fixture.mu.Lock();fixture.denyChunk=false;fixture.mu.Unlock()
 if ran,_:=q.tick(now.Add(time.Second),step);ran{return errors.New("403 retry ignored backoff")}
 if ran,err:=q.tick(q.next,step);!ran||err!=nil{return fmt.Errorf("403 automatic retry failed: %v",err)}
 if rec().MP3.ConfirmedOffset!=chunkSize||verified(rec().MP3)||len(plan(s))!=1{return errors.New("first chunk state incorrect")}
 fmt.Fprintln(out,"PASS: HTTP 403 chunk recovery without restart; first 1 MiB chunk durably acknowledged")
 fixture.mu.Lock();fixture.loseNext=true;fixture.mu.Unlock()
 e=step();if e==nil||rec().MP3.ConfirmedOffset!=chunkSize{return errors.New("lost acknowledgement incorrectly persisted")}
 d,retry:=retryDelay(0,e);if !retry||d!=2*time.Second{return errors.New("retry policy failed")}
 // Simulate Agent restart: reopen persistent state, re-observe stable file.
 s,e=loadState(qdir);if e!=nil{return e};observe()
 if rec().MP3.ConfirmedOffset!=chunkSize||rec().MP3.Receipt!=""{return errors.New("restart lost confirmed offset or invented receipt")}
 if e=step();e!=nil{return e};if rec().MP3.ConfirmedOffset!=int64(len(mp))||verified(rec().MP3){return errors.New("server offset resume failed")}
 fixture.mu.Lock();eventsBefore:=len(fixture.events);requestBefore:=fixture.requests;fixture.mu.Unlock()
 atomic.StoreInt32(&blocked,1)
 if e=step();!errors.Is(e,errRecordingBusy){return errors.New("recording guard failed closed")}
 fixture.mu.Lock();unchanged:=fixture.requests==requestBefore&&len(fixture.events)==eventsBefore;fixture.mu.Unlock()
 if !unchanged{return errors.New("busy guard sent a request")}
 fmt.Fprintln(out,"PASS: lost acknowledgement + queue reload + server offset resume; no duplicate bytes")
 fmt.Fprintln(out,"PASS: recording/paused writer guard blocks new requests")
 atomic.StoreInt32(&blocked,0)
 // Test cancellation of an existing request (no data accepted).
 fixture.mu.Lock();fixture.slowNext=true;fixture.started=make(chan struct{});started:=fixture.started;fixture.mu.Unlock()
 done:=make(chan error,1);go func(){done<-step()}()
 select{case <-started:case <-ctx.Done():<-done;return errors.New("slow fixture request not reached")}
 atomic.StoreInt32(&blocked,1)
 select{
 case e=<-done:if !errors.Is(e,errRecordingBusy){return fmt.Errorf("in-flight guard error: %v",e)}
 case <-time.After(4*time.Second):cancel();<-done;return errors.New("in-flight request not canceled promptly")
 }
 atomic.StoreInt32(&blocked,0)
 if verified(rec().MP3){return errors.New("canceled request invented receipt")}
 fmt.Fprintln(out,"PASS: in-flight HTTPS request canceled when recording guard becomes busy")
 // Wrong identity must not unlock WAV.
 fixture.mu.Lock();fixture.wrongReply=true;fixture.mu.Unlock()
 if e=step();e==nil||verified(rec().MP3){return errors.New("bad server identity accepted")}
 fixture.mu.Lock();fixture.wrongReply=false;fixture.deny=true;fixture.mu.Unlock()
 if e=step();e==nil{return errors.New("unauthorized response accepted")}
 if d,retry=retryDelay(0,e);!retry||d!=30*time.Second{return errors.New("unauthorized response must retry safely")}
 fixture.mu.Lock();fixture.deny=false;fixture.mu.Unlock()
 if e=step();e!=nil{return e}
 if !verified(rec().MP3)||len(plan(s))!=1||plan(s)[0].Format!="wav"{return errors.New("MP3 commit did not unlock WAV")}
 fmt.Fprintln(out,"PASS: mismatched reply and auth failure rejected; verified MP3 receipt unlocks WAV")
 for i:=0;i<8&&len(plan(s))>0;i++{if e=step();e!=nil{return e}}
 if !verified(rec().WAV)||len(plan(s))!=0{return errors.New("WAV did not complete")}
 fixture.mu.Lock()
 var mOK,wOK bool;for _,u:=range fixture.uploads{if u.id.Format=="mp3"{mOK=u.committed&&bytes.Equal(mp,u.data)}else if u.id.Format=="wav"{wOK=u.committed&&bytes.Equal(wv,u.data)}}
 events:=append([]string(nil),fixture.events...);fixture.mu.Unlock()
 if !mOK||!wOK{return errors.New("fixture received different bytes")}
 if strings.Join(events,",")!="mp3:chunk,mp3:chunk,mp3:chunk,mp3:commit,wav:chunk,wav:chunk,wav:commit"{return fmt.Errorf("wrong transfer sequence: %v",events)}
 saved,e:=loadState(qdir);if e!=nil{return e};if !verified(saved.Records[recID].MP3)||!verified(saved.Records[recID].WAV){return errors.New("final verified receipts were not persisted")}
 for name,expect:=range map[string][]byte{r.Playback:mp,r.Wave:wv}{b,er:=os.ReadFile(name);if er!=nil||!bytes.Equal(b,expect){return errors.New("synthetic source was changed")}}
 fmt.Fprintln(out,"PASS: MP3 before WAV; full SHA256, exact bytes, durable verified receipts, source unchanged")
 fmt.Fprintln(out,"PASS: TRANSPORT_SELFTEST_COMPLETE; synthetic loopback HTTPS only; no OEM recording accessed")
 return nil
}
