package main

import("context";"database/sql";"errors";"strings";"net/http")

func imageManifestPathValid(rel string,recording bool)bool{
 if !recording{return imageDocPathValid(rel)}
 if !strings.HasSuffix(rel,"_rec.jpg"){return false}
 return imageDocPathValid(strings.TrimSuffix(rel,"_rec.jpg")+"_doc.jpg")
}
// Parent scope is enforced on every read, upload, and AI completion. The
// native mark values remain opaque until the OEM units are verified.
func(s *store) imageParentActive(dev,id string)error{
 var rec string
 e:=s.db.QueryRow("SELECT record_id FROM image_record_links WHERE device_id=? AND document_id=?",dev,id).Scan(&rec)
 if errors.Is(e,sql.ErrNoRows){return nil}
 if e!=nil{return e}
 return s.activeRecord(dev,rec)
}
type recordingImageResult struct{
 Document string `json:"document_id"`
 Record string `json:"record_id"`
 State string `json:"state"`
 Processing string `json:"processing"`
 Pages []imageDocumentPage `json:"pages"`
 NativeMarks []int64 `json:"native_marks"`
 Raw []string `json:"raw_pages,omitempty"`
 Summary string `json:"image_summary,omitempty"`
 Offsets []*int64 `json:"offset_ms,omitempty"`
 Timing string `json:"timing_source,omitempty"`
 Fusion *recordingFusionView `json:"fusion,omitempty"`
}
func(a *api) recordingImages(w http.ResponseWriter,r *http.Request){
 s:=a.s
 if r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","GET required."));return}
 s.mu.Lock();defer s.mu.Unlock()
 dev,rec:=r.URL.Query().Get("device_id"),r.URL.Query().Get("record_id")
 if r.URL.Path=="/v1/admin/images/record"{
  if !a.adminOK(r,false){libraryFail(w,liberr(401,"admin_required","Login required."));return}
 }else if !validHex(dev,16)||!s.deviceOK(r,dev){libraryFail(w,liberr(401,"device_required","Device token invalid or revoked."));return}
 if e:=s.activeRecord(dev,rec);e!=nil{libraryFail(w,e);return}
 var id string
 e:=s.db.QueryRow("SELECT document_id FROM image_record_links WHERE device_id=? AND record_id=?",dev,rec).Scan(&id)
 if errors.Is(e,sql.ErrNoRows){writeJSON(w,map[string]any{"items":[]recordingImageResult{}});return}
 if e!=nil{libraryFail(w,e);return}
 m,_,state,e:=s.imageLoad(dev,id)
 if e!=nil{libraryFail(w,e);return}
 if m.Record!=rec||state=="deleted"||state=="deleting"{libraryFail(w,liberr(410,"document_deleted","Image group deleted."));return}
 status,e:=s.imageStatus(dev,id,true);if e!=nil{libraryFail(w,e);return}
 out:=recordingImageResult{Document:id,Record:rec,State:state,Processing:status.Processing,Pages:m.Pages,NativeMarks:m.NativeMarks,Raw:status.Raw,Summary:status.Summary}
 out.Offsets,out.Timing=s.recordingImageOffsets(m)
 out.Fusion,e=s.recordingFusion(dev,id,rec);if e!=nil{libraryFail(w,e);return}
 if out.Fusion!=nil{out.Summary=""}
 writeJSON(w,map[string]any{"items":[]recordingImageResult{out}})
}
// Called by the existing storage worker, independently of AI availability.
// The parent tombstone already blocks reads and upload. Never mark a parent
// cleanup complete before all original attachment copies are verified gone.
func(b *stageB) recordingImageCleanup(ctx context.Context)(bool,error){
 s:=b.s
 if !s.imageMu.TryLock(){return false,nil}
 defer s.imageMu.Unlock()
 s.mu.Lock()
 if s.phaseB!=b{s.mu.Unlock();return false,nil}
 var dev,id string
 e:=s.db.QueryRow(`SELECT d.device_id,d.document_id FROM image_documents d JOIN image_record_links i USING(device_id,document_id) JOIN record_library r ON r.device_id=i.device_id AND r.record_id=i.record_id WHERE r.cloud_deleted<>0 AND d.state<>'deleted' ORDER BY d.rowid LIMIT 1`).Scan(&dev,&id)
 if errors.Is(e,sql.ErrNoRows){s.mu.Unlock();return false,nil}
 if e!=nil{s.mu.Unlock();return false,e}
 m,key,_,e:=s.imageLoad(dev,id)
 if e!=nil{s.mu.Unlock();return false,e}
 targets,actual,e:=imageTargets(b.remote)
 if e!=nil||key!=actual{s.mu.Unlock();return false,errors.New("original attachment storage must be restored")}
 tx,e:=s.db.Begin()
 if e==nil{
  _,e=tx.Exec("UPDATE image_documents SET state='deleting' WHERE device_id=? AND document_id=?",dev,id)
  if e==nil{_,e=tx.Exec("DELETE FROM image_ai_jobs WHERE device_id=? AND document_id=?",dev,id)}
  if e==nil{_,e=tx.Exec("DELETE FROM recording_image_visuals WHERE device_id=? AND document_id=?",dev,id)}
  if e==nil{_,e=tx.Exec("DELETE FROM recording_image_fusions WHERE device_id=? AND document_id=?",dev,id)}
  if e==nil{_,e=tx.Exec("DELETE FROM image_ocr_pages WHERE device_id=? AND document_id=?",dev,id)}
  if e==nil{e=tx.Commit()};_ =tx.Rollback()
 }
 s.mu.Unlock()
 if e!=nil{return false,e}
 for _,page:=range m.Pages{for _,target:=range targets{if e=imageRemove(ctx,target,imageOriginalPath(dev,page),page);e!=nil{return false,e}}}
 s.mu.Lock();defer s.mu.Unlock()
 tx,e=s.db.Begin();if e!=nil{return false,e};defer tx.Rollback()
 if _,e=tx.Exec("UPDATE image_document_pages SET stored=0 WHERE device_id=? AND document_id=?",dev,id);e!=nil{return false,e}
 if _,e=tx.Exec("UPDATE image_documents SET state='deleted' WHERE device_id=? AND document_id=?",dev,id);e!=nil{return false,e}
 return true,tx.Commit()
}
