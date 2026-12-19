package main

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "sort"
 "syscall"
 "time"
)

const cloudDeletedNote="cloud_deleted"
const localDeletedNote="local_deleted"
var errCloudTombstoneSave=errors.New("cloud tombstone persistence failed")
type librarySyncState struct{
 nextStatus,nextRecord time.Time
 after string
 absentSince map[string]time.Time
 reportedNames map[string]bool
 nextNameReport time.Time
}
type agentLibraryStatus struct{
 Device string `json:"device_id"`
 Protocol int `json:"protocol"`
 Capabilities []string `json:"capabilities"`
 Used int `json:"storage_used_percent"`
}
type agentLibraryRecord struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Revision int64 `json:"revision"`
 Type int `json:"record_type"`
 Created string `json:"created"`
 Local string `json:"local_state"`
 CloudDeleted int64 `json:"cloud_deleted_at"`
 CloudState string `json:"cloud_state"`
 Name string `json:"name"`
 DisplayTitle string `json:"display_title,omitempty"`
 Assets []struct{Format string `json:"format"`;Size int64 `json:"size"`;Verified bool `json:"verified"`} `json:"assets"`
}
type agentLibraryReport struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Revision int64 `json:"expected_revision"`
 Local string `json:"local_state"`
 ExplicitDelete bool `json:"explicit_delete,omitempty"`
}
func(c *uploadClient) libraryCall(ctx context.Context,method,path string,body,out any, originalName ...string)error{
 var raw []byte
 var e error
 if body!=nil{raw,e=json.Marshal(body);if e!=nil{return e}}
 req,e:=http.NewRequestWithContext(ctx,method,c.base+path,bytes.NewReader(raw));if e!=nil{return e}
 if body!=nil{req.Header.Set("Content-Type","application/json")}
 req.Header.Set("Accept","application/json")
 req.Header.Set("Authorization","Bearer "+c.token)
 if len(originalName)>0&&originalName[0]!=""{req.Header.Set("X-Sogou-Original-Filename",url.QueryEscape(originalName[0]))}
 resp,e:=c.client.Do(req)
 if e!=nil{if ctx.Err()!=nil{return ctx.Err()};return errSyncOffline}
 defer resp.Body.Close()
 if resp.StatusCode!=200{return requestFailure{resp.StatusCode,resp.StatusCode==408||resp.StatusCode==409||resp.StatusCode==429||resp.StatusCode>=500}}
 data,e:=io.ReadAll(io.LimitReader(resp.Body,65537))
 if e!=nil||len(data)>65536||json.Unmarshal(data,out)!=nil{return errors.New("invalid library reply")}
 return nil
}
func libraryHTTP(err error,code int)bool{
 var h requestFailure
 return errors.As(err,&h)&&h.status==code
}
func volumeUsed(root string)int{
 var st syscall.Statfs_t
 if syscall.Statfs(root,&st)!=nil||st.Blocks==0||st.Bavail>st.Blocks{return -1}
 return int(100*(1-float64(st.Bavail)/float64(st.Blocks)))
}
// Presence is a conservative observation, NOT a content-integrity proof.
// Unknown or incomplete index information never grants permission to delete.
func observeLocalRecord(saved,current *record,root string)string{
 if saved==nil||primaryAsset(saved)==nil{return ""}
 if current!=nil&&current.Indexed{
  if current.ID!=saved.ID||current.OEMID!=saved.OEMID||current.Created!=saved.Created||current.Type!=saved.Type||current.Note!=""||!livePairMatches(saved,current){return "unknown"}
  if !stable(primaryAsset(current)){return ""}
  return "present"
 }
 // Only report absence when both original canonical paths are missing and
 // their containing directories are still accessible on the expected volume.
 // A row without files, a changed mount, or a partially missing pair is unknown.
 for _,a:=range []*asset{saved.MP3,saved.WAV}{
  if a==nil{continue}
  if !inside(root,a.Path)||filepath.Clean(a.Path)!=a.Path{return "unknown"}
  parent:=filepath.Dir(a.Path)
  p,e:=filepath.EvalSymlinks(parent)
  if e!=nil||p!=parent{return "unknown"}
  st,e:=os.Stat(parent)
  if e!=nil||!st.IsDir(){return "unknown"}
  if _,e=os.Lstat(a.Path);!errors.Is(e,os.ErrNotExist){return "unknown"}
 }
 return "absent"
}
func(s *librarySyncState) confirmedLocal(id,observed string,now time.Time)string{
 if s.absentSince==nil{s.absentSince=map[string]time.Time{}}
 if observed!="absent"{delete(s.absentSince,id);return observed}
 since,ok:=s.absentSince[id]
 if !ok||now.Before(since){s.absentSince[id]=now;return ""}
 if now.Sub(since)<6*time.Second{return ""}
 return "absent"
}
func suppressCloudRecord(d *liveDisk,path,id string)error{
 r:=d.Queue.Records[id]
 if r==nil{return errors.New("unknown local queue record")}
 if r.Note==cloudDeletedNote{return nil}
 prior:=r.Note;r.Note=cloudDeletedNote
 if e:=liveSave(path,d);e!=nil{r.Note=prior;return e}
 return nil
}
func(s *librarySyncState) chooseRecord(d *liveDisk)string{
 ids:=liveRecordIDs(d)
 i:=sort.Search(len(ids),func(i int)bool{return ids[i]>s.after})
 if i==len(ids){i=0}
 if len(ids)==0{return ""}
 s.after=ids[i];return ids[i]
}
// A bounded step in the existing serial idle-only worker. It never writes OEM
// SQLite, modifies recordings, downloads files or acknowledges commands.
// Older LAN preview endpoints return 404: back off without blocking uploads.
func(s *librarySyncState) tick(ctx context.Context,c *uploadClient,b managedDisk,d *liveDisk,seen *state,root,path string,guard func()bool,now time.Time)error{
 if c==nil||d==nil||seen==nil||!guard(){return errRecordingBusy}
 if !now.Before(s.nextStatus){
  s.nextStatus=now.Add(time.Minute)
  var reply struct{Device string `json:"device_id"`;Protocol int `json:"protocol"`;BackupOriginal bool `json:"backup_original"`}
  e:=guarded(ctx,guard,func(ctx context.Context)error{
   ctx,cancel:=context.WithTimeout(ctx,4*time.Second);defer cancel()
   return c.libraryCall(ctx,"POST","/v3/device/library/status",agentLibraryStatus{b.Device,1,[]string{},volumeUsed(root)},&reply)
  })
  if libraryHTTP(e,404){s.nextStatus=now.Add(5*time.Minute);s.nextRecord=s.nextStatus;return nil}
  if e!=nil{return e}
  if reply.Device!=b.Device||reply.Protocol!=1{return errors.New("library status identity mismatch")}
  if d.BackupOriginal!=reply.BackupOriginal{
   prior:=d.BackupOriginal;d.BackupOriginal=reply.BackupOriginal
   if e=liveSave(path,d);e!=nil{d.BackupOriginal=prior;return errCloudTombstoneSave}
  }
 }
 if now.Before(s.nextRecord){return nil}
 s.nextRecord=now.Add(5*time.Second)
 id:=s.chooseRecord(d)
 if id==""{return nil}
 saved:=d.Queue.Records[id]
 var remote agentLibraryRecord
 e:=guarded(ctx,guard,func(ctx context.Context)error{
  ctx,cancel:=context.WithTimeout(ctx,4*time.Second);defer cancel()
  return c.libraryCall(ctx,"GET","/v3/device/library/record?device_id="+b.Device+"&record_id="+id,nil,&remote)
 })
 if libraryHTTP(e,404){return nil} // not registered yet; normal for queued new recordings
 if e!=nil{return e}
 if remote.Device!=b.Device||remote.Record!=id||remote.Type!=saved.Type||remote.Created!=saved.Created||remote.Revision<1{return errors.New("library record identity mismatch")}
 // Observe before marking the queue: a newly admitted record can share the
 // same pointer with the current scan, and the cloud marker is not a local
 // file anomaly. Validate the remote tombstone before using its metadata.
 if remote.CloudDeleted==0&&remote.Name==remote.Created&&seen.Records[id]!=nil&&seen.Records[id].Name!=""{_ =liveRegister(ctx,c,b.Device,seen.Records[id])}
 if remote.CloudDeleted!=0&&remote.CloudState!="deleted"{return errors.New("invalid cloud tombstone")}
 if remote.CloudDeleted==0{s.reportOriginalNames(ctx,c,b.Device,saved,root,guard,now)}
 observed:=s.confirmedLocal(id,observeLocalRecord(saved,seen.Records[id],root),now)
 if remote.CloudDeleted!=0{
  if !guard(){return errRecordingBusy}
  if e=suppressCloudRecord(d,path,id);e!=nil{return errCloudTombstoneSave}
 }
 explicit:=saved.Note==localDeletedNote&&observed=="absent"&&remote.CloudDeleted==0
 if observed==""||observed==remote.Local&&!explicit{return nil}
 // The server verifies the current revision and refuses reporting while a
 // command is pending. Do not overwrite a concurrent operation or retry blindly.
 var reply agentLibraryRecord
 e=guarded(ctx,guard,func(ctx context.Context)error{
  ctx,cancel:=context.WithTimeout(ctx,4*time.Second);defer cancel()
  return c.libraryCall(ctx,"POST","/v3/device/library/report",agentLibraryReport{b.Device,id,remote.Revision,observed,explicit},&reply)
 })
 if libraryHTTP(e,409){return nil}
 if e!=nil{return e}
 if reply.Device!=b.Device||reply.Record!=id||reply.Local!=observed||reply.Revision<remote.Revision{return errors.New("library report identity mismatch")}
 if reply.CloudDeleted!=0{return suppressCloudRecord(d,path,id)}
 return nil
}

 // Historical name backfill is advisory and uses only previously verified
 // queue identities. An old server returning 404 cannot block any upload.
 func(s *librarySyncState) reportOriginalNames(ctx context.Context,c *uploadClient,device string,r *record,root string,guard func()bool,now time.Time){
  if r==nil||now.Before(s.nextNameReport)||!guard(){return}
  if s.reportedNames==nil{s.reportedNames=map[string]bool{}}
  for _,a:=range []*asset{r.MP3,r.WAV}{
   if a==nil||!verified(a)||!validDigest(a.SHA256)||a.Size<=0||!inside(root,a.Path)||filepath.Clean(a.Path)!=a.Path{continue}
   f:=format(a.Path);if f==""{continue}
   id:=uploadIdentity{protocolVersion,device,r.ID,f,a.Size,a.SHA256}
   key:=r.ID+"/"+f+"/"+a.SHA256;if s.reportedNames[key]{continue}
   var reply struct{Saved bool `json:"saved"`}
   e:=guarded(ctx,guard,func(ctx context.Context)error{
    ctx,cancel:=context.WithTimeout(ctx,4*time.Second);defer cancel()
    return c.libraryCall(ctx,"POST","/v3/device/library/original-name",id,&reply,filepath.Base(a.Path))
   })
   if e==nil&&reply.Saved||libraryHTTP(e,422){s.reportedNames[key]=true}else if libraryHTTP(e,404){s.nextNameReport=now.Add(5*time.Minute);return}
   // One bounded metadata request per observer tick.
   return
  }
 }
