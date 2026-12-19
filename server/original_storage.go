package main

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "errors"
 "io"
 "os"
 "path"
 "strings"
 "time"
)

// Each configured target has its own durable layout receipt. A missing
// receipt means old key, even when the new basename is already known.
type originalNaming struct{s *store;target string}
func bindOriginalNaming(b remoteBackend,s *store,target string){
 n:=&originalNaming{s,target}
 switch d:=b.(type){case *localAudioStore:d.naming=n;case *dogeStore:d.naming=n}
}
func originalNamingFor(b remoteBackend)*originalNaming{
 switch d:=b.(type){case *localAudioStore:return d.naming;case *dogeStore:return d.naming};return nil
}
func(n *originalNaming) relative(id uploadIdentity,readyOnly bool)(string,error){
 if n==nil{return "",nil}
 var rel,name string;var ready int
 e:=n.s.db.QueryRow("SELECT a.relative_path,a.filename,COALESCE(l.ready,0) FROM asset_original_names a LEFT JOIN asset_name_layout l ON l.target=? AND l.device_id=a.device_id AND l.record_id=a.record_id AND l.format=a.format AND l.sha256=a.sha256 WHERE a.device_id=? AND a.record_id=? AND a.format=? AND a.sha256=?",n.target,id.Device,id.Record,id.Format,id.SHA).Scan(&rel,&name,&ready)
 if errors.Is(e,sql.ErrNoRows){return "",nil};if e!=nil{return "",e}
 if readyOnly&&ready==0{return n.previous(id,true)}
 if !validOriginalFilename(name,id.Format)||path.Base(rel)!=name||!safeNamedPath(rel){return "",errors.New("invalid stored audio path")}
 return rel,nil
}
func safeNamedPath(rel string)bool{
 if len(rel)>1024||path.IsAbs(rel)||path.Clean(rel)!=rel||strings.Contains(rel,"\\"){return false}
 parts:=strings.Split(rel,"/")
 if len(parts)<3||len(parts)>5{return false}
 for _,p:=range parts{if p==""||p=="."||p==".."||strings.HasPrefix(p,".")||len(p)>255{return false}}
 return true
}
func(n *originalNaming) previous(id uploadIdentity,readyOnly bool)(string,error){
 var rel string
 q:="SELECT p.previous_path FROM asset_name_previous p WHERE p.device_id=? AND p.record_id=? AND p.format=? AND p.sha256=?"
 args:=[]any{id.Device,id.Record,id.Format,id.SHA}
 if readyOnly{q+=" AND EXISTS(SELECT 1 FROM asset_name_previous_ready r WHERE r.target=? AND r.device_id=p.device_id AND r.record_id=p.record_id AND r.format=p.format AND r.sha256=p.sha256)";args=append(args,n.target)}
 e:=n.s.db.QueryRow(q,args...).Scan(&rel)
 if errors.Is(e,sql.ErrNoRows){return "",nil}
 if e!=nil{return "",e}
 if !safeNamedPath(rel)||!validOriginalFilename(path.Base(rel),id.Format){return "",errors.New("invalid previous audio path")}
 return rel,nil
}
func(n *originalNaming) markReady(id uploadIdentity)error{
 _,e:=n.s.db.Exec("INSERT INTO asset_name_layout(target,device_id,record_id,format,sha256,ready) VALUES(?,?,?,?,?,1) ON CONFLICT(target,device_id,record_id,format,sha256) DO UPDATE SET ready=1,attempts=0,next_at=0",n.target,id.Device,id.Record,id.Format,id.SHA)
 return e
}
func(n *originalNaming) markClean(id uploadIdentity)error{
 _,e:=n.s.db.Exec("UPDATE asset_name_layout SET cleaned=1,attempts=0,next_at=0 WHERE target=? AND device_id=? AND record_id=? AND format=? AND sha256=? AND ready=1",n.target,id.Device,id.Record,id.Format,id.SHA)
 return e
}
func(n *originalNaming) retry(id uploadIdentity)error{
 _,e:=n.s.db.Exec("INSERT INTO asset_name_layout(target,device_id,record_id,format,sha256,attempts,next_at) VALUES(?,?,?,?,?,1,?) ON CONFLICT(target,device_id,record_id,format,sha256) DO UPDATE SET attempts=attempts+1,next_at=excluded.next_at",n.target,id.Device,id.Record,id.Format,id.SHA,time.Now().Add(5*time.Minute).Unix())
 return e
}

