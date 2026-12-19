package main

import (
 "bufio"
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/url"
 "os"
 "regexp"
 "strconv"
 "strings"
 "syscall"
 "time"
 "unicode"
 "unicode/utf8"
)

const imageSocket="@org.sogoupromise.agent.images.v1"
const imageHeaderLimit=128<<10
const imageSizeLimit int64=32<<20
const imageReplyLimit=8<<20

type documentPage struct {
 ID string `json:"page_id"`
 Ordinal int `json:"ordinal"`
 Relative string `json:"relative_path"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
}
type imageRequest struct {
 Op string `json:"op"`
 Document string `json:"document_id"`
 Binding string `json:"binding,omitempty"`
 Title string `json:"title,omitempty"`
 Pages []documentPage `json:"pages,omitempty"`
 Page *documentPage `json:"page,omitempty"`
 Record string `json:"record_id,omitempty"`
 NativeMarks []int64 `json:"native_marks,omitempty"`
}
type imageResult struct {
 Document string `json:"document_id"`
 State string `json:"state"`
 Stored []int `json:"stored_pages"`
 Processing string `json:"processing"`
 Error string `json:"processing_error,omitempty"`
 Title string `json:"smart_title,omitempty"`
 Summary string `json:"summary,omitempty"`
 Raw []string `json:"raw_pages,omitempty"`
}
type imageReply struct {
 OK bool `json:"ok"`
 Binding string `json:"binding,omitempty"`
 Error string `json:"error,omitempty"`
 Result *imageResult `json:"result,omitempty"`
}
var documentPathPattern=regexp.MustCompile(`^([0-9]{4})\.([0-9]{2})/([0-9]{2})\.([0-9]{2})/([0-9]{8})_([0-9]{6})_[0-9]{3}_doc\.jpg$`)
func(p documentPage)valid()bool{return p.validFor(false)}
func(p documentPage)validFor(recording bool)bool{
 if !validHex(p.ID,32)||!validHex(p.SHA,32)||p.Ordinal<0||p.Ordinal>=100||p.Size<4||p.Size>imageSizeLimit{return false}
 rel:=p.Relative
 if recording{if !strings.HasSuffix(rel,"_rec.jpg"){return false};rel=strings.TrimSuffix(rel,"_rec.jpg")+"_doc.jpg"}
 m:=documentPathPattern.FindStringSubmatch(rel)
 if m==nil||m[2]!=m[3]||m[5]!=m[1]+m[2]+m[4]{return false}
 t,e:=time.Parse("20060102150405",m[5]+m[6])
 return e==nil&&t.Year()>=2000&&t.Year()<=2099
}
func(r imageRequest)valid()bool{
 if !validHex(r.Document,32)||(r.Binding!=""&&!validHex(r.Binding,32)){return false}
 if r.Record!=""&&!validHex(r.Record,32){return false}
 if r.Record==""&&len(r.NativeMarks)!=0{return false}
 switch r.Op{
 case "register":
  if r.Page!=nil||len(r.Pages)<1||len(r.Pages)>100||len(r.Title)>512||strings.TrimSpace(r.Title)==""||!utf8.ValidString(r.Title)||strings.IndexFunc(r.Title,unicode.IsControl)>=0{return false}
  if r.Record!=""{if len(r.NativeMarks)!=len(r.Pages){return false};for _,mark:=range r.NativeMarks{if mark<0{return false}}}
  ids,paths:=map[string]bool{},map[string]bool{};var total int64
  for i,p:=range r.Pages{
   if !p.validFor(r.Record!="")||p.Ordinal!=i||ids[p.ID]||paths[p.Relative]{return false}
   total+=p.Size;ids[p.ID]=true;paths[p.Relative]=true
  }
  return total<=128<<20
 case "page":return r.Binding!=""&&r.Page!=nil&&r.Page.validFor(r.Record!="")&&r.Title==""&&len(r.Pages)==0&&len(r.NativeMarks)==0
 case "status","detail","retry","delete_cloud":return r.Record==""&&r.Page==nil&&r.Title==""&&len(r.Pages)==0&&len(r.NativeMarks)==0
 }
 return false
}
func(r imageResult)valid(doc string)bool{
 if r.Document!=doc||len(r.Stored)>100||len(r.Raw)>100||len(r.Title)>512||len(r.Summary)>64<<10||len(r.Error)>160{return false}
 switch r.State{case "pending","stored","deleting","deleted":default:return false}
 last:=-1;for _,n:=range r.Stored{if n<=last||n>=100{return false};last=n}
 for _,s:=range r.Raw{if len(s)>64<<10||!utf8.ValidString(s){return false}}
 return true
}
// Only these fixed routes. The OEM process cannot choose URLs, credentials,
// local file paths or a destructive action.
func(t *syncTransport) image(ctx context.Context,in imageRequest,original io.Reader)(imageResult,error){
 var result imageResult
 if !in.valid(){return result,errors.New("invalid image request")}
 q:=url.Values{"device_id":{t.binding.Device},"document_id":{in.Document}}
 method:="GET";var body io.Reader
 var n int64;ctype:="application/json"
 switch in.Op{
 case "register":
  manifest:=map[string]any{"device_id":t.binding.Device,"document_id":in.Document,"title":in.Title,"extract":true,"pages":in.Pages}
  if in.Record!=""{manifest["record_id"]=in.Record;manifest["native_marks"]=in.NativeMarks}
  raw,e:=json.Marshal(manifest)
  if e!=nil{return result,e};body=bytes.NewReader(raw);n=int64(len(raw));method="POST"
 case "page":
  if original==nil{return result,errors.New("missing original image")}
  q.Set("ordinal",strconv.Itoa(in.Page.Ordinal));method="PUT";body=original;n=in.Page.Size;ctype="image/jpeg"
 case "retry":method="POST"
 case "delete_cloud":method="POST";q.Set("confirm","cloud")
 }
 route:=in.Op;if route=="delete_cloud"{route="delete"}
 req,e:=http.NewRequestWithContext(ctx,method,t.binding.Origin+"/v3/device/images/"+route+"?"+q.Encode(),body)
 if e!=nil{return result,e}
 req.Header.Set("Authorization","Bearer "+t.binding.Token)
 req.Header.Set("Content-Type",ctype);req.ContentLength=n
 res,e:=t.client.Do(req);if e!=nil{return result,errors.New("image network unavailable")}
 defer res.Body.Close()
 if res.StatusCode!=200{return result,fmt.Errorf("image HTTP %d",res.StatusCode)}
 limit:=int64(64<<10);if in.Op=="detail"{limit=imageReplyLimit}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,limit+1))
 if e!=nil||int64(len(raw))>limit||json.Unmarshal(raw,&result)!=nil||!result.valid(in.Document){return imageResult{},errors.New("invalid image response")}
 return result,nil
}
func readImageHeader(r *bufio.Reader)(imageRequest,error){
 var in imageRequest
 b,e:=r.ReadSlice('\n');if e!=nil{return in,e}
 d:=json.NewDecoder(bytes.NewReader(b));d.DisallowUnknownFields()
 if e=d.Decode(&in);e!=nil{return in,e}
 if d.Decode(new(any))!=io.EOF||!in.valid(){return in,errors.New("invalid image request")}
 return in,nil
}
// This staging file is deliberately transient. It is never a source of new
// background uploads. The next explicit extraction resumes server receipts.
func stageImage(c *net.UnixConn,r io.Reader,dir string,p documentPage)(*os.File,error){
 var fs syscall.Statfs_t
 if e:=syscall.Statfs(dir,&fs);e!=nil||fs.Bsize<=0||uint64(fs.Bavail)<uint64((p.Size+(64<<20)+int64(fs.Bsize)-1)/int64(fs.Bsize)){
  return nil,errors.New("insufficient image staging space")
 }
 f,e:=os.CreateTemp(dir,".image-page-");if e!=nil{return nil,e}
 // Unlink immediately: even a process crash cannot retain user media.
 if e=os.Remove(f.Name());e!=nil{f.Close();return nil,e}
 h:=sha256.New();left:=p.Size;buf:=make([]byte,32768)
 for left>0{
  _=c.SetReadDeadline(time.Now().Add(3*time.Second))
  want:=int64(len(buf));if left<want{want=left}
  got,e:=io.ReadFull(r,buf[:int(want)])
  if e!=nil{f.Close();return nil,e}
  if _,e=io.MultiWriter(f,h).Write(buf[:got]);e!=nil{f.Close();return nil,e};left-=int64(got)
 }
 if hex.EncodeToString(h.Sum(nil))!=p.SHA{f.Close();return nil,errors.New("image checksum mismatch")}
 if _,e=f.Seek(0,io.SeekStart);e!=nil{f.Close();return nil,e}
 return f,nil
}
func sendImageReply(c *net.UnixConn,reply imageReply){
 _=c.SetWriteDeadline(time.Now().Add(3*time.Second))
 if _,e:=c.Write([]byte{1});e==nil{_ =json.NewEncoder(c).Encode(reply)}
}
func(m *cloudManager) imageConnection(c *net.UnixConn){
 defer c.Close()
 uid,e:=peer(c);if e!=nil||uid!=1000{return}
 _=c.SetReadDeadline(time.Now().Add(3*time.Second))
 r:=bufio.NewReaderSize(c,imageHeaderLimit)
 in,e:=readImageHeader(r);if e!=nil{return}
 if !androidMigrationRead(){sendImageReply(c,imageReply{Error:"server migration busy"});return}
 defer androidMigrationGate.RUnlock()
 m.mu.Lock();binding:=m.disk
 if m.active||m.storageFailed||m.syncCancel!=nil||binding.Token==""||binding.Pending!=nil||
  (in.Binding!=""&&in.Binding!=migrationFingerprint(binding)){
  m.mu.Unlock();sendImageReply(c,imageReply{Error:"binding or sync busy"});return
 }
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute)
 m.syncCancel=cancel;m.mu.Unlock()
 defer func(){cancel();m.mu.Lock();m.syncCancel=nil;m.mu.Unlock()}()
 if in.Record!=""{
  q:=autoQueue{dir:m.dir,root:m.dir+"/sync-spool-v193"};manifest,err:=q.manifest(in.Record)
  if err!=nil||manifest.Device!=binding.Device||manifest.Binding!=migrationFingerprint(binding)||!q.completed(in.Record){sendImageReply(c,imageReply{Error:"no verified parent recording receipt"});return}
 }
 // Tell the caller that the private session is ready before any media bytes.
 _=c.SetWriteDeadline(time.Now().Add(2*time.Second));if _,e=c.Write([]byte{2});e!=nil{return}
 var file *os.File
 if in.Op=="page"{
  file,e=stageImage(c,r,m.dir,*in.Page);if e!=nil{sendImageReply(c,imageReply{Error:"image staging failed"});return};defer file.Close()
 }
 _=c.SetReadDeadline(time.Now().Add(2*time.Second))
 if b,e:=r.ReadByte();e!=nil||b!=1{return}
 t,e:=newSyncTransport(m.client,binding);if e!=nil{return}
 done:=make(chan imageReply,1)
 go func(){
  var body io.Reader;if file!=nil{body=file}
  result,e:=t.image(ctx,in,body)
  if e!=nil{done<-imageReply{Error:e.Error()};return}
  done<-imageReply{OK:true,Binding:migrationFingerprint(binding),Result:&result}
 }()
 finished:=false
 defer func(){cancel();if !finished{<-done}}()
 for{
  select{case reply:=<-done:
   finished=true
   m.mu.Lock();unchanged:=!m.active&&!m.storageFailed&&m.disk==binding;m.mu.Unlock()
   if !unchanged||ctx.Err()!=nil{reply=imageReply{Error:"binding changed"}}
   sendImageReply(c,reply);return
  default:}
  _=c.SetWriteDeadline(time.Now().Add(2*time.Second))
  if _,e=c.Write([]byte{0});e!=nil{return}
  _=c.SetReadDeadline(time.Now().Add(2*time.Second))
  if b,e:=r.ReadByte();e!=nil||b!=1{return}
  select{case <-ctx.Done():return;case <-time.After(300*time.Millisecond):}
 }
}
func startImages(m *cloudManager)(*net.UnixListener,error){
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:imageSocket,Net:"unix"});if e!=nil{return nil,e}
 go func(){for{c,e:=l.AcceptUnix();if e!=nil{return};m.imageConnection(c)}}()
 return l,nil
}
