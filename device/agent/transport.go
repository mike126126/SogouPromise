package main

import (
 "bytes"
 "context"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "time"
)

const chunkSize = 1024 * 1024
const protocolVersion = 1
var errRecordingBusy = errors.New("recording or writer check unavailable")
var errSourceChanged = errors.New("source changed: reobserve before upload")

// The future authenticated service must bind every operation to the device token,
// enforce the expected digest/size/format, and return only committed offsets.
// No filenames, raw OEM paths, or titles are sent by this protocol.
type uploadIdentity struct {
 Protocol int `json:"protocol"`
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Format string `json:"format"`
 Bytes int64 `json:"size"`
 SHA string `json:"sha256"`
}
type uploadReply struct {
 uploadIdentity
 Offset int64 `json:"offset"`
 Verified bool `json:"verified"`
 Receipt string `json:"receipt,omitempty"`
}
type uploadChunk struct {
 uploadIdentity
 Offset int64 `json:"offset"`
 ChunkSHA string `json:"chunk_sha256"`
 // Raw binary request body: no base64 expansion.
 Data []byte `json:"-"`
}
type uploadClient struct {
 base string
 token string
 client *http.Client
}
func newUploadClient(base, token string, roots *x509.CertPool)(*uploadClient,error){
 u,e:=url.Parse(base)
 if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||(u.Path!=""&&u.Path!="/"){return nil,errors.New("HTTPS origin required")}
 if len(token)<24||len(token)>2048||strings.ContainsAny(token,"\r\n\t "){return nil,errors.New("device token required")}
 tr:=&http.Transport{
  TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12,RootCAs:roots},
  MaxIdleConns:2, MaxIdleConnsPerHost:1, IdleConnTimeout:30*time.Second,
  TLSHandshakeTimeout:8*time.Second, ResponseHeaderTimeout:12*time.Second,
  DisableCompression:true,
 }
 c:=&http.Client{Transport:tr,Timeout:20*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 return &uploadClient{strings.TrimSuffix(base,"/"),token,c},nil
}
func (c *uploadClient) close(){c.client.CloseIdleConnections()}
type requestFailure struct { status int; retry bool }
func (e requestFailure) Error()string{return fmt.Sprintf("upload HTTP %d",e.status)}
// Fixed stage names only: never include response bodies, URLs or credentials.
type uploadStepError struct{step string; err error}
func(e uploadStepError) Error()string{return e.step+": "+e.err.Error()}
func(e uploadStepError) Unwrap()error{return e.err}
func uploadHTTPStage(err error)(string,int){var h requestFailure;var step uploadStepError;if !errors.As(err,&h){return "",0};if errors.As(err,&step){return step.step,h.status};return "upload",h.status}
func (c *uploadClient) call(ctx context.Context, action string, id uploadIdentity, input any, originalName ...string)(uploadReply,error){
 var reply uploadReply
 var payload []byte
 var e error
 chunk,isChunk:=input.(uploadChunk)
 if isChunk{payload=chunk.Data}else{payload,e=json.Marshal(input);if e!=nil{return reply,e}}
 req,e:=http.NewRequestWithContext(ctx,http.MethodPost,c.base+"/v1/uploads/"+action,bytes.NewReader(payload));if e!=nil{return reply,errors.New("request construction failed")}
 if isChunk{
  req.Header.Set("Content-Type","application/octet-stream")
  req.Header.Set("X-E1-Protocol",strconv.Itoa(id.Protocol))
  req.Header.Set("X-E1-Device",id.Device)
  req.Header.Set("X-E1-Record",id.Record)
  req.Header.Set("X-E1-Format",id.Format)
  req.Header.Set("X-E1-Size",strconv.FormatInt(id.Bytes,10))
  req.Header.Set("X-E1-SHA256",id.SHA)
  req.Header.Set("X-E1-Offset",strconv.FormatInt(chunk.Offset,10))
  req.Header.Set("X-E1-Chunk-SHA256",chunk.ChunkSHA)
 }else{req.Header.Set("Content-Type","application/json")}
 req.Header.Set("Authorization","Bearer "+c.token)
 req.Header.Set("Accept","application/json")
 if action=="status"&&len(originalName)>0&&originalName[0]!=""{req.Header.Set("X-Sogou-Original-Filename",url.QueryEscape(originalName[0]))}
 resp,e:=c.client.Do(req)
 if e!=nil{if ctx.Err()!=nil{return reply,ctx.Err()};return reply,errors.New("HTTPS request failed")}
 defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK{
  code:=resp.StatusCode;return reply,uploadStepError{action,requestFailure{code,code==408||code==409||code==429||code>=500}}
 }
 raw,e:=io.ReadAll(io.LimitReader(resp.Body,16385));if e!=nil{return reply,errors.New("incomplete server response")};if len(raw)>16384{return reply,errors.New("oversize server response")}
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.DisallowUnknownFields()
 if e=dec.Decode(&reply);e!=nil{return reply,errors.New("invalid server response")}
 var trailing any;if dec.Decode(&trailing)!=io.EOF{return reply,errors.New("trailing server response")}
 if reply.uploadIdentity!=id||reply.Offset<0||reply.Offset>id.Bytes{return reply,errors.New("server response identity or offset mismatch")}
 if reply.Verified&&(reply.Offset!=id.Bytes||len(reply.Receipt)<16||len(reply.Receipt)>1024){return reply,errors.New("invalid verified receipt")}
 if !reply.Verified&&reply.Receipt!=""{return reply,errors.New("unverified receipt")}
 return reply,nil
}
func digest(b []byte)string{v:=sha256.Sum256(b);return hex.EncodeToString(v[:])}
func validDigest(s string)bool{if len(s)!=64{return false};_,e:=hex.DecodeString(s);return e==nil}
func matchingInfo(a *asset, fi os.FileInfo)bool{return fi.Mode().IsRegular()&&fi.Size()==a.Size&&fi.ModTime().UnixNano()==a.Modified}
func openSource(root string,a *asset)(*os.File,error){
 if !stable(a)||a.Size<=0{return nil,errSourceChanged}
 p,e:=canonical(root,a.Path);if e!=nil||p!=a.Path{return nil,errSourceChanged}
 fi,e:=os.Stat(p);if e!=nil||!matchingInfo(a,fi){return nil,errSourceChanged}
 f,e:=os.Open(p);if e!=nil{return nil,errSourceChanged}
 got,e:=f.Stat();if e!=nil||!matchingInfo(a,got)||!os.SameFile(fi,got){f.Close();return nil,errSourceChanged}
 return f,nil
}
func sourceStillMatches(root string,a *asset,f *os.File)bool{
 p,e:=canonical(root,a.Path);if e!=nil||p!=a.Path{return false}
 fi,e:=os.Stat(p);if e!=nil{return false}
 got,e:=f.Stat();return e==nil&&matchingInfo(a,fi)&&matchingInfo(a,got)&&os.SameFile(fi,got)
}
func hashSource(ctx context.Context,f *os.File,a *asset)(string,error){
 h:=sha256.New();buf:=make([]byte,64*1024);var off int64
 for off<a.Size {
  if e:=ctx.Err();e!=nil{return "",e}
  n:=int64(len(buf));if n>a.Size-off{n=a.Size-off}
  got,e:=f.ReadAt(buf[:int(n)],off);if e!=nil||int64(got)!=n{return "",errSourceChanged}
  h.Write(buf[:got]);off+=int64(got)
 }
 return hex.EncodeToString(h.Sum(nil)),nil
}
// The active upload guard is checked synchronously and during network I/O.
// A guard must fail closed on recording, pause, inaccessible procfs, or
// unavailable recording volume. Canceling a request may lose its response;
// status reconciliation on the next attempt resolves that ambiguity.
func guarded(ctx context.Context,guard func()bool, step func(context.Context)error)error{
 if guard==nil||!guard(){return errRecordingBusy}
 c,cancel:=context.WithCancel(ctx);done:=make(chan struct{})
 go func(){defer close(done);t:=time.NewTicker(500*time.Millisecond);defer t.Stop()
  for{select{case <-c.Done():return;case <-t.C:if !guard(){cancel();return}}}
 }()
 e:=step(c);cancel();<-done
 if !guard(){return errRecordingBusy}
 return e
}
func recordingGuard(proc,root string,rootIdentity os.FileInfo)func()bool{
 return func()bool{
  now,e:=os.Stat(root)
  if e!=nil||rootIdentity==nil||!os.SameFile(rootIdentity,now){return false}
  w,ok:=writerHints(proc,root);return ok&&len(w)==0
 }
}
// One transfer tick = one bounded chunk or final commit; caller re-scans and
// re-runs the MP3-first planner between ticks. Queue updates are serialized
// by the caller; state must not be reconciled concurrently with this call.
func transferOne(ctx context.Context,c *uploadClient,s *state,root string,guard func()bool,persist func(*state)error)error{
 if c==nil||persist==nil{return errors.New("upload configuration missing")}
 candidates:=plan(s);if len(candidates)==0{return nil}
 item:=candidates[0]
 a:=item.Asset
 if format(a.Path)!=item.Format{return errSourceChanged}
 if !validDigest(a.SHA256){
  var h string
  e:=guarded(ctx,guard,func(ctx context.Context)error{
   f,e:=openSource(root,a);if e!=nil{return e};defer f.Close()
   h,e=hashSource(ctx,f,a);if e!=nil{return e}
   if !sourceStillMatches(root,a,f){return errSourceChanged};return nil
  })
  if e!=nil{
   if errors.Is(e,errSourceChanged){return invalidateSource(s,a,persist)}
   return e
  }
  prior:=*a;a.SHA256=h;a.ConfirmedOffset=0;a.Receipt=""
  if e=persist(s);e!=nil{*a=prior;return e}
 }
 old:=*a
 e:=guarded(ctx,guard,func(ctx context.Context)error{
  f,e:=openSource(root,a);if e!=nil{return e};defer f.Close()
  h:=a.SHA256
  id:=uploadIdentity{protocolVersion,s.DeviceID,item.RecordID,item.Format,a.Size,h}
  if !guard(){return errRecordingBusy}
  r,e:=c.call(ctx,"status",id,id,filepath.Base(a.Path));if e!=nil{return e}
  if !r.Verified {
   if !guard(){return errRecordingBusy}
   if !sourceStillMatches(root,a,f){return errSourceChanged}
   if r.Offset<a.Size{
    n:=a.Size-r.Offset;if n>chunkSize{n=chunkSize}
    data:=make([]byte,int(n));got,er:=f.ReadAt(data,r.Offset)
    if er!=nil||int64(got)!=n{return errSourceChanged}
    want:=r.Offset+n
    if !sourceStillMatches(root,a,f){return errSourceChanged}
    if !guard(){return errRecordingBusy}
    r,e=c.call(ctx,"chunk",id,uploadChunk{id,r.Offset,digest(data),data})
    if e!=nil{return e};if r.Offset!=want{return errors.New("chunk acknowledgement offset mismatch")}
    if r.Verified{return errors.New("unexpected receipt before commit")}
   }else{
    // Rehash at commit to reject a file changed without metadata change.
    actual,er:=hashSource(ctx,f,a);if er!=nil{return er};if actual!=id.SHA{return errSourceChanged}
    if !guard(){return errRecordingBusy}
    r,e=c.call(ctx,"commit",id,id);if e!=nil{return e}
    if !r.Verified{return errors.New("commit did not verify full content")}
   }
  }else{
   // A previously committed version is safe only if local bytes still match.
   actual,er:=hashSource(ctx,f,a);if er!=nil{return er};if actual!=id.SHA{return errSourceChanged}
  }
  if !sourceStillMatches(root,a,f){return errSourceChanged}
  a.SHA256=h;a.ConfirmedOffset=r.Offset
  if r.Verified{a.Receipt=r.Receipt}else{a.Receipt=""}
  return nil
 })
 if e!=nil{*a=old;if errors.Is(e,errSourceChanged){return invalidateSource(s,a,persist)};return e}
 if *a!=old{if e=persist(s);e!=nil{*a=old;return e}}
 return nil
}
func invalidateSource(s *state,a *asset,persist func(*state)error)error{
 prior:=*a;a.SHA256="";a.ConfirmedOffset=0;a.Receipt="";a.Status="needs_recheck"
 if e:=persist(s);e!=nil{*a=prior;return e}
 return errSourceChanged
}
// Backoff for transport/network failures, never spin or occupy recorder threads.
// Retain immutable queue identity on every error. Non-retryable HTTP
// responses are probed at a slower rate rather than latching forever.
func retryDelay(attempt int, e error)(time.Duration,bool){
 if errors.Is(e,errRecordingBusy)||errors.Is(e,errSourceChanged){return 3*time.Second,true}
 var h requestFailure
 if errors.As(e,&h){
  if h.status==507{return 30*time.Second,true}
  if !h.retry{if attempt<0{attempt=0};if attempt>4{attempt=4};wait:=30*time.Second*time.Duration(1<<uint(attempt));if wait>5*time.Minute{wait=5*time.Minute};return wait,true}
 }
 if attempt<0{attempt=0};if attempt>6{attempt=6}
 return time.Second*time.Duration(1<<uint(attempt))*2,true
}

// Scheduler is invoked by a future authorized upload worker after each fresh scan.
// It has no independent goroutine, so every tick can re-check global priority.
// Restart reconciles offsets with the server, and re-pairing creates a new scheduler.
type transferSchedule struct {
 failures int
 next time.Time
 blocked bool // reserved for explicit non-HTTP fatal conditions
 lastError error
}
func (s *transferSchedule) tick(now time.Time,fn func()error)(bool,error){
 if s.blocked||now.Before(s.next){return false,nil}
 e:=fn()
 if e==nil{s.failures=0;s.next=time.Time{};s.lastError=nil;return true,nil}
 s.lastError=e
 wait,retry:=retryDelay(s.failures,e)
 if !retry{s.blocked=true;return true,e}
 s.next=now.Add(wait)
 if !errors.Is(e,errRecordingBusy)&&!errors.Is(e,errSourceChanged)&&s.failures<6{s.failures++}
 return true,e
}
