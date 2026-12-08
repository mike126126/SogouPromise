package main

import (
 "context"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "runtime"
 "syscall"
)

const restoreReserveBytes int64=64<<20

// Fetch exactly one bounded range through the authenticated backend. No
// external storage URL, redirect, untrusted filename or provider credential.
func(c *uploadClient) restoreRange(ctx context.Context,cmd nativeCommand,a nativeAsset,start,end int64)([]byte,error){
 o:=cmd.Operation
 if o.Action!="restore_local"||o.State!="pending"||!validHex(o.Device,16)||!validHex(o.Record,32)||!validNativeAsset(a)||start<0||end<start||end>=a.Size||end-start+1>chunkSize{return nil,errors.New("invalid restore range")}
 req,e:=http.NewRequestWithContext(ctx,"GET",c.base+"/v3/device/library/audio?device_id="+o.Device+"&record_id="+o.Record+"&format="+a.Format,nil)
 if e!=nil{return nil,e}
 req.Header.Set("Authorization","Bearer "+c.token)
 req.Header.Set("Range",fmt.Sprintf("bytes=%d-%d",start,end))
 req.Header.Set("Accept-Encoding","identity")
 resp,e:=c.client.Do(req);if e!=nil{return nil,e};defer resp.Body.Close()
 if resp.StatusCode!=http.StatusPartialContent{return nil,requestFailure{resp.StatusCode,resp.StatusCode==408||resp.StatusCode==429||resp.StatusCode>=500}}
 n:=end-start+1
 if resp.ContentLength!=n||resp.Header.Get("Content-Range")!=fmt.Sprintf("bytes %d-%d/%d",start,end,a.Size)||resp.Header.Get("X-Content-SHA256")!=a.SHA||(resp.Header.Get("Content-Encoding")!=""&&resp.Header.Get("Content-Encoding")!="identity"){return nil,errors.New("invalid restore range response")}
 buf,e:=io.ReadAll(io.LimitReader(resp.Body,n+1))
 if e!=nil||int64(len(buf))!=n{return nil,errors.New("incomplete restore response")}
 return buf,nil
}
type restoreRangeSource interface{restoreRange(context.Context,nativeCommand,nativeAsset,int64,int64)([]byte,error)}

func stagingSpace(dir string,need int64)bool{
 var st syscall.Statfs_t
 if need<0||syscall.Statfs(dir,&st)!=nil||st.Bsize<=0{return false}
 block:=uint64(st.Bsize)
 want:=uint64(need+restoreReserveBytes)
 return uint64(st.Bavail)>=(want+block-1)/block
}
func openRestorePart(dir,path string)(*os.File,error){
 fi,e:=os.Lstat(path)
 create:=errors.Is(e,os.ErrNotExist)
 if e!=nil&&!create{return nil,e}
 if !create&&(!fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0){return nil,errors.New("unsafe restore staging path")}
 flags:=os.O_RDWR|syscall.O_NOFOLLOW
 if create{flags|=os.O_CREATE|os.O_EXCL}
 f,e:=os.OpenFile(path,flags,0600);if e!=nil{return nil,e}
 got,e:=f.Stat()
 if e!=nil||!got.Mode().IsRegular()||got.Mode().Perm()&0077!=0||(!create&&!os.SameFile(fi,got)){f.Close();return nil,errors.New("unsafe restore staging identity")}
 stat,ok:=got.Sys().(*syscall.Stat_t);if !ok||stat.Nlink!=1{f.Close();return nil,errors.New("unsafe restore staging hard link")}
 if create{
  d,e:=os.Open(dir);if e!=nil{f.Close();return nil,e}
  e=d.Sync();d.Close();if e!=nil&&!(runtime.GOOS=="darwin"&&errors.Is(e,syscall.EINVAL)){f.Close();return nil,e}
 }
 return f,nil
}

// One bounded step, with a private generation-scoped staging directory.
// Never copy into the OEM recording directory or create an OEM index row.
// A native adapter must independently verify the staged digest and perform
// atomic native import before reporting successful restore.
func stageRestoreAsset(ctx context.Context,dir string,b managedDisk,cmd nativeCommand,a nativeAsset,source restoreRangeSource,guard func()bool)(string,bool,error){
 if guard==nil||!guard(){return "",false,errRecordingBusy}
 if source==nil||b.Token==""||b.Pending!=nil||cmd.Operation.Action!="restore_local"||cmd.Operation.State!="pending"{return "",false,errNativeDisabled}
 if e:=cmd.validate(b,cmd.Operation.Request);e!=nil{return "",false,e}
 matches:=false
 for _,expected:=range cmd.Record.Assets{if expected==a{matches=true}}
 if !matches||!validNativeAsset(a){return "",false,errors.New("restore asset not in command")}
 if e:=privateDir(dir);e!=nil{return "",false,e}
 // Include binding generation and content identity; no OEM paths are accepted.
 path:=filepath.Join(dir,"restore-"+b.Generation+"-"+cmd.Operation.Request+"-"+a.Format+"-"+a.SHA+".part")
 f,e:=openRestorePart(dir,path);if e!=nil{return "",false,e};defer f.Close()
 fi,e:=f.Stat();if e!=nil{return "",false,e}
 start:=fi.Size()
 if start<0||start>a.Size{return "",false,errors.New("invalid restore staging size")}
 if start<a.Size{
  if !stagingSpace(dir,a.Size-start){return "",false,errors.New("insufficient restore staging space")}
  n:=a.Size-start;if n>chunkSize{n=chunkSize}
  var buf []byte
  e=guarded(ctx,guard,func(ctx context.Context)error{var er error;buf,er=source.restoreRange(ctx,cmd,a,start,start+n-1);return er})
  if e!=nil{return "",false,e}
  if int64(len(buf))!=n{return "",false,errors.New("restore chunk size mismatch")}
  if !guard(){return "",false,errRecordingBusy}
  after,e:=f.Stat();if e!=nil||after.Size()!=start||!os.SameFile(fi,after){return "",false,errors.New("restore staging changed")}
  count,e:=f.WriteAt(buf,start)
  if e!=nil||int64(count)!=n{
   // Best-effort rollback of OUR private partial staging file only.
   _=f.Truncate(start);_=f.Sync()
   return "",false,errors.New("restore chunk write failed")
  }
  if e=f.Sync();e!=nil{return "",false,e}
  if start+n<a.Size{return path,false,nil}
 }
 // Never trust a previous chunk receipt or staged length as an integrity proof.
 // Recompute the whole file even on restart or duplicate invocation.
 var actual string
 e=guarded(ctx,guard,func(ctx context.Context)error{
  var er error;actual,er=hashSource(ctx,f,&asset{Size:a.Size});return er
 })
 if e!=nil{return "",false,e}
 after,e:=f.Stat()
 if e!=nil||after.Size()!=a.Size||!os.SameFile(fi,after){return "",false,errors.New("restore staging changed")}
 if actual!=a.SHA{
  // Do not delete or change any OEM file. Clear only the invalid private
  // download so a later explicit retry can download from byte zero.
  if !guard(){return "",false,errRecordingBusy}
  if e=f.Truncate(0);e!=nil{return "",false,e}
  if e=f.Sync();e!=nil{return "",false,e}
  return "",false,errors.New("restore full SHA256 mismatch")
 }
 if !guard(){return "",false,errRecordingBusy}
 current,e:=os.Lstat(path);if e!=nil||!current.Mode().IsRegular()||!os.SameFile(after,current){return "",false,errors.New("restore staging path changed")}
 return path,true,nil
}