func(d *localAudioStore) withRelative(rel string)*localAudioStore{
 v:=*d;v.naming=nil;v.relative=rel;return &v
}
func(d *localAudioStore) objectName(id uploadIdentity)(string,error){
 if _,e:=localAudioName(id);e!=nil{return "",e}
 if d.relative==""{return localAudioName(id)}
 if !safeNamedPath(d.relative)||!validOriginalFilename(path.Base(d.relative),id.Format){return "",errors.New("invalid stored audio path")}
 return path.Base(d.relative),nil
}
func(d *localAudioStore) objectRoot(create bool)(*os.Root,error){
 r,e:=d.open();if e!=nil{return nil,e}
 if d.relative==""{return r,nil}
 if !safeNamedPath(d.relative){r.Close();return nil,errors.New("invalid stored audio path")}
 for _,part:=range strings.Split(path.Dir(d.relative),"/"){
  st,er:=r.Lstat(part)
  if errors.Is(er,os.ErrNotExist)&&create{
   if er=r.Mkdir(part,0700);er!=nil&&!errors.Is(er,os.ErrExist){r.Close();return nil,er}
   if er=syncAudioDir(r);er!=nil{r.Close();return nil,er};st,er=r.Lstat(part)
  }
  if er!=nil{r.Close();return nil,er}
  if !st.IsDir()||st.Mode().Perm()&0077!=0{r.Close();return nil,errors.New("unsafe named audio directory")}
  next,er:=r.OpenRoot(part)
  if er!=nil{r.Close();return nil,er}
  actual,er:=next.Stat(".")
  if er!=nil||!os.SameFile(st,actual){next.Close();r.Close();return nil,errors.New("named audio directory changed")}
  r.Close();r=next
 }
 return r,nil
}

func(n *originalNaming) persist(ctx context.Context,b remoteBackend,id uploadIdentity,file string)error{
 rel,e:=n.relative(id,false);if e!=nil{return e}
 switch d:=b.(type){
 case *localAudioStore:e=d.withRelative(rel).persist(ctx,id,file)
 case *dogeStore:e=d.persistKey(ctx,id,file,d.namedKey(id,rel),rel!="")
 default:return errors.New("unsupported named storage")
 }
 if e!=nil||rel==""{return e}
 return n.markReady(id)
}
func(n *originalNaming) rangeRead(ctx context.Context,b remoteBackend,id uploadIdentity,start,end int64)(io.ReadCloser,error){
 read:=func(rel string)(io.ReadCloser,error){
  switch d:=b.(type){case *localAudioStore:return d.withRelative(rel).openRange(ctx,id,start,end);case *dogeStore:return d.openRangeKey(ctx,id,start,end,d.namedKey(id,rel))}
  return nil,errors.New("unsupported named storage")
 }
 rel,e:=n.relative(id,true);if e!=nil{return nil,e}
 r,e:=read(rel)
 // A legacy read may race a completed migration. Re-read the durable
 // receipt once; never fall back to an unverified new path.
 if e!=nil{if next,er:=n.relative(id,true);er==nil&&next!=rel&&next!=""{return read(next)}}
 return r,e
}
func removeNamedAudio(ctx context.Context,b remoteBackend,id uploadIdentity,rel string)error{
 if rel==""{return nil}
 switch d:=b.(type){
 case *localAudioStore:
  raw:=d.withRelative(rel);r,e:=raw.objectRoot(false)
  if errors.Is(e,os.ErrNotExist){return nil};if e!=nil{return e}
  leaf,e:=raw.objectName(id);if e!=nil{r.Close();return e}
  _,e=r.Lstat(leaf);if e==nil{e=checkAudioFile(ctx,r,leaf,id.Bytes,id.SHA)}
  r.Close();if e!=nil&&!errors.Is(e,os.ErrNotExist){return e}
  if e=raw.remove(ctx,id);e!=nil{return e}
  // Remove only empty, private app-managed directories. Never recurse.
  if parent,er:=d.open();er==nil{
   for dir:=path.Dir(rel);strings.Contains(dir,"/");dir=path.Dir(dir){
    st,er:=parent.Lstat(dir);if er!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{break}
    if er=parent.Remove(dir);er!=nil{break}
    _=syncAudioDir(parent)
   };parent.Close()
  }
  return nil
 case *dogeStore:return d.removeNamedVerified(ctx,id,d.namedKey(id,rel))
 }
 return errors.New("unsupported named storage")
}
func(n *originalNaming) remove(ctx context.Context,b remoteBackend,id uploadIdentity)error{
 rel,e:=n.relative(id,false);if e!=nil{return e}
 prev,e:=n.previous(id,false);if e!=nil{return e}
 if e=removeNamedAudio(ctx,b,id,rel);e!=nil{return e}
 if prev!=rel{if e=removeNamedAudio(ctx,b,id,prev);e!=nil{return e}}
 if e=removeLegacyAudio(ctx,b,id);e!=nil{return e}
 if e=os.Remove(replicaPath(n.s,id,"name-layout/"+n.target));e!=nil&&!errors.Is(e,os.ErrNotExist){return e}
 return nil
}
func removeLegacyAudio(ctx context.Context,b remoteBackend,id uploadIdentity)error{
 switch d:=b.(type){case *localAudioStore:return d.withRelative("").remove(ctx,id);case *dogeStore:return d.deleteKey(ctx,d.objectKey(id))}
 return errors.New("unsupported legacy storage")
}

