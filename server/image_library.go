package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "path"
 "strconv"
)

type imageLibraryRow struct{
 Device string `json:"device_id"`
 Document string `json:"document_id"`
 Title string `json:"title"`
 State string `json:"state"`
 Processing string `json:"processing"`
 Date string `json:"date"`
 Count int `json:"page_count"`
}
// The public response is a projection of the validated manifest. Never
// expose storage credentials, signed object URLs or internal target IDs.
func imageLibraryEntry(m imageDocumentManifest,state,processing,smart string)imageLibraryRow{
 title:=m.Title;if smart!=""{title=smart}
 return imageLibraryRow{m.Device,m.Document,title,state,processing,m.Pages[0].Relative[:13],len(m.Pages)}
}
func(s *store) imageLibraryList(limit,offset int)([]imageLibraryRow,int,error){
 var total int
 if e:=s.db.QueryRow("SELECT count(*) FROM image_documents d WHERE state<>'deleted' AND NOT EXISTS(SELECT 1 FROM image_record_links l WHERE l.device_id=d.device_id AND l.document_id=d.document_id)").Scan(&total);e!=nil{return nil,0,e}
 rows,e:=s.db.Query(`SELECT d.manifest,d.state,COALESCE(j.state,'waiting_upload'),COALESCE(j.title,'') FROM image_documents d LEFT JOIN image_ai_jobs j USING(device_id,document_id) WHERE d.state<>'deleted' AND NOT EXISTS(SELECT 1 FROM image_record_links l WHERE l.device_id=d.device_id AND l.document_id=d.document_id) ORDER BY d.rowid DESC LIMIT ? OFFSET ?`,limit,offset)
 if e!=nil{return nil,0,e};defer rows.Close()
 items:=[]imageLibraryRow{}
 for rows.Next(){
  var raw,state,processing,title string
  if e=rows.Scan(&raw,&state,&processing,&title);e!=nil{return nil,0,e}
  var m imageDocumentManifest
  if json.Unmarshal([]byte(raw),&m)!=nil||!m.valid(){return nil,0,errors.New("invalid document manifest")}
  if state=="deleting"{processing="deleting";title=""}
  if state=="stored"&&processing!="done"&&processing!="blocked"&&(s.phaseB==nil||s.phaseB.documentAI()==nil){processing="not_configured"}
  items=append(items,imageLibraryEntry(m,state,processing,title))
 }
 return items,total,rows.Err()
}
func(a *api) imageLibrary(w http.ResponseWriter,r *http.Request){
 s:=a.s
 w.Header().Set("Content-Type","application/json")
 if r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","GET required."));return}
 action:=path.Base(r.URL.Path);q:=r.URL.Query()
 // Original reads are serialized against image deletion, so a pending
 // deletion cannot race a new read. Do not hold s.mu across storage I/O.
 if action=="original"{
  if !s.imageMu.TryLock(){libraryFail(w,liberr(503,"image_busy","Image storage is busy; retry."));return}
  defer s.imageMu.Unlock()
 }
 s.mu.Lock()
 if !a.adminOK(r,false){s.mu.Unlock();libraryFail(w,liberr(401,"admin_required","Login required."));return}
 if action=="list"{
  limit,offset:=30,0;var e error
  if q.Has("limit"){limit,e=strconv.Atoi(q.Get("limit"));if e!=nil||limit<1||limit>100{s.mu.Unlock();libraryFail(w,liberr(400,"invalid_page","Invalid limit."));return}}
  if q.Has("offset"){offset,e=strconv.Atoi(q.Get("offset"));if e!=nil||offset<0||offset>1000000{s.mu.Unlock();libraryFail(w,liberr(400,"invalid_page","Invalid offset."));return}}
  items,total,e:=s.imageLibraryList(limit,offset);s.mu.Unlock()
  if e!=nil{libraryFail(w,e);return}
  writeJSON(w,map[string]any{"items":items,"total":total});return
 }
 dev,id:=q.Get("device_id"),q.Get("document_id")
 if !validHex(dev,16)||!validHex(id,32){s.mu.Unlock();libraryFail(w,liberr(400,"invalid_identity","Invalid document identity."));return}
 m,key,state,e:=s.imageLoad(dev,id)
 if e!=nil{s.mu.Unlock();libraryFail(w,e);return}
 if e=s.imageParentActive(dev,id);e!=nil{s.mu.Unlock();libraryFail(w,e);return}
 if state=="deleted"||(state=="deleting"&&action!="detail"){s.mu.Unlock();libraryFail(w,liberr(410,"document_deleted","Document deleted."));return}
 switch action{
 case "detail":
  status,e:=s.imageStatus(dev,id,true);s.mu.Unlock()
  if errors.Is(e,sql.ErrNoRows){e=liberr(404,"document_not_found","Document not found.")}
  if e!=nil{libraryFail(w,e);return}
  writeJSON(w,struct{
   Entry imageLibraryRow `json:"entry"`
   Status imageDocumentStatus `json:"status"`
   Pages []imageDocumentPage `json:"pages"`
  }{imageLibraryEntry(m,state,status.Processing,status.Title),status,m.Pages});return
 case "original":
  i,e:=strconv.Atoi(q.Get("ordinal"))
  if e!=nil||i<0||i>=len(m.Pages){s.mu.Unlock();libraryFail(w,liberr(400,"invalid_page","Invalid page."));return}
  var stored int
  e=s.db.QueryRow("SELECT stored FROM image_document_pages WHERE device_id=? AND document_id=? AND ordinal=?",dev,id,i).Scan(&stored)
  if e!=nil||stored!=1||state!="stored"||s.phaseB==nil||s.phaseB.remote==nil{s.mu.Unlock();libraryFail(w,liberr(409,"image_not_ready","Original image not yet available."));return}
  targets,actual,e:=imageTargets(s.phaseB.remote);s.mu.Unlock()
  if e!=nil||key!=actual{libraryFail(w,liberr(503,"image_storage_changed","Original storage is unavailable."));return}
  page:=m.Pages[i]
  var data []byte
  for _,t:=range targets{data,e=imageRead(r.Context(),t,imageOriginalPath(dev,page),page);if e==nil{break}}
  if e!=nil||len(data)==0{libraryFail(w,liberr(503,"image_storage_unavailable","Original image could not be verified."));return}
  s.mu.Lock();ok:=a.adminOK(r,false);parentErr:=s.imageParentActive(dev,id);s.mu.Unlock()
  if parentErr!=nil{libraryFail(w,parentErr);return}
  if !ok{libraryFail(w,liberr(401,"admin_required","Login required."));return}
  w.Header().Set("Content-Type","image/jpeg")
  w.Header().Set("Content-Length",strconv.Itoa(len(data)))
  w.Header().Set("Content-Disposition","inline; filename=\""+path.Base(page.Relative)+"\"")
  _,_=w.Write(data);return
 default:s.mu.Unlock();http.NotFound(w,r)
 }
}
