package main

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "time"
)

type remoteRangeReader interface {
 openRange(context.Context,uploadIdentity,int64,int64)(io.ReadCloser,error)
}

func(s *store) remoteReader()remoteRangeReader{
 if s.phaseB==nil{return nil}
 r,_:=s.phaseB.remote.(remoteRangeReader);return r
}
// Called with the store lock; receipt remains stable even after local staging
// is evicted. Verification is historical, not a guarantee of current uptime.
func(s *store) remoteVerified(id uploadIdentity)(bool,error){
 if s.remoteReader()==nil{return false,nil}
 var n int
 e:=s.db.QueryRow("SELECT count(*) FROM remote_assets WHERE device_id=? AND record_id=? AND format=? AND sha256=? AND state='verified'",id.Device,id.Record,id.Format,id.SHA).Scan(&n)
 if e==nil&&n==1{if d,ok:=s.phaseB.remote.(*localAudioStore);ok{return d.available(id),nil}}
 return n==1,e
}

// Single range is sufficient for browser audio seeking and device downloads.
// Do not forward arbitrary upstream HTTP headers or signed storage URLs.
func audioRange(raw string,size int64)(start,end int64,partial bool,err error){
 end=size-1
 if size<=0{return 0,0,false,errors.New("empty audio")}
 if raw==""{return 0,end,false,nil}
 if !strings.HasPrefix(raw,"bytes=")||strings.Contains(raw,","){return 0,0,false,errors.New("unsupported range")}
 parts:=strings.Split(strings.TrimPrefix(raw,"bytes="),"-")
 if len(parts)!=2{return 0,0,false,errors.New("invalid range")}
 number:=func(v string)(int64,error){
  if v==""||strings.Trim(v,"0123456789")!=""{return 0,errors.New("invalid number")}
  return strconv.ParseInt(v,10,64)
 }
 if parts[0]==""{
  n,e:=number(parts[1]);if e!=nil||n==0{return 0,0,false,errors.New("invalid suffix")}
  if n>size{n=size}
  return size-n,end,true,nil
 }
 start,err=number(parts[0]);if err!=nil||start>=size{return 0,0,false,errors.New("unsatisfiable range")}
 if parts[1]!=""{
  end,err=number(parts[1]);if err!=nil||end<start{return 0,0,false,errors.New("invalid range")}
  if end>=size{end=size-1}
 }
 return start,end,true,nil
}
func serveRemoteAudio(w http.ResponseWriter,r *http.Request,reader remoteRangeReader,id uploadIdentity){
 etag:=fmt.Sprintf("%q",id.SHA)
 w.Header().Set("Accept-Ranges","bytes")
 if matchesETag(r.Header.Get("If-None-Match"),etag){
  w.WriteHeader(http.StatusNotModified);return
 }
 raw:=r.Header.Get("Range")
 if ir:=r.Header.Get("If-Range");ir!=""&&ir!=etag{raw=""}
 start,end,partial,e:=audioRange(raw,id.Bytes)
 if e!=nil{
  w.Header().Set("Content-Range",fmt.Sprintf("bytes */%d",id.Bytes))
  w.WriteHeader(http.StatusRequestedRangeNotSatisfiable);return
 }
 // HEAD is based on the durable verified metadata; GET performs the live
 // upstream read. A provider outage fails closed, never returns fake audio.
 var body io.ReadCloser
 if r.Method!="HEAD"{
  body,e=reader.openRange(r.Context(),id,start,end)
  if e!=nil{
   w.Header().Del("Content-Disposition");w.Header().Del("ETag");w.Header().Del("X-Content-SHA256")
   libraryFail(w,liberr(503,"remote_audio_unavailable","Server audio storage is temporarily unavailable. Retry later."));return
  }
  defer body.Close()
 }
 w.Header().Set("Content-Length",strconv.FormatInt(end-start+1,10))
 if partial{
  w.Header().Set("Content-Range",fmt.Sprintf("bytes %d-%d/%d",start,end,id.Bytes))
  w.WriteHeader(http.StatusPartialContent)
 }else{w.WriteHeader(http.StatusOK)}
 if body==nil{return}
 // Streaming with bounded memory. If the provider disconnects after headers,
 // abort the HTTP response instead of making truncated audio appear complete.
 buf:=make([]byte,64*1024)
 left:=end-start+1
 ctl:=http.NewResponseController(w)
 for left>0{
  n:=int64(len(buf));if n>left{n=left}
  got,er:=io.ReadFull(body,buf[:n])
  if got>0{
   _=ctl.SetWriteDeadline(time.Now().Add(30*time.Second))
   written,we:=w.Write(buf[:got]);if we!=nil||written!=got{return}
   left-=int64(got)
  }
  if er!=nil{panic(http.ErrAbortHandler)}
 }
}
func matchesETag(raw,etag string)bool{
 for _,v:=range strings.Split(raw,","){
  v=strings.TrimSpace(v);if v=="*"||strings.TrimPrefix(v,"W/")==etag{return true}
 }
 return false
}

