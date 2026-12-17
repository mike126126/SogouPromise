package main

import (
 "errors"
 "fmt"
 "math"
 "net/http"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "syscall"
)

const defaultSpoolLimit int64=16<<30
const defaultDiskReserve int64=512<<20
var errStoragePressure=errors.New("temporary storage capacity insufficient")
type diskSpace struct{ free,total int64; inodes uint64 }
type storagePolicy struct{
 limit,reserve int64
 space func(string)(diskSpace,error)
 work map[string]int64 // path -> maximum final size; protected by store.mu
}
type storageView struct{
 Limit int64 `json:"spool_limit_bytes"`
 Reserve int64 `json:"disk_reserve_bytes"`
 Used int64 `json:"spool_used_bytes"`
 UploadReserved int64 `json:"upload_reserved_bytes"`
 WorkReserved int64 `json:"work_reserved_bytes"`
 Free int64 `json:"object_volume_free_bytes"`
 DBFree int64 `json:"database_volume_free_bytes"`
 Total int64 `json:"object_volume_total_bytes"`
 State string `json:"state"`
 inodesOK bool
 dbInodesOK bool
 UnknownFiles int `json:"unknown_files"`
 OrphanObjects int `json:"orphan_objects"`
}
func safeAdd(a,b int64)int64{
 if a<0||b<0||a>math.MaxInt64-b{return math.MaxInt64}
 return a+b
}
func spaceBytes(n,block uint64)int64{if block==0||n>uint64(math.MaxInt64)/block{return math.MaxInt64};return int64(n*block)}
func statSpace(path string)(diskSpace,error){
 var st syscall.Statfs_t
 if e:=syscall.Statfs(path,&st);e!=nil{return diskSpace{},e}
 return diskSpaceFromStatfs(st)
}
// Btrfs allocates inodes dynamically and does not report a fixed inode pool.
// The zero/zero pair is "not reported", not inode exhaustion. Keep the
// byte reserve and actual filesystem write errors authoritative in that case.
// On filesystems reporting a finite inode pool, zero free inodes still blocks writes.
func diskSpaceFromStatfs(st syscall.Statfs_t)(diskSpace,error){
 if st.Bsize<=0||st.Bavail>st.Blocks{return diskSpace{},errors.New("invalid filesystem statistics")}
 inodes:=st.Ffree
 const btrfsMagic=0x9123683e
 if uint64(st.Type)==btrfsMagic&&st.Files==0&&st.Ffree==0{inodes=^uint64(0)}
 bytes:=func(n uint64)int64{return spaceBytes(n,uint64(st.Bsize))}
 return diskSpace{bytes(st.Bavail),bytes(st.Blocks),inodes},nil
}
func storagePolicyFromEnv()( *storagePolicy,error){
 read:=func(key string,def,min,max int64)(int64,error){
  v:=os.Getenv(key);if v==""{return def,nil}
  n,e:=strconv.ParseInt(v,10,64)
  if e!=nil||n<min||n>max{return 0,fmt.Errorf("invalid %s (bytes)",key)}
  return n,nil
 }
 limit,e:=read("SOGOU_SPOOL_LIMIT_BYTES",defaultSpoolLimit,64<<20,1<<50);if e!=nil{return nil,e}
 reserve,e:=read("SOGOU_DISK_RESERVE_BYTES",defaultDiskReserve,64<<20,1<<40);if e!=nil{return nil,e}
 return &storagePolicy{limit,reserve,statSpace,map[string]int64{}},nil
}
func knownReplicaName(name string)bool{return strings.HasPrefix(name,".replica-part-")&&validHex(strings.TrimPrefix(name,".replica-part-"),32)}
func knownWorkName(name string)bool{
 // randomHex(16) uses 32 hex characters; os.CreateTemp suffix is decimal.
 if strings.HasPrefix(name,".stageb-work-segment-"){
  x:=strings.TrimPrefix(name,".stageb-work-segment-")
  return len(x)>0&&len(x)<=20&&strings.Trim(x,"0123456789")==""
 }
 return strings.HasPrefix(name,".stageb-work-")&&validHex(strings.TrimPrefix(name,".stageb-work-"),16)
}
func knownObjectName(name string)bool{
 return strings.HasSuffix(name,".bin")&&validHex(strings.TrimSuffix(name,".bin"),32)
}
type inodeKey struct{dev,ino uint64}
// Called under store.mu. Count actual logical file sizes, including unknown
// files; deduplicate hard links to the same inode. Reserve the remaining
// declared bytes of incomplete uploads and active AI work separately.
func(s *store) storageSnapshot()(storageView,error){
 p:=s.storage
 if p==nil{return storageView{},errors.New("storage policy not configured")}
 dir:=filepath.Join(s.root,"objects")
 v:=storageView{Limit:p.limit,Reserve:p.reserve,State:"ok"}
 entries,e:=os.ReadDir(dir);if e!=nil{return v,e}
 sizes:=map[string]int64{}
 seen:=map[inodeKey]bool{}
 for _,entry:=range entries{
  fi,e:=entry.Info();if errors.Is(e,os.ErrNotExist){continue};if e!=nil{return v,e}
  if !fi.Mode().IsRegular(){return v,errors.New("unsafe entry in object storage")}
  name:=entry.Name()
  sizes[name]=fi.Size()
  st,ok:=fi.Sys().(*syscall.Stat_t);if !ok{return v,errors.New("filesystem inode identity unavailable")}
  key:=inodeKey{uint64(st.Dev),uint64(st.Ino)}
  if !seen[key]{v.Used=safeAdd(v.Used,fi.Size());seen[key]=true}
  if !knownObjectName(name)&&!knownWorkName(name)&&!knownReplicaName(name){v.UnknownFiles++}
 }
 tracked:=map[string]bool{}
 rows,e:=s.db.Query("SELECT u.device_id,u.record_id,u.format,u.sha256,u.size,u.offset,u.receipt,COALESCE(l.cloud_deleted,0) FROM uploads u LEFT JOIN record_library l USING(device_id,record_id)")
 if e!=nil{return v,e}
 for rows.Next(){
  id:=uploadIdentity{Protocol:1}
  var offset,deleted int64;var receipt string
  if e=rows.Scan(&id.Device,&id.Record,&id.Format,&id.SHA,&id.Bytes,&offset,&receipt,&deleted);e!=nil{rows.Close();return v,e}
  name:=filepath.Base(s.objectPath(id));tracked[name]=true
  if deleted!=0||receipt!=""||offset>=id.Bytes{continue}
  // Count the existing unacknowledged tail as occupied, not twice. It
  // can be truncated only by the existing durableChunk retry protocol.
  n:=id.Bytes-sizes[name]
  if n>0{v.UploadReserved=safeAdd(v.UploadReserved,n)}
 }
 e=rows.Err();rows.Close();if e!=nil{return v,e}
 for name:=range sizes{if knownObjectName(name)&&!tracked[name]{v.OrphanObjects++}}
 for path,max:=range p.work{
  remaining:=max-sizes[filepath.Base(path)]
  if remaining>0{v.WorkReserved=safeAdd(v.WorkReserved,remaining)}
 }
 // Probe free space after file sizes, conservatively accounting for work
 // that may have grown while the inventory was being collected.
 sp,e:=p.space(dir);if e!=nil{return v,e}
 db,e:=p.space(s.root);if e!=nil{return v,e}
 v.Free,v.Total,v.DBFree=sp.free,sp.total,db.free
 v.dbInodesOK=db.inodes>0
 v.inodesOK=sp.inodes>0&&v.dbInodesOK
 // "pressure" includes reserved space, while "critical" means writes
 // are physically constrained now. Neither state triggers data deletion.
 projected:=safeAdd(v.Used,safeAdd(v.UploadReserved,v.WorkReserved))
 pending:=safeAdd(v.UploadReserved,v.WorkReserved)
 if v.Free<=p.reserve||v.DBFree<=p.reserve||sp.inodes==0||db.inodes==0||v.Used>=p.limit{v.State="critical"}else if projected>=p.limit||pending>=v.Free-p.reserve{v.State="pressure"}
 return v,nil
}
func(s *store) admitSpool(extra int64)error{
 if s.storage==nil{return nil}
 v,e:=s.storageSnapshot();if e!=nil{return e}
 if extra<0||v.State=="critical"||safeAdd(v.Used,safeAdd(v.UploadReserved,safeAdd(v.WorkReserved,extra)))>v.Limit||safeAdd(v.UploadReserved,safeAdd(v.WorkReserved,extra))>v.Free-v.Reserve{return errStoragePressure}
 return nil
}
// Existing reserved uploads may make progress even when external writes or a
// lower configured cap invalidate aggregate reservations, provided the next
// chunk itself still fits. Keep active AI work reservations protected.
func(s *store) admitChunk(id uploadIdentity,offset,n int64)error{
 if s.storage==nil{return nil}
 v,e:=s.storageSnapshot();if e!=nil{return e}
 // durableChunk truncates any unacknowledged tail before rewriting.
 growth:=n
 fi,e:=os.Lstat(s.objectPath(id))
 if e==nil{
  if !fi.Mode().IsRegular(){return errors.New("unsafe upload path")}
  growth=offset+n-fi.Size();if growth<0{growth=0}
 }else if !errors.Is(e,os.ErrNotExist){return e}
 // At the exact cap a zero-growth rewrite of an unacknowledged crash tail
 // is allowed; otherwise an already reserved upload could never complete.
 if !v.inodesOK||v.DBFree<=v.Reserve||v.Free<=v.Reserve||safeAdd(v.Used,safeAdd(v.WorkReserved,growth))>v.Limit||safeAdd(v.WorkReserved,growth)>v.Free-v.Reserve{return errStoragePressure}
 return nil
}
// Reserve the complete temporary allocation before releasing the store lock
// for network or AI I/O. Reservation remains until the worker closes/removes it.
func(s *store) reserveWork(path string,n int64) (func(),error){
 s.mu.Lock();defer s.mu.Unlock()
 if s.storage==nil{return func(){},nil}
 if filepath.Dir(path)!=filepath.Join(s.root,"objects")||(!knownWorkName(filepath.Base(path))&&!knownReplicaName(filepath.Base(path)))||n<0{return nil,errors.New("invalid work reservation")}
 if _,ok:=s.storage.work[path];ok{return nil,errors.New("duplicate work reservation")}
 extra:=n
 if knownReplicaName(filepath.Base(path)){if st,e:=os.Lstat(path);e==nil{if !st.Mode().IsRegular(){return nil,errors.New("unsafe replica spool")};extra-=st.Size();if extra<0{extra=0}}else if !errors.Is(e,os.ErrNotExist){return nil,e}}
 if e:=s.admitSpool(extra);e!=nil{return nil,e}
 s.storage.work[path]=n
 return func(){s.mu.Lock();delete(s.storage.work,path);s.mu.Unlock()},nil
}
func isDiskPressure(e error)bool{return errors.Is(e,errStoragePressure)||errors.Is(e,syscall.ENOSPC)||errors.Is(e,syscall.EDQUOT)}
func(s *store) dbWriteBudget()error{
 if s.storage==nil{return nil}
 sp,e:=s.storage.space(s.root);if e!=nil{return e}
 if sp.free<=s.storage.reserve||sp.inodes==0{return errStoragePressure}
 return nil
}
func storageUploadError(w http.ResponseWriter,e error){
 if isDiskPressure(e){
  w.Header().Set("Retry-After","30")
  http.Error(w,"temporary server storage insufficient; retain recording and retry",http.StatusInsufficientStorage);return
 }
 http.Error(w,"storage unavailable",503)
}
func(a *api) storageStatus(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 s:=a.s;s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,false){libraryFail(w,liberr(401,"admin_required","Login required."));return}
 v,e:=s.storageSnapshot();if e!=nil{libraryFail(w,e);return}
 writeJSON(w,v)
}