func verifyNamedReader(ctx context.Context,r io.ReadCloser,id uploadIdentity)error{
 defer r.Close()
 h:=sha256.New()
 got,e:=io.Copy(h,io.LimitReader(contextAudioReader{ctx,r},id.Bytes+1))
 if e!=nil||got!=id.Bytes||hex.EncodeToString(h.Sum(nil))!=id.SHA{return errors.New("named audio checksum failed")}
 return nil
}

// Migration runs on the serial storage worker after uploads/deletions.
// A dual-store copy lock excludes replica writes and delete workers. The
// durable ready receipt is committed only after full verification, before
// the legacy key is removed. Failed copies never destroy the old object.
func(b *stageB) originalNameStep(ctx context.Context)(bool,error){
 if b.remote==nil{return false,nil}
 targets:=[]remoteBackend{b.remote}
 var dual *dualStore
 if d,ok:=b.remote.(*dualStore);ok{
  dual=d;d.copyMu.Lock();defer d.copyMu.Unlock()
  // The configured home may no longer be the active destination after a
  // manual switch or failover. Finish the active layout before the standby.
  active,standby,_,e:=d.roles();if e!=nil{return false,e}
  targets=[]remoteBackend{active.remote,standby.remote}
 }
 for _,backend:=range targets{
  n:=originalNamingFor(backend);if n==nil{continue}
  id:=uploadIdentity{Protocol:1}
  var ready int
  q:="SELECT a.device_id,a.record_id,a.format,a.sha256,u.size,COALESCE(l.ready,0) FROM asset_original_names a JOIN uploads u USING(device_id,record_id,format,sha256) JOIN remote_assets r USING(device_id,record_id,format,sha256) JOIN record_library v USING(device_id,record_id) LEFT JOIN asset_name_layout l ON l.target=? AND l.device_id=a.device_id AND l.record_id=a.record_id AND l.format=a.format AND l.sha256=a.sha256 WHERE u.receipt<>'' AND r.state='verified' AND v.cloud_deleted=0 AND COALESCE(l.cleaned,0)=0 AND COALESCE(l.next_at,0)<=? AND NOT EXISTS(SELECT 1 FROM ai_jobs j WHERE j.device_id=a.device_id AND j.record_id=a.record_id AND j.kind='asr' AND j.model='tencent/16k_zh' AND j.state IN ('running','retry'))"
  args:=[]any{n.target,time.Now().Unix()}
  if dual!=nil{q+=" AND EXISTS(SELECT 1 FROM storage_copies c WHERE c.target=? AND c.device_id=a.device_id AND c.record_id=a.record_id AND c.format=a.format AND c.sha256=a.sha256 AND c.verified=1)";args=append(args,n.target)}
  q+=" ORDER BY a.device_id,a.record_id,a.format LIMIT 1"
  e:=b.s.db.QueryRow(q,args...).Scan(&id.Device,&id.Record,&id.Format,&id.SHA,&id.Bytes,&ready)
  if errors.Is(e,sql.ErrNoRows){continue};if e!=nil{return false,e}
  if ready==0{
   // Reuse the range-resume spool and digest-verified copy engine, with
   // a separate namespace so an in-progress replica cannot be reused.
   d:=&dualStore{s:b.s}
   e=d.copy(ctx,storageDestination{target:n.target,remote:backend},storageDestination{target:"name-layout/"+n.target,remote:backend},id)
  }
  if e==nil{
   rel,er:=n.relative(id,true);if er!=nil||rel==""{e=errors.New("new storage layout not committed")}else{
    var r io.ReadCloser
    r,e=n.rangeRead(ctx,backend,id,0,id.Bytes-1)
    if e==nil{e=verifyNamedReader(ctx,r,id)}
   }
  }
  if e==nil{
   // Old presigned URLs can outlive a task submission. Keep the old key
   // while Tencent is processing or may still fetch the audio.
   var pending int
   e=b.s.db.QueryRow("SELECT count(*) FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr' AND model='tencent/16k_zh' AND state IN ('running','retry')",id.Device,id.Record).Scan(&pending)
   if e==nil&&pending!=0{e=errors.New("waiting for active Tencent ASR")}
  }
  if e==nil{var prev string;prev,e=n.previous(id,false);if e==nil{e=removeNamedAudio(ctx,backend,id,prev)}}
  if e==nil{e=removeLegacyAudio(ctx,backend,id)}
  if e==nil{e=os.Remove(replicaPath(n.s,id,"name-layout/"+n.target));if errors.Is(e,os.ErrNotExist){e=nil}}
  if e==nil{return true,n.markClean(id)}
  if ctx.Err()!=nil{return false,ctx.Err()}
  return true,n.retry(id)
 }
 return false,nil
}

