package main

import (
 "context"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "reflect"
 "strings"
 "unicode"
 "unicode/utf8"
)

type nativeOperation struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Request string `json:"request_id"`
 Action string `json:"action"`
 Name string `json:"name"`
 Category string `json:"category"`
 Revision int64 `json:"expected_revision"`
 Actor string `json:"actor"`
 State string `json:"state"`
 Error string `json:"error"`
}
type nativeAsset struct{
 Format string `json:"format"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
 Offset int64 `json:"offset"`
 Verified bool `json:"verified"`
 RemoteVerified bool `json:"remote_verified"`
}
type nativeRecord struct{
 agentLibraryRecord
 Name string `json:"name"`
 Assets []nativeAsset `json:"assets"`
}
type nativeCommand struct{
 Operation nativeOperation `json:"operation"`
 Record nativeRecord `json:"record"`
}
func nativeLabel(name string)bool{
 if name==""||len(name)>256||!utf8.ValidString(name)||strings.TrimSpace(name)!=name{return false}
 for _,r:=range name{if unicode.IsControl(r){return false}}
 return true
}
func validNativeAsset(a nativeAsset)bool{
 return (a.Format=="mp3"||a.Format=="wav")&&a.Size>0&&a.Size<=liveMaxAudio&&validHex(a.SHA,32)&&a.Offset==a.Size&&a.Verified
}
func(c nativeCommand) validate(b managedDisk,request string)error{
 o,r:=c.Operation,c.Record
 if !validHex(b.Device,16)||!validHex(b.Generation,16)||!validHex(request,16)||o.Device!=b.Device||o.Request!=request||!validHex(o.Record,32)||r.Device!=o.Device||r.Record!=o.Record||o.Actor!="admin"||o.Revision<1||r.Type<0||r.Type>32||r.Created==""||len(r.Created)>128||o.Category!=""{return errors.New("invalid native command identity")}
 if o.State!="pending"&&o.State!="applied"&&o.State!="failed"{return errors.New("invalid native command state")}
 if o.Action=="rename"{
  if !nativeLabel(o.Name){return errors.New("invalid rename title")}
 }else if o.Name!=""||(o.Action!="delete_local"&&o.Action!="delete_both"&&o.Action!="restore_local"){return errors.New("invalid native command action")}
 if o.State!="pending"{return nil}
 if r.Revision!=o.Revision+1{return errors.New("native command revision mismatch")}
 if o.Action=="rename"{
  if r.Name!=o.Name{return errors.New("native command title mismatch")}
  return nil
 }
 if r.CloudDeleted!=0||r.CloudState!="complete"{return errors.New("native command cloud incomplete")}
 expected:=2;if r.Type==7{expected=1}
 if len(r.Assets)!=expected{return errors.New("native command asset set incomplete")}
 seen:=map[string]bool{}
 for _,a:=range r.Assets{
  if !validNativeAsset(a)||seen[a.Format]||o.Action=="delete_local"&&!a.RemoteVerified{return errors.New("native command asset not verified")}
  seen[a.Format]=true
 }
 if !seen["mp3"]||r.Type!=7&&!seen["wav"]{return errors.New("native command asset set invalid")}
 return nil
}

type nativeJournal struct{
 Version int
 Origin,Device,Generation string
 Command nativeCommand
 Phase string
}
func newNativeJournal(b managedDisk,c nativeCommand)nativeJournal{return nativeJournal{1,b.Origin,b.Device,b.Generation,c,"prepared"}}
func(j nativeJournal) validate(b managedDisk,request string)error{
 if j.Version!=1||j.Origin!=b.Origin||j.Device!=b.Device||j.Generation!=b.Generation{return errors.New("native journal binding mismatch")}
 if j.Phase!="prepared"&&j.Phase!="applying"&&j.Phase!="applied"&&j.Phase!="acknowledged"{return errors.New("invalid native journal phase")}
 if j.Command.Operation.State!="pending"{return errors.New("native journal must contain pending snapshot")}
 return j.Command.validate(b,request)
}
func journalPath(dir,request string)(string,error){
 if !validHex(request,16){return "",errors.New("invalid command request")}
 if e:=privateDir(dir);e!=nil{return "",e}
 return filepath.Join(dir,"command-"+request+".json"),nil
}
func readNativeJournal(path string,b managedDisk,request string)(nativeJournal,error){
 var j nativeJournal
 fi,e:=os.Lstat(path);if e!=nil{return j,e}
 if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>65536{return j,errors.New("unsafe native journal")}
 raw,e:=os.ReadFile(path);if e!=nil{return j,e}
 if e=json.Unmarshal(raw,&j);e!=nil{return j,e}
 return j,j.validate(b,request)
}
type nativeAck struct{
 Device string `json:"device_id"`
 Request string `json:"request_id"`
 State string `json:"state"`
}
type nativeCommandTransport interface{
 preflight(context.Context,string,string)(nativeCommand,error)
 acknowledgeNative(context.Context,nativeAck)(nativeOperation,error)
}
func(c *uploadClient) preflight(ctx context.Context,device,request string)(nativeCommand,error){
 var v nativeCommand
 e:=c.libraryCall(ctx,"GET","/v3/device/library/command?device_id="+device+"&request_id="+request,nil,&v)
 return v,e
}
func(c *uploadClient) acknowledgeNative(ctx context.Context,a nativeAck)(nativeOperation,error){
 var v nativeOperation
 e:=c.libraryCall(ctx,"POST","/v3/device/library/ack",a,&v)
 return v,e
}
type nativeProbe string
const nativeBefore nativeProbe="before"
const nativeAfter nativeProbe="after"
const nativeUncertain nativeProbe="uncertain"
// There is intentionally no production implementation yet. A native adapter
// must independently prove the exact OEM identity and pre/postconditions,
// and acquire an OEM-exclusive operation guard before every mutation.
// "before" means NO side effects (not merely "target missing"); "after"
// means the complete native index and audio invariant is verified.
// It must not implement rename/delete/restore by guessed SQL or raw unlink.
type nativeAdapter interface{
 probe(context.Context,nativeCommand)(nativeProbe,error)
 apply(context.Context,nativeCommand,func()bool)error
}
var errNativeUncertain=errors.New("native operation unresolved; no acknowledgement")
var errNativeDisabled=errors.New("native OEM adapter not verified")
func sameNativeOperation(a,b nativeOperation)bool{
 a.State="";a.Error="";b.State="";b.Error=""
 return a==b
}
// Intended for the serial device worker after a verified adapter exists.
// No live runtime calls this function in this revision. The directory belongs
// to the current binding generation; never accept paths from the server.
func executeNativeCommand(ctx context.Context,dir string,b managedDisk,request string,transport nativeCommandTransport,adapter nativeAdapter,guard func()bool)(bool,error){
 if adapter==nil||transport==nil{return false,errNativeDisabled}
 if guard==nil||!guard(){return false,errRecordingBusy}
 if b.Token==""||b.Origin==""||b.Pending!=nil{return false,errNativeDisabled}
 path,e:=journalPath(dir,request);if e!=nil{return false,e}
 j,e:=readNativeJournal(path,b,request)
 exists:=e==nil
 if e!=nil&&!errors.Is(e,os.ErrNotExist){return false,e}
 var remote nativeCommand
 e=guarded(ctx,guard,func(ctx context.Context)error{
  var er error;remote,er=transport.preflight(ctx,b.Device,request);return er
 })
 if e!=nil{return false,e}
 if e=remote.validate(b,request);e!=nil{return false,e}
 if exists&&!sameNativeOperation(j.Command.Operation,remote.Operation){return false,errors.New("native command changed")}
 if remote.Operation.State!="pending"{
  // Do not adopt a terminal result unless this journal proves we applied it.
  // A canceled/revoked/failed command with unresolved local effects requires
  // explicit reconciliation, never an automatic repeat.
  if !exists||(j.Phase!="applied"&&j.Phase!="acknowledged")||remote.Operation.State!="applied"||remote.Operation.Error!=""{return false,errNativeUncertain}
  j.Phase="acknowledged";return true,atomicJSON(path,j)
 }
 if exists{
  if !reflect.DeepEqual(j.Command,remote){return false,errors.New("native command snapshot changed")}
  if j.Phase=="acknowledged"{return false,errNativeUncertain}
 }else{
  j=newNativeJournal(b,remote)
  if e=atomicJSON(path,j);e!=nil{return false,e}
 }
 // Durable intent comes before possible mutation. Recover a lost acknowledgement
 // by re-probing native postconditions rather than invoking the mutation twice.
 if j.Phase=="applied"{
  // Recheck a previously proven local result before retrying an uncommitted
  // acknowledgement; a user may have changed the recording in the meantime.
  var observed nativeProbe
  e=guarded(ctx,guard,func(ctx context.Context)error{var er error;observed,er=adapter.probe(ctx,j.Command);return er})
  if e!=nil{return false,e}
  if observed!=nativeAfter{return false,errNativeUncertain}
 }else{
  var observed nativeProbe
  e=guarded(ctx,guard,func(ctx context.Context)error{var er error;observed,er=adapter.probe(ctx,j.Command);return er})
  if e!=nil{return false,e}
  if observed==nativeBefore{
   if !guard(){return false,errRecordingBusy}
   j.Phase="applying"
   if e=atomicJSON(path,j);e!=nil{return false,e}
   // Check current server authorization again immediately before the adapter.
   var fresh nativeCommand
   e=guarded(ctx,guard,func(ctx context.Context)error{var er error;fresh,er=transport.preflight(ctx,b.Device,request);return er})
   if e!=nil{return false,e}
   if !reflect.DeepEqual(fresh,j.Command){return false,errNativeUncertain}
   e=guarded(ctx,guard,func(ctx context.Context)error{return adapter.apply(ctx,j.Command,guard)})
   if e!=nil{return false,e}
   e=guarded(ctx,guard,func(ctx context.Context)error{var er error;observed,er=adapter.probe(ctx,j.Command);return er})
   if e!=nil{return false,e}
  }
  if observed!=nativeAfter{return false,errNativeUncertain}
  j.Phase="applied"
  if e=atomicJSON(path,j);e!=nil{return false,e}
 }
 var ack nativeOperation
 e=guarded(ctx,guard,func(ctx context.Context)error{
  var er error;ack,er=transport.acknowledgeNative(ctx,nativeAck{b.Device,request,"applied"});return er
 })
 if e!=nil{return false,e}
 if !sameNativeOperation(j.Command.Operation,ack)||ack.State!="applied"||ack.Error!=""{return false,errNativeUncertain}
 j.Phase="acknowledged"
 if e=atomicJSON(path,j);e!=nil{return false,e}
 return true,nil
}
