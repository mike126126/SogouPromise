package main

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/url"
 "time"
)

const contentSocket="@org.sogoupromise.agent.content.v1"
const contentMax=8<<20

type contentRequest struct{
 Op string `json:"op"`
 Record string `json:"record_id,omitempty"`
 Template string `json:"template,omitempty"`
 Expected int64 `json:"expected_generation,omitempty"`
}
type contentReply struct{
 OK bool `json:"ok"`
 Error string `json:"error,omitempty"`
 Content json.RawMessage `json:"content,omitempty"`
}
func contentTemplateValid(s string)bool{
 switch s{
 case "general","visual","interview","client","mentor","training","class","child","elder","medical","meeting","study":return true
 }
 return len(s)==39&&s[:7]=="custom-"&&validHex(s[7:],16)
}
func(r contentRequest)valid()bool{
 if r.Op=="templates"{return r.Record==""&&r.Template==""&&r.Expected==0}
 if !validHex(r.Record,32)||r.Expected<0{return false}
 switch r.Op{
 case "list","detail":return r.Expected==0&&(r.Template==""||contentTemplateValid(r.Template))
 case "library_status","delete_cloud","report_absent":return r.Expected==0&&r.Template==""
 case "select":return r.Expected==0&&contentTemplateValid(r.Template)
 case "regenerate":return contentTemplateValid(r.Template)
 }
 return false
}