// Only remove a local completed object when a durable verification of the exact
// remote identity exists. Never unlink an incomplete or unverified upload.
// The worker may be restarted between the database commit and unlink.
func(b *stageB) evictVerified()error{
 s:=b.s
 s.mu.Lock();defer s.mu.Unlock()
 if s.remoteReader()==nil{return nil}
 rows,e:=s.db.Query(`SELECT a.device_id,a.record_id,a.format,a.sha256,u.size
 FROM remote_assets a JOIN uploads u USING(device_id,record_id,format,sha256)
 JOIN record_library l USING(device_id,record_id)
 WHERE a.state='verified' AND u.receipt<>'' AND l.cloud_deleted=0
 AND NOT EXISTS(SELECT 1 FROM local_evictions x WHERE x.device_id=a.device_id AND x.record_id=a.record_id AND x.format=a.format AND x.sha256=a.sha256)`)
 if e!=nil{return e}
 ids:=[]uploadIdentity{}
 for rows.Next(){
  id:=uploadIdentity{Protocol:1}
  if e=rows.Scan(&id.Device,&id.Record,&id.Format,&id.SHA,&id.Bytes);e!=nil{rows.Close();return e}
  ids=append(ids,id)
 }
 e=rows.Err();rows.Close();if e!=nil{return e}
 pressure:=false
 if s.storage!=nil{v,err:=s.storageSnapshot();if err!=nil{return err};pressure=v.State!="ok"}
 evicted:=[]uploadIdentity{}
 for _,id:=range ids{
  // In local mode, a missing/replaced NAS volume must never cause staging eviction.
  if d,ok:=b.remote.(*localAudioStore);ok&&!d.available(id){continue}
  if d,ok:=b.remote.(*dualStore);ok&&!d.safeToEvict(id){continue}
  path:=s.objectPath(id)
  st,er:=os.Lstat(path)
  if errors.Is(er,os.ErrNotExist){evicted=append(evicted,id);continue}
  if er!=nil{return er}
  if !st.Mode().IsRegular(){return errors.New("unsafe local audio path")}
  // Preserve a verified MP3 for the first AI attempt when the queue is active;
  // while AI runs, the worker takes a private hard-linked snapshot. Any
  // paused/retry/blocked work can read again from remote without permanent cache.
  if id.Format=="mp3"&&b.ai!=nil&&!pressure{
   var state string
   var pause int
   er=s.db.QueryRow("SELECT state FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr' AND template=''",id.Device,id.Record).Scan(&state)
   if er!=nil&&!errors.Is(er,sql.ErrNoRows){return er}
   if er=s.db.QueryRow("SELECT count(*) FROM ai_pause").Scan(&pause);er!=nil{return er}
   if pause==0&&(state==""||state=="queued"||state=="running"){continue}
  }
  if er=os.Remove(path);er!=nil&&!errors.Is(er,os.ErrNotExist){return er}
  evicted=append(evicted,id)
 }
 if len(evicted)==0{return nil}
 dir,e:=os.Open(filepath.Join(s.root,"objects"));if e!=nil{return e}
 e=dir.Sync();closeErr:=dir.Close();if e!=nil{return e};if closeErr!=nil{return closeErr}
 tx,e:=s.db.Begin();if e!=nil{return e};defer tx.Rollback()
 for _,id:=range evicted{
  if _,e=tx.Exec("INSERT OR IGNORE INTO local_evictions(device_id,record_id,format,sha256) VALUES(?,?,?,?)",id.Device,id.Record,id.Format,id.SHA);e!=nil{return e}
 }
 return tx.Commit()
}

