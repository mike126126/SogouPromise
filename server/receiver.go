package main
import (
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "syscall"
)

func(s *store)uploadStatus(id uploadIdentity)(uploadReply,error){
 r:=uploadReply{uploadIdentity:id}
 var size int64
 if e:=s.db.QueryRow("SELECT size,offset,receipt FROM uploads WHERE device_id=? AND record_id=? AND format=? AND sha256=?",id.Device,id.Record,id.Format,id.SHA).Scan(&size,&r.Offset,&r.Receipt);e!=nil{return r,e}
 if size!=id.Bytes{return r,errors.New("asset identity conflict")}
 r.Verified=r.Receipt!=""
 if r.Verified&&r.Offset!=size{return r,errors.New("invalid receipt state")}
 if r.Verified{remote,e:=s.remoteVerified(id);if e!=nil{return r,e};if remote{return r,nil}}
 p:=s.objectPath(id)
 fi,e:=os.Lstat(p)
 if errors.Is(e,os.ErrNotExist)&&r.Offset==0&&!r.Verified{return r,nil}
 if e!=nil||!fi.Mode().IsRegular()||fi.Size()<r.Offset||(r.Verified&&fi.Size()!=size){return r,errors.New("object state inconsistent")}
 if r.Verified&&!verifyObject(p,size,id.SHA){return r,errors.New("verified object integrity mismatch")}
 return r,nil
}
func durableChunk(path string,offset int64,data []byte)error{
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW,0600);if e!=nil{return e};defer f.Close()
 fi,e:=f.Stat();if e!=nil||!fi.Mode().IsRegular()||fi.Size()<offset{return errors.New("object offset invalid")}
 if st,ok:=fi.Sys().(*syscall.Stat_t);!ok||st.Nlink!=1{return errors.New("unsafe object hard link")}
 // If a crash occurred between file fsync and SQLite commit, the unacknowledged
 // tail is not authoritative. Discard only that tail and write the requested chunk.
 if fi.Size()>offset{if e=f.Truncate(offset);e!=nil{return e}}
 n,e:=f.WriteAt(data,offset);if e!=nil{return e};if n!=len(data){return io.ErrShortWrite}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 d,e:=os.Open(filepath.Dir(path));if e!=nil{return e};defer d.Close()
 e=d.Sync();if errors.Is(e,syscall.EINVAL){return nil};return e
}
func verifyObject(path string,n int64,sha string)bool{
 fi,e:=os.Lstat(path);if e!=nil||!fi.Mode().IsRegular()||fi.Size()!=n{return false}
 f,e:=os.Open(path);if e!=nil{return false};defer f.Close()
 h:=sha256.New();got,e:=io.Copy(h,io.LimitReader(f,n+1))
 return e==nil&&got==n&&hex.EncodeToString(h.Sum(nil))==sha
}
func(a *api)upload(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 action:=strings.TrimPrefix(r.URL.Path,"/v1/uploads/")
 c,e:=decodeUploadRequest(w,r,action);id:=c.uploadIdentity
 limit:=a.maxUploadBytes;if limit==0{limit=64*1024*1024}
 if e!=nil||!validUploadLimit(id,limit){http.Error(w,"invalid upload identity",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.s.deviceOK(r,id.Device){http.Error(w,"device token invalid or revoked",401);return}
 if a.production&&!a.admitProductionUpload(w,id){return}
 if id.Format=="wav"{
  var primary string;if e=safePrimaryFormat(a.s,id,&primary);e!=nil{http.Error(w,"storage unavailable",503);return}
  var n int
  if e=a.s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=? AND format='mp3' AND receipt<>''",id.Device,id.Record).Scan(&n);e!=nil{http.Error(w,"storage unavailable",500);return}
  if n==0&&primary!="wav"{http.Error(w,"MP3 must be verified first",409);return}
 }
 reply,e:=a.s.uploadStatus(id)
 if errors.Is(e,sql.ErrNoRows){
  if action!="status"{http.Error(w,"query status before upload",409);return}
  if e=a.s.admitSpool(id.Bytes);e!=nil{storageUploadError(w,e);return}
  if _,e=a.s.db.Exec("INSERT INTO uploads(device_id,record_id,format,sha256,size) VALUES(?,?,?,?,?)",id.Device,id.Record,id.Format,id.SHA,id.Bytes);e!=nil{http.Error(w,"storage unavailable",500);return}
  reply,e=a.s.uploadStatus(id)
 }
 if e!=nil{http.Error(w,"upload state inconsistent",409);return}
 if a.production&&action=="status"{if name:=originalNameFromHeader(r,id);name!=""{if e=rememberOriginalName(a.s.db,id,name);e!=nil{http.Error(w,"name persistence unavailable",503);return}}}
 switch action{
 case "status":
 case "chunk":
  n:=int64(len(c.Data))
  if reply.Verified||c.Offset!=reply.Offset||c.Offset<0||n<=0||n>chunkSize||c.Offset+n>id.Bytes||!validHex(c.ChunkSHA,32)||hashHex(c.Data)!=c.ChunkSHA{http.Error(w,"chunk or offset mismatch",409);return}
  if e=a.s.admitChunk(id,c.Offset,n);e!=nil{storageUploadError(w,e);return}
  if e=durableChunk(a.s.objectPath(id),c.Offset,c.Data);e!=nil{storageUploadError(w,e);return}
  // File was fsynced before SQLite WAL commit. No successful response otherwise.
  res,e:=a.s.db.Exec("UPDATE uploads SET offset=? WHERE device_id=? AND record_id=? AND format=? AND sha256=? AND offset=? AND receipt=''",c.Offset+n,id.Device,id.Record,id.Format,id.SHA,c.Offset)
  if e!=nil{http.Error(w,"offset persistence failed",500);return}
  count,e:=res.RowsAffected();if e!=nil||count!=1{http.Error(w,"offset conflict",409);return}
  reply.Offset=c.Offset+n
 case "commit":
  if !reply.Verified{
   if reply.Offset!=id.Bytes||!verifyObject(a.s.objectPath(id),id.Bytes,id.SHA){http.Error(w,"full SHA256 verification failed",409);return}
   // A receipt acknowledges durable local staging, not remote verification.
   // The library independently tracks the verified private remote copy.
   receipt,e:=randomHex(32);if e!=nil{http.Error(w,"receipt unavailable",500);return}
   res,e:=a.s.db.Exec("UPDATE uploads SET receipt=? WHERE device_id=? AND record_id=? AND format=? AND sha256=? AND offset=size AND receipt=''",receipt,id.Device,id.Record,id.Format,id.SHA)
   if e!=nil{http.Error(w,"receipt persistence failed",500);return}
   n,e:=res.RowsAffected();if e!=nil||n!=1{http.Error(w,"receipt conflict",409);return}
   reply.Receipt=receipt;reply.Verified=true
  }
 default:http.NotFound(w,r);return
 }
 writeJSON(w,reply)
}

func safePrimaryFormat(s *store,id uploadIdentity,out *string)error{
 return s.db.QueryRow("SELECT COALESCE((SELECT format FROM record_primary WHERE device_id=? AND record_id=?),'')",id.Device,id.Record).Scan(out)
}