func(b *stageB) originalNameStatus()(known,unknown,pending int,e error){
 e=b.s.db.QueryRow("SELECT count(n.filename),count(*)-count(n.filename) FROM uploads u JOIN record_library l USING(device_id,record_id) LEFT JOIN asset_original_names n USING(device_id,record_id,format,sha256) WHERE u.receipt<>'' AND l.cloud_deleted=0").Scan(&known,&unknown)
 if e!=nil{return}
 targets:=[]remoteBackend{b.remote};dual,ok:=b.remote.(*dualStore)
 if ok{targets=[]remoteBackend{dual.home.remote,dual.backup.remote}}
 for _,backend:=range targets{
  n:=originalNamingFor(backend);if n==nil{continue}
  q:="SELECT count(*) FROM asset_original_names a JOIN remote_assets r USING(device_id,record_id,format,sha256) JOIN record_library v USING(device_id,record_id) LEFT JOIN asset_name_layout l ON l.target=? AND l.device_id=a.device_id AND l.record_id=a.record_id AND l.format=a.format AND l.sha256=a.sha256 WHERE r.state='verified' AND v.cloud_deleted=0 AND COALESCE(l.cleaned,0)=0"
  args:=[]any{n.target}
  if ok{q+=" AND EXISTS(SELECT 1 FROM storage_copies c WHERE c.target=? AND c.device_id=a.device_id AND c.record_id=a.record_id AND c.format=a.format AND c.sha256=a.sha256 AND c.verified=1)";args=append(args,n.target)}
  var count int
  if e=b.s.db.QueryRow(q,args...).Scan(&count);e!=nil{return};pending+=count
 }
 return
}
