package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "image/jpeg"
 "io"
 "net/http"
 "os"
 "path"
 "path/filepath"
 "regexp"
 "sort"
 "strconv"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)

// Independent E2 documents only. A recording's _rec attachments need the
// recording library's deletion transaction before their upload is enabled.
const imageDocumentSchema = `
CREATE TABLE IF NOT EXISTS image_documents (
 device_id TEXT NOT NULL REFERENCES devices(id), document_id TEXT NOT NULL,
 manifest TEXT NOT NULL, targets TEXT NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('pending','stored','deleting','deleted')),
 PRIMARY KEY(device_id,document_id)
);
CREATE TABLE IF NOT EXISTS image_document_pages (
 device_id TEXT NOT NULL, document_id TEXT NOT NULL, ordinal INTEGER NOT NULL,
 page_id TEXT NOT NULL, relative_path TEXT NOT NULL, size INTEGER NOT NULL, sha256 TEXT NOT NULL,
 stored INTEGER NOT NULL DEFAULT 0 CHECK(stored IN (0,1)),
 PRIMARY KEY(device_id,document_id,ordinal),
 UNIQUE(device_id,page_id), UNIQUE(device_id,relative_path),
 FOREIGN KEY(device_id,document_id) REFERENCES image_documents(device_id,document_id)
);
CREATE TABLE IF NOT EXISTS image_record_links (
 device_id TEXT NOT NULL, document_id TEXT NOT NULL, record_id TEXT NOT NULL,
 PRIMARY KEY(device_id,document_id), UNIQUE(device_id,record_id),
 FOREIGN KEY(device_id,document_id) REFERENCES image_documents(device_id,document_id),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
`
const imagePageLimit int64=32<<20
const imageDocLimit int64=128<<20