// The directory lock excludes another service instance. Only our own uniquely
// named temporary work files are removed on startup, not uncommitted recordings.
func(s *store) cleanStageBWork()error{
 dir:=filepath.Join(s.root,"objects")
 entries,e:=os.ReadDir(dir);if e!=nil{return e}
 for _,v:=range entries{
  if !knownWorkName(v.Name()){continue}
  fi,er:=v.Info();if er!=nil{return er}
  if !fi.Mode().IsRegular(){return errors.New("unsafe stageb work entry")}
  if e=os.Remove(filepath.Join(dir,v.Name()));e!=nil{return e}
 }
 d,e:=os.Open(dir);if e!=nil{return e};defer d.Close();return d.Sync()
}

// Snapshot a local file with a private hard link, or read from DogeCloud into
// a temporary file. Full digest and length are checked before sending to AI.
func(b *stageB) audioForAI(ctx context.Context,id uploadIdentity)(string,func(),error){
 s:=b.s
 dir:=filepath.Join(s.root,"objects")
 rnd,e:=randomHex(16);if e!=nil{return "",nil,e}
 path:=filepath.Join(dir,".stageb-work-"+rnd)
 cleanup:=func(){_ = os.Remove(path)}
 s.mu.Lock()
 var deleted int64
 e=s.db.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?",id.Device,id.Record).Scan(&deleted)
 if e!=nil||deleted!=0{s.mu.Unlock();return "",nil,&providerError{"recording_deleted",true}}
 e=os.Link(s.objectPath(id),path)
 s.mu.Unlock()
 if e==nil{
  if verifyObject(path,id.Bytes,id.SHA){return path,cleanup,nil}
  cleanup()
 }
 reader,_:=b.remote.(remoteRangeReader)
 if reader==nil{return "",nil,&providerError{"local_audio_checksum_failed",true}}
 release,e:=s.reserveWork(path,id.Bytes);if e!=nil{if errors.Is(e,errStoragePressure){return "",nil,&providerError{"ai_temporary_storage_pressure",false}};return "",nil,e}
 keep:=false
 defer func(){if !keep{cleanup();release()}}()
 src,e:=reader.openRange(ctx,id,0,id.Bytes-1)
 if e!=nil{return "",nil,&providerError{"remote_audio_unavailable",false}}
 defer src.Close()
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
 if e!=nil{if isDiskPressure(e){return "",nil,&providerError{"ai_temporary_storage_pressure",false}};return "",nil,&providerError{"ai_temporary_storage_unavailable",false}}
 n,e:=io.CopyN(f,src,id.Bytes);closeErr:=f.Close()
 if e!=nil||closeErr!=nil||n!=id.Bytes||!verifyObject(path,id.Bytes,id.SHA){
  cleanup();if isDiskPressure(e)||isDiskPressure(closeErr){return "",nil,&providerError{"ai_temporary_storage_pressure",false}};return "",nil,&providerError{"remote_audio_checksum_or_download_failed",false}
 }
 keep=true
 return path,func(){cleanup();release()},nil
}