// Only fixed, authenticated content endpoints. No credential or URL
// is supplied by the OEM process, and redirects are refused.
func(t *syncTransport)content(ctx context.Context,in contentRequest)(json.RawMessage,error){
 if !in.valid(){return nil,errors.New("invalid content request")}
 if in.Op=="library_status"||in.Op=="delete_cloud"||in.Op=="report_absent"{return t.recordLibrary(ctx,in)}
 q:=url.Values{"device_id":{t.binding.Device}}
 if in.Record!=""{q.Set("record_id",in.Record)}
 if in.Template!=""{q.Set("template",in.Template)}
 path:="/v3/device/content/record";method:="GET"
 var body io.Reader
 limit:=int64(contentMax)
 switch in.Op{
 case "templates":path="/v3/device/content/templates";limit=64<<10
 case "list":q.Set("view","list");limit=64<<10
 case "select","regenerate":
  path="/v3/device/content/summary";method="POST"
  raw,e:=json.Marshal(map[string]any{"device_id":t.binding.Device,"record_id":in.Record,"template":in.Template,"action":in.Op,"expected_generation":in.Expected})
  if e!=nil{return nil,e}
  body=bytes.NewReader(raw)
 }
 address:=t.binding.Origin+path
 if method=="GET"{address+="?"+q.Encode()}
 req,e:=http.NewRequestWithContext(ctx,method,address,body);if e!=nil{return nil,e}
 req.Header.Set("Authorization","Bearer "+t.binding.Token)
 if method=="POST"{req.Header.Set("Content-Type","application/json")}
 res,e:=t.client.Do(req);if e!=nil{return nil,errors.New("content network unavailable")}
 defer res.Body.Close()
 if res.StatusCode!=200{return nil,fmt.Errorf("content HTTP %d",res.StatusCode)}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,limit+1))
 if e!=nil||int64(len(raw))>limit{return nil,errors.New("content response exceeds limit")}
 if in.Op=="templates"{
  var v struct{Items []struct{ID string `json:"id"`;Name string `json:"name"`;Revision int64 `json:"revision"`;Builtin bool `json:"builtin"`} `json:"items"`}
  if json.Unmarshal(raw,&v)!=nil||v.Items==nil||len(v.Items)>128{return nil,errors.New("invalid template list")}
  for _,x:=range v.Items{if !contentTemplateValid(x.ID)||x.Name==""||len(x.Name)>120||x.Revision<1{return nil,errors.New("invalid template identity")}}
  return json.Marshal(v)
 }
 // Keep only known fields. A compromised/misconfigured endpoint must
 // not return arbitrary credentials or unrelated device data.
 var v struct{
  Record string `json:"record_id"`
  Title string `json:"title"`
  Template string `json:"template"`
  Generation int64 `json:"generation"`
  State string `json:"summary_state"`
  Summary string `json:"summary"`
  Overview string `json:"overview"`
  Raw *struct{Revision int64 `json:"revision"`;Source string `json:"source"`;Text string `json:"text"`;Updated int64 `json:"updated_at"`} `json:"raw,omitempty"`
  Segments []syncSegment `json:"segments,omitempty"`
  Fusion *struct{Summary string `json:"summary"`;Revision int64 `json:"transcript_revision"`;Mode string `json:"source_mode"`;Stale bool `json:"stale"`} `json:"recording_fusion,omitempty"`
  Pages []documentPage `json:"recording_image_pages,omitempty"`
  Offsets []*int64 `json:"recording_image_offsets_ms,omitempty"`
  Timing string `json:"recording_image_timing,omitempty"`
 }
 if json.Unmarshal(raw,&v)!=nil||v.Record!=in.Record||!contentTemplateValid(v.Template)||
  (in.Template!=""&&v.Template!=in.Template)||v.Generation<0{return nil,errors.New("content identity mismatch")}
 if v.Fusion!=nil&&(len(v.Fusion.Summary)>64<<10||v.Fusion.Revision<1||(v.Fusion.Mode!="transcript"&&v.Fusion.Mode!="recording_summary"&&v.Fusion.Mode!="no_speech")){v.Fusion=nil}
 if len(v.Pages)>100{v.Pages=nil}
 for i,p:=range v.Pages{if !p.validFor(true)||p.Ordinal!=i{v.Pages=nil;break}}
 if v.Timing!="native_mark_filename_crosscheck"||len(v.Offsets)!=len(v.Pages){v.Offsets=nil;v.Timing=""}
 for _,n:=range v.Offsets{if n==nil||*n<0||*n>31_536_000_000{v.Offsets=nil;v.Timing="";break}}
 if in.Op=="list"{v.Raw=nil;v.Segments=nil;v.Summary="";v.Fusion=nil;v.Pages=nil;v.Offsets=nil;v.Timing=""}
 return json.Marshal(v)
}
func(m *cloudManager) contentRequest(in contentRequest)(json.RawMessage,error){
 if !in.valid(){return nil,errors.New("invalid content request")}
 if !androidMigrationRead(){return nil,errors.New("server migration busy")}
 defer androidMigrationGate.RUnlock()
 m.mu.Lock()
 binding:=m.disk
 if m.active||m.storageFailed||m.syncCancel!=nil||binding.Token==""||binding.Pending!=nil{
  m.mu.Unlock();return nil,errors.New("binding or sync busy")
 }
 // A separate listener avoids blocking the recording-control socket.
 // Share the existing cancellation slot so unbinding cancels this request.
 ctx,cancel:=context.WithTimeout(context.Background(),6*time.Second)
 m.syncCancel=cancel
 m.mu.Unlock()
 defer func(){cancel();m.mu.Lock();m.syncCancel=nil;m.mu.Unlock()}()
 if in.Record!=""{
  q:=autoQueue{dir:m.dir,root:m.dir+"/sync-spool-v193"}
  manifest,e:=q.manifest(in.Record)
  if e!=nil||manifest.Device!=binding.Device||manifest.Binding!=migrationFingerprint(binding)||
    !q.completed(in.Record){return nil,errors.New("no verified local synchronization receipt")}
 }
 t,e:=newSyncTransport(m.client,binding);if e!=nil{return nil,e}
 result,e:=t.content(ctx,in);if e!=nil{return nil,e}
 m.mu.Lock()
 unchanged:=!m.active&&!m.storageFailed&&m.disk==binding
 m.mu.Unlock()
 if !unchanged||ctx.Err()!=nil{return nil,errors.New("binding changed")}
 return result,nil
}
func startContent(m *cloudManager)(*net.UnixListener,error){
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:contentSocket,Net:"unix"});if e!=nil{return nil,e}
 go func(){
  for{
   c,e:=l.AcceptUnix();if e!=nil{return}
   func(){
    defer c.Close()
    uid,e:=peer(c);if e!=nil||uid!=1000{return}
    _=c.SetReadDeadline(time.Now().Add(2*time.Second))
    var in contentRequest
    if readFrame(c,&in)!=nil||!in.valid(){return}
    result,e:=m.contentRequest(in)
    reply:=contentReply{OK:e==nil,Content:result}
    if e!=nil{reply.Error=e.Error()}
    _=c.SetWriteDeadline(time.Now().Add(3*time.Second))
    _=json.NewEncoder(c).Encode(reply)
   }()
  }
 }()
 return l,nil
}
