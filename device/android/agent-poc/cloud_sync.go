package main

// Transport for a future durable, private Android spool. This file does not
// start a worker, scan recordings, or send audio from the running agent.
import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "strconv"
 "strings"
)

const syncChunkSize = 1<<20
type syncAudio struct {
 Protocol int `json:"protocol"`
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Format string `json:"format"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
}
type syncReply struct {
 syncAudio
 Offset int64 `json:"offset"`
 Verified bool `json:"verified"`
 Receipt string `json:"receipt,omitempty"`
}
type syncRegistration struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Type int `json:"record_type"`
 Created string `json:"created"`
 Name string `json:"name"`
 Engine string `json:"engine"`
 Format string `json:"format"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
}
type syncSegment struct {
 Start *float64 `json:"start"`
 Speaker string `json:"speaker"`
 Text string `json:"text"`
}
type syncTranscript struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 AudioSHA string `json:"audio_sha256"`
 Text string `json:"text"`
 Segments []syncSegment `json:"segments,omitempty"`
}
type syncTransport struct{ client *http.Client; binding cloudDisk }
func newSyncTransport(client *http.Client,binding cloudDisk)(*syncTransport,error){
 if client==nil||!cloudValid(binding)||binding.Token==""||binding.Pending!=nil{return nil,errors.New("confirmed binding required")}
 c:=*client
 c.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 return &syncTransport{&c,binding},nil
}
func(t *syncTransport) call(ctx context.Context,path string,data []byte,headers map[string]string,out any)error{
 req,e:=http.NewRequestWithContext(ctx,"POST",t.binding.Origin+path,bytes.NewReader(data));if e!=nil{return e}
 req.Header.Set("Authorization","Bearer "+t.binding.Token)
 req.Header.Set("Content-Type","application/json")
 for k,v:=range headers{req.Header.Set(k,v)}
 r,e:=t.client.Do(req);if e!=nil{return errors.New("sync network unavailable")}
 defer r.Body.Close()
 if r.StatusCode!=200{
  // Fixed endpoint path, no URL query, credentials, or response content.
  return fmt.Errorf("sync %s HTTP %d",path,r.StatusCode)
 }
 b,e:=io.ReadAll(io.LimitReader(r.Body,16385));if e!=nil||len(b)>16384{return errors.New("invalid sync reply")}
 if e=json.Unmarshal(b,out);e!=nil{return errors.New("invalid sync response JSON")};return nil
}
func(t *syncTransport) json(ctx context.Context,path string,in,out any,headers map[string]string)error{
 b,e:=json.Marshal(in);if e!=nil{return e};return t.call(ctx,path,b,headers,out)
}
func(t *syncTransport) register(ctx context.Context,m syncRegistration)error{
 if m.Device!=t.binding.Device||!validHex(m.Record,32)||!validHex(m.SHA,32)||m.Size<=0||m.Size>8<<30||(m.Format!="wav"&&m.Format!="mp3")||(m.Engine!="local"&&m.Engine!="cloud"){return errors.New("invalid registration")}
 var reply map[string]string
 if e:=t.json(ctx,"/v3/android/record",m,&reply,nil);e!=nil{return e}
 if reply["record_id"]!=m.Record||reply["engine"]!=m.Engine{return errors.New("record admission identity mismatch")}
 return nil
}
func checkSyncReply(reply syncReply,id syncAudio)error{
 if reply.syncAudio!=id||reply.Offset<0||reply.Offset>id.Size{return errors.New("invalid committed offset or asset identity")}
 if reply.Verified{
  if reply.Offset!=id.Size||!validHex(reply.Receipt,32){return errors.New("invalid receipt")}
 }else if reply.Receipt!=""{return errors.New("unverified receipt")}
 return nil
}
func(t *syncTransport) upload(ctx context.Context,m syncRegistration,f *os.File,guard func()error,originalName ...string)(syncReply,error){
 return t.uploadMode(ctx,m,f,guard,false,originalName...)
}
func(t *syncTransport) uploadMode(ctx context.Context,m syncRegistration,f *os.File,guard func()error,companion bool,originalName ...string)(syncReply,error){
 var reply syncReply
 // The caller must provide a private, immutable spooled file and a guard
 // which can cancel when recording/power/binding state changes.
 if guard==nil||f==nil{return reply,errors.New("private spool and recording guard required")}
 if e:=guard();e!=nil{return reply,e}
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()!=m.Size{return reply,errors.New("spool size mismatch")}
 h:=sha256.New();reader:=io.NewSectionReader(f,0,m.Size);buf:=make([]byte,syncChunkSize)
 for {
  if e=ctx.Err();e!=nil{return reply,e};if e=guard();e!=nil{return reply,e}
  n,er:=reader.Read(buf);if n>0{_,_=h.Write(buf[:n])}
  if er==io.EOF{break};if er!=nil{return reply,er}
 }
 if hex.EncodeToString(h.Sum(nil))!=m.SHA{return reply,errors.New("spool digest mismatch")}
 if e=guard();e!=nil{return reply,e}
 // No legacy registration fallback. A 404 or conflict stops this attempt.
 id:=syncAudio{1,m.Device,m.Record,m.Format,m.Size,m.SHA}
 if companion{
  var plan companionPlan
  if e=t.json(ctx,"/v3/android/companion",id,&plan,nil);e!=nil{return reply,e}
  if plan.Record!=m.Record||plan.Wanted!=m.Format||plan.Primary==m.Format{return reply,errors.New("companion admission mismatch")}
 }else if e=t.register(ctx,m);e!=nil{return reply,e}
 if e=guard();e!=nil{return reply,e}
 headers:=map[string]string{};if len(originalName)>0&&originalName[0]!=""{headers["X-Sogou-Original-Filename"]=url.QueryEscape(originalName[0])}
 if e=t.json(ctx,"/v1/uploads/status",id,&reply,headers);e!=nil{return reply,e}
 if e=checkSyncReply(reply,id);e!=nil{return reply,e}
 if reply.Verified{return reply,nil}
 for reply.Offset<id.Size{
  if e=ctx.Err();e!=nil{return reply,e};if e=guard();e!=nil{return reply,e}
  offset:=reply.Offset;n:=int64(len(buf));if left:=id.Size-offset;left<n{n=left}
  if _,e=f.ReadAt(buf[:n],offset);e!=nil{return reply,e}
  data:=buf[:n]
  headers:=map[string]string{"Content-Type":"application/octet-stream","X-E1-Protocol":"1","X-E1-Device":id.Device,"X-E1-Record":id.Record,"X-E1-Format":id.Format,"X-E1-SHA256":id.SHA,"X-E1-Size":strconv.FormatInt(id.Size,10),"X-E1-Offset":strconv.FormatInt(offset,10),"X-E1-Chunk-SHA256":digest(data)}
  var next syncReply
  if e=t.call(ctx,"/v1/uploads/chunk",data,headers,&next);e!=nil{return reply,e}
  if e=checkSyncReply(next,id);e!=nil{return reply,e}
  if next.Verified||next.Offset!=offset+n{return reply,errors.New("unexpected chunk receipt")}
  reply=next
 }
 if e=guard();e!=nil{return reply,e}
 var committed syncReply
 if e=t.json(ctx,"/v1/uploads/commit",id,&committed,nil);e!=nil{return reply,e}
 if e=checkSyncReply(committed,id);e!=nil{return reply,e}
 if !committed.Verified{return reply,errors.New("audio commit not verified")}
 return committed,nil
}
func(t *syncTransport) submitLocal(ctx context.Context,m syncRegistration,receipt syncReply,text string,parts []syncSegment,guard func()error)error{
 if guard==nil||m.Engine!="local"||m.Device!=t.binding.Device||len(text)>4<<20||strings.ContainsRune(text,0){return errors.New("invalid local result")}
 if e:=guard();e!=nil{return e}
 id:=syncAudio{1,m.Device,m.Record,m.Format,m.Size,m.SHA}
 if e:=checkSyncReply(receipt,id);e!=nil||!receipt.Verified{return errors.New("verified audio receipt required")}
 for _,p:=range parts{if p.Speaker!=""{return errors.New("speaker data unavailable from local ASR")}}
 v:=syncTranscript{m.Device,m.Record,m.SHA,text,parts}
 var ack map[string]string
 if e:=t.json(ctx,"/v3/android/transcript",v,&ack,map[string]string{"X-E1-Device":m.Device});e!=nil{return e}
 raw,e:=json.Marshal(v);if e!=nil{return e}
 if ack["record_id"]!=m.Record||ack["transcript_sha256"]!=digest(raw){return errors.New("transcript receipt mismatch")}
 return nil
}

 // Backfill metadata for a completed receipt only. The server validates
 // the immutable digest and the existing upload; never sends audio again.
 func(t *syncTransport) reportOriginalName(ctx context.Context,id syncAudio,name string)error{
  if !validAndroidOriginalName(name){return errors.New("invalid original filename")}
  var reply struct{Saved bool `json:"saved"`}
  if e:=t.json(ctx,"/v3/device/library/original-name",id,&reply,map[string]string{"X-Sogou-Original-Filename":url.QueryEscape(name)});e!=nil{return e}
  if !reply.Saved{return errors.New("original filename not confirmed")};return nil
 }