type imageDocumentPage struct {
 ID string `json:"page_id"`
 Ordinal int `json:"ordinal"`
 Relative string `json:"relative_path"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
}
type imageDocumentManifest struct {
 Device string `json:"device_id"`
 Document string `json:"document_id"`
 Title string `json:"title"`
 Extract bool `json:"extract"`
 Pages []imageDocumentPage `json:"pages"`
 Record string `json:"record_id,omitempty"`
 NativeMarks []int64 `json:"native_marks,omitempty"`
}
type imageDocumentStatus struct{
 Document string `json:"document_id"`
 State string `json:"state"`
 Stored []int `json:"stored_pages"`
 imageResultView
}
var imageDocPathPattern=regexp.MustCompile(`^([0-9]{4})\.([0-9]{2})/([0-9]{2})\.([0-9]{2})/([0-9]{8})_([0-9]{6})_[0-9]{3}_doc\.jpg$`)
func imageDocPathValid(rel string)bool{
 m:=imageDocPathPattern.FindStringSubmatch(rel)
 if m==nil||m[2]!=m[3]||m[5]!=m[1]+m[2]+m[4]{return false}
 t,e:=time.Parse("20060102150405",m[5]+m[6])
 return e==nil&&t.Year()>=2000&&t.Year()<=2099
}
func (m imageDocumentManifest) valid()bool{
 if !validHex(m.Device,16)||!validHex(m.Document,32)||!m.Extract||len(m.Pages)<1||len(m.Pages)>100||
  strings.TrimSpace(m.Title)==""||!utf8.ValidString(m.Title)||len(m.Title)>512||strings.IndexFunc(m.Title,unicode.IsControl)>=0{return false}
 if m.Record==""{if len(m.NativeMarks)!=0{return false}}else{if !validHex(m.Record,32)||len(m.NativeMarks)!=len(m.Pages){return false};for _,mark:=range m.NativeMarks{if mark<0{return false}}}
 ids,paths:=map[string]bool{},map[string]bool{}
 var total int64
 for i,p:=range m.Pages{
  if p.Ordinal!=i||!validHex(p.ID,32)||!validHex(p.SHA,32)||!imageManifestPathValid(p.Relative,m.Record!="")||p.Size<4||p.Size>imagePageLimit||ids[p.ID]||paths[p.Relative]{return false}
  ids[p.ID]=true;paths[p.Relative]=true;total+=p.Size
  if total>imageDocLimit{return false}
 }
 return true
}
func imageOriginalPath(device string,p imageDocumentPage)string{
 // Same permanent device and date namespace as original recording files.
 return path.Join("搜狗 E2-"+device,p.Relative)
}
type imageTarget struct{ id string; backend remoteBackend }
func imageTargets(b remoteBackend)([]imageTarget,string,error){
 var out []imageTarget
 add:=func(target remoteBackend)error{
  var id string
  switch d:=target.(type){
  case *localAudioStore:id="local:"+d.id
  case *dogeStore:
   // Doge's STS physical bucket/endpoint is populated and refreshed under
   // its own lock. Use stable configured identity, not mutable credentials.
   configured:=d.bucket+"\n"+d.prefix+"\n"+d.region
   if d.region!=""{configured+="\n"+d.endpoint}
   id="remote:"+hashHex([]byte(configured))
  default:return errors.New("unsupported image storage backend")
  }
  for _,v:=range out{if v.id==id{return errors.New("duplicate image storage destination")}}
  out=append(out,imageTarget{id,target});return nil
 }
 if d,ok:=b.(*dualStore);ok{
  a,z,_,e:=d.roles();if e!=nil{return nil,"",e}
  if e=add(a.remote);e!=nil{return nil,"",e};if e=add(z.remote);e!=nil{return nil,"",e}
 }else if e:=add(b);e!=nil{return nil,"",e}
 ids:=make([]string,len(out));for i,t:=range out{ids[i]=t.id};sort.Strings(ids)
 return out,strings.Join(ids,"\n"),nil
}
func imagePersist(ctx context.Context,target imageTarget,rel string,p imageDocumentPage,file string)error{
 switch d:=target.backend.(type){
 case *localAudioStore:
  root,e:=d.withRelative(rel).objectRoot(true);if e!=nil{return e};defer root.Close()
  leaf:=path.Base(rel)
  if _,e=root.Lstat(leaf);e==nil{return checkAudioFile(ctx,root,leaf,p.Size,p.SHA)}else if !errors.Is(e,os.ErrNotExist){return e}
  space,e:=localAudioSpace(root);if e!=nil||space.inodes==0||space.free<=d.reserve||p.Size>space.free-d.reserve{return errStoragePressure}
  src,e:=os.Open(file);if e!=nil{return e};defer src.Close()
  return writeAudioFile(ctx,root,leaf,src,p.Size,p.SHA)
 case *dogeStore:
  return d.persistKey(ctx,uploadIdentity{Protocol:1,Format:"jpg",Bytes:p.Size,SHA:p.SHA},file,d.namedKey(uploadIdentity{},rel),true)
 }
 return errors.New("unsupported image storage")
}
func imageRemove(ctx context.Context,target imageTarget,rel string,p imageDocumentPage)error{
 switch d:=target.backend.(type){
 case *localAudioStore:
  root,e:=d.withRelative(rel).objectRoot(false);if errors.Is(e,os.ErrNotExist){return nil};if e!=nil{return e};defer root.Close()
  leaf:=path.Base(rel)
  if _,e=root.Lstat(leaf);errors.Is(e,os.ErrNotExist){return nil}else if e!=nil{return e}
  if e=checkAudioFile(ctx,root,leaf,p.Size,p.SHA);e!=nil{return e}
  if e=root.Remove(leaf);e!=nil&&!errors.Is(e,os.ErrNotExist){return e}
  return syncAudioDir(root)
 case *dogeStore:
  return d.removeNamedVerified(ctx,uploadIdentity{Protocol:1,Format:"jpg",Bytes:p.Size,SHA:p.SHA},d.namedKey(uploadIdentity{},rel))
 }
 return errors.New("unsupported image storage")
}
func (s *store) imageStatus(dev,id string,detail bool)(imageDocumentStatus,error){
 out:=imageDocumentStatus{Document:id,Stored:[]int{}}
 if e:=s.imageParentActive(dev,id);e!=nil{return out,e}
 if e:=s.db.QueryRow("SELECT state FROM image_documents WHERE device_id=? AND document_id=?",dev,id).Scan(&out.State);e!=nil{return out,e}
 rows,e:=s.db.Query("SELECT ordinal FROM image_document_pages WHERE device_id=? AND document_id=? AND stored=1 ORDER BY ordinal",dev,id)
 if e!=nil{return out,e};defer rows.Close()
 for rows.Next(){var n int;if e=rows.Scan(&n);e!=nil{return out,e};out.Stored=append(out.Stored,n)}
 e=rows.Err();rows.Close();if e!=nil{return out,e}
 out.imageResultView,e=s.imageResult(dev,id,out.State,detail);return out,e
}
func (s *store) imageRegister(m imageDocumentManifest,targets string)error{
 if m.Record!=""{if e:=s.activeRecord(m.Device,m.Record);e!=nil{return e}}
 raw,e:=json.Marshal(m);if e!=nil{return e}
 var previous,oldTargets,state string
 e=s.db.QueryRow("SELECT manifest,targets,state FROM image_documents WHERE device_id=? AND document_id=?",m.Device,m.Document).Scan(&previous,&oldTargets,&state)
 if e==nil{
  if state=="deleted"||state=="deleting"{return liberr(410,"document_deleted","Document has been deleted.")}
  if previous!=string(raw)||oldTargets!=targets{return liberr(409,"document_conflict","Document identity or storage changed.")}
  return nil
 }
 if !errors.Is(e,sql.ErrNoRows){return e}
 if e=s.dbWriteBudget();e!=nil{return e}
 tx,e:=s.db.Begin();if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.Exec("INSERT INTO image_documents VALUES(?,?,?,?,'pending')",m.Device,m.Document,string(raw),targets);e!=nil{return e}
 if m.Record!=""{if _,e=tx.Exec("INSERT INTO image_record_links VALUES(?,?,?)",m.Device,m.Document,m.Record);e!=nil{return liberr(409,"record_image_conflict","Recording already has a different image group.")}}
 for _,p:=range m.Pages{
  var n int
  if e=tx.QueryRow("SELECT count(*) FROM image_document_pages WHERE device_id=? AND (page_id=? OR relative_path=?)",m.Device,p.ID,p.Relative).Scan(&n);e!=nil{return e}
  if n!=0{return liberr(409,"page_conflict","Image already belongs to another document.")}
  if _,e=tx.Exec("INSERT INTO image_document_pages(device_id,document_id,ordinal,page_id,relative_path,size,sha256) VALUES(?,?,?,?,?,?,?)",m.Device,m.Document,p.Ordinal,p.ID,p.Relative,p.Size,p.SHA);e!=nil{return e}
 }
 return tx.Commit()
}
func (s *store) imageLoad(dev,id string)(imageDocumentManifest,string,string,error){
 var m imageDocumentManifest;var raw,state,targets string
 e:=s.db.QueryRow("SELECT manifest,targets,state FROM image_documents WHERE device_id=? AND document_id=?",dev,id).Scan(&raw,&targets,&state)
 if errors.Is(e,sql.ErrNoRows){return m,"","",liberr(404,"document_not_found","Document not found.")}
 if e!=nil{return m,"","",e}
 if json.Unmarshal([]byte(raw),&m)!=nil||!m.valid()||m.Device!=dev||m.Document!=id{return m,"","",errors.New("invalid stored document")}
 return m,targets,state,nil
}
// Upload each original JPEG once, with bounded spool reservations. A retry
// never overwrites another object; both configured targets must verify before
// the document can report stored. No OCR is triggered by this layer.
func (s *store) imageUpload(ctx context.Context,r *http.Request,w http.ResponseWriter,m imageDocumentManifest,p imageDocumentPage,targets []imageTarget)error{
 if r.ContentLength!=p.Size||r.Header.Get("Content-Type")!="image/jpeg"{return liberr(400,"invalid_image","Expected original JPEG bytes.")}
 name,e:=randomHex(16);if e!=nil{return e}
 temp:=filepath.Join(s.root,"objects",".stageb-work-"+name)
 release,e:=s.reserveWork(temp,p.Size);if e!=nil{return e};defer release()
 f,e:=os.OpenFile(temp,os.O_CREATE|os.O_EXCL|os.O_RDWR,0600);if e!=nil{return e}
 defer os.Remove(temp);defer f.Close()
 n,e:=io.Copy(f,http.MaxBytesReader(w,r.Body,p.Size));if e!=nil||n!=p.Size{return liberr(400,"invalid_image","Incomplete image.")}
 if e=f.Sync();e!=nil{return e}
 if !verifyObject(temp,p.Size,p.SHA){return liberr(422,"image_checksum","Image checksum mismatch.")}
 if _,e=f.Seek(0,io.SeekStart);e!=nil{return e}
 cfg,e:=jpeg.DecodeConfig(f)
 if e!=nil||cfg.Width<=0||cfg.Height<=0||int64(cfg.Width)*int64(cfg.Height)>40_000_000{return liberr(422,"invalid_jpeg","Invalid or oversized JPEG dimensions.")}
 if e=f.Close();e!=nil{return e}
 rel:=imageOriginalPath(m.Device,p)
 for _,t:=range targets{if e=imagePersist(ctx,t,rel,p,temp);e!=nil{return liberr(503,"image_storage_unavailable","Image storage not verified; retry. ") }}
 s.mu.Lock();defer s.mu.Unlock()
 if !s.deviceOK(r,m.Device){return liberr(401,"device_required","Device token invalid or revoked.")}
 if e=s.imageParentActive(m.Device,m.Document);e!=nil{return e}
 tx,e:=s.db.Begin();if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.Exec("UPDATE image_document_pages SET stored=1 WHERE device_id=? AND document_id=? AND ordinal=?",m.Device,m.Document,p.Ordinal);e!=nil{return e}
 if _,e=tx.Exec("UPDATE image_documents SET state='stored' WHERE device_id=? AND document_id=? AND state='pending' AND NOT EXISTS(SELECT 1 FROM image_document_pages WHERE device_id=? AND document_id=? AND stored=0)",m.Device,m.Document,m.Device,m.Document);e!=nil{return e}
 if _,e=tx.Exec("INSERT OR IGNORE INTO image_ai_jobs(device_id,document_id) SELECT device_id,document_id FROM image_documents WHERE device_id=? AND document_id=? AND state='stored'",m.Device,m.Document);e!=nil{return e}
 return tx.Commit()
}
func(a *api) imageDocuments(w http.ResponseWriter,r *http.Request){
 s:=a.s
 // Serialize only this independent image pipeline. The recording and PWA
 // control mutex is never held during large file or storage network I/O.
 if !s.imageMu.TryLock(){libraryFail(w,liberr(503,"image_busy","Another image request is running."));return}
 defer s.imageMu.Unlock()
 q:=r.URL.Query();dev,id:=q.Get("device_id"),q.Get("document_id")
 var input imageDocumentManifest
 var action=path.Base(r.URL.Path)
 admin:=strings.HasPrefix(r.URL.Path,"/v1/admin/")
 if admin&&action!="delete"&&action!="retry"{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 switch action{
 case "register":
  if r.Method!="POST"||readBoundedJSON(w,r,&input,128<<10)!=nil||!input.valid(){libraryFail(w,liberr(400,"invalid_manifest","Invalid document manifest."));return}
  dev,id=input.Device,input.Document
 case "status","detail":
  if r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","GET required."));return}
 case "page":
  if r.Method!="PUT"{libraryFail(w,liberr(405,"method_not_allowed","PUT required."));return}
 case "retry":
  if r.Method!="POST"{libraryFail(w,liberr(405,"method_not_allowed","POST required."));return}
 case "delete":
  if r.Method!="POST"||q.Get("confirm")!="cloud"{libraryFail(w,liberr(400,"confirm_cloud_delete","Explicit cloud deletion required."));return}
 default:http.NotFound(w,r);return
 }
 s.mu.Lock()
 if admin{
  if !a.adminOK(r,true){s.mu.Unlock();libraryFail(w,liberr(403,"admin_required","Login and CSRF token required."));return}
 }else if !validHex(dev,16)||!s.deviceOK(r,dev){s.mu.Unlock();libraryFail(w,liberr(401,"device_required","Device token invalid or revoked."));return}
 if !validHex(dev,16){s.mu.Unlock();libraryFail(w,liberr(400,"invalid_identity","Invalid device."));return}
 if !validHex(id,32){s.mu.Unlock();libraryFail(w,liberr(400,"invalid_document","Invalid document ID."));return}
 if action=="status"||action=="detail"{
  out,e:=s.imageStatus(dev,id,action=="detail");s.mu.Unlock()
  if errors.Is(e,sql.ErrNoRows){e=liberr(404,"document_not_found","Document not found.")}
  if e!=nil{libraryFail(w,e);return};writeJSON(w,out);return
 }
 if action!="register"{if e:=s.imageParentActive(dev,id);e!=nil{s.mu.Unlock();libraryFail(w,e);return}}
 if action=="retry"{
  if s.phaseB==nil||s.phaseB.documentAI()==nil{s.mu.Unlock();libraryFail(w,liberr(409,"image_ai_not_configured","Configure a vision model first."));return}
  result,e:=s.db.Exec("UPDATE image_ai_jobs SET state='queued',attempts=0,next_at=0,error='' WHERE device_id=? AND document_id=? AND state='blocked' AND EXISTS(SELECT 1 FROM image_documents WHERE device_id=? AND document_id=? AND state='stored')",dev,id,dev,id)
  if e!=nil{s.mu.Unlock();libraryFail(w,e);return}
  n,e:=result.RowsAffected();if e!=nil||n!=1{s.mu.Unlock();libraryFail(w,liberr(409,"image_job_not_retryable","Document job cannot be retried."));return}
  out,e:=s.imageStatus(dev,id,false);s.mu.Unlock();if e!=nil{libraryFail(w,e);return};writeJSON(w,out);return
 }
 if s.phaseB==nil||s.phaseB.remote==nil{s.mu.Unlock();libraryFail(w,liberr(503,"image_storage_unavailable","Configure permanent storage first."));return}
 targets,key,e:=imageTargets(s.phaseB.remote)
 if e!=nil{s.mu.Unlock();libraryFail(w,liberr(503,"image_storage_unavailable","Image storage unavailable."));return}
 if action=="register"{
  e=s.imageRegister(input,key);s.mu.Unlock()
  if e!=nil{libraryFail(w,e);return}
 }else{
  m,old,state,err:=s.imageLoad(dev,id)
  if err!=nil{s.mu.Unlock();libraryFail(w,err);return}
  if m.Record!=""&&action=="delete"{s.mu.Unlock();libraryFail(w,liberr(409,"delete_record_instead","Delete the parent recording to remove its images."));return}
  if key!=old{s.mu.Unlock();libraryFail(w,liberr(409,"image_storage_changed","Original image storage must be restored before modifying this document."));return}
  if action=="page"{
   s.mu.Unlock()
   if state=="deleted"||state=="deleting"{libraryFail(w,liberr(410,"document_deleted","Document has been deleted."));return}
   i,err:=strconv.Atoi(q.Get("ordinal"));if err!=nil||i<0||i>=len(m.Pages){libraryFail(w,liberr(400,"invalid_page","Invalid page."));return}
   if e=s.imageUpload(r.Context(),r,w,m,m.Pages[i],targets);e!=nil{libraryFail(w,e);return}
  }else{
   if state=="deleted"{s.mu.Unlock();writeJSON(w,imageDocumentStatus{Document:id,State:"deleted",Stored:[]int{}});return}
   tx,err:=s.db.Begin()
   if err==nil{
    _,err=tx.Exec("UPDATE image_documents SET state='deleting' WHERE device_id=? AND document_id=?",dev,id)
    if err==nil{_,err=tx.Exec("DELETE FROM image_ai_jobs WHERE device_id=? AND document_id=?",dev,id)}
    if err==nil{_,err=tx.Exec("DELETE FROM image_ocr_pages WHERE device_id=? AND document_id=?",dev,id)}
    if err==nil{err=tx.Commit()};_ = tx.Rollback()
   }
   e=err
   s.mu.Unlock()
   if e!=nil{libraryFail(w,e);return}
   // A durable tombstone precedes every delete. Remove all exact original
   // objects, including a copy whose upload succeeded before its receipt.
   for _,p:=range m.Pages{for _,t:=range targets{if e=imageRemove(r.Context(),t,imageOriginalPath(dev,p),p);e!=nil{libraryFail(w,liberr(503,"image_delete_pending","Cloud deletion incomplete; retry."));return}}}
   s.mu.Lock()
   tx,err=s.db.Begin()
   if err==nil{
    _,err=tx.Exec("UPDATE image_document_pages SET stored=0 WHERE device_id=? AND document_id=?",dev,id)
    if err==nil{_,err=tx.Exec("UPDATE image_documents SET state='deleted' WHERE device_id=? AND document_id=?",dev,id)}
    if err==nil{err=tx.Commit()};_ = tx.Rollback()
   }
   s.mu.Unlock()
   if err!=nil{libraryFail(w,err);return}
  }
 }
 s.mu.Lock();out,e:=s.imageStatus(dev,id,false);s.mu.Unlock()
 if e!=nil{libraryFail(w,e);return};writeJSON(w,out)
}
