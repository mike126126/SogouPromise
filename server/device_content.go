package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "strings"
)

// Device content is deliberately separate from administrator APIs. A bound
// device may read only its own recording and select only a summary template.
// No admin cookie, AI credentials, storage URL or arbitrary action is accepted.
type deviceSummaryRequest struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Template string `json:"template"`
 Action string `json:"action"`
 Expected int64 `json:"expected_generation"`
}
type deviceContentTemplate struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Revision int64 `json:"revision"`
 Builtin bool `json:"builtin"`
}
type deviceContentResult struct {
 Record string `json:"record_id"`
 Title string `json:"title"`
 Template string `json:"template"`
 Generation int64 `json:"generation"`
 State string `json:"summary_state"`
 Summary string `json:"summary"`
 Overview string `json:"overview"`
 Raw *transcriptView `json:"raw,omitempty"`
 Segments []pwaTranscriptSegment `json:"segments,omitempty"`
 Fusion *recordingFusionView `json:"recording_fusion,omitempty"`
 ImagePages []imageDocumentPage `json:"recording_image_pages,omitempty"`
 ImageOffsets []*int64 `json:"recording_image_offsets_ms,omitempty"`
 ImageTiming string `json:"recording_image_timing,omitempty"`
}

func deviceOverview(markdown string) string {
 // V5 renders the overview as the first top-level section. Do not fall
 // through into quotes or tasks, and do not fabricate an AI overview.
 lines:=strings.Split(strings.ReplaceAll(markdown,"\r\n","\n"),"\n")
 in:=false
 var out []string
 for _,line:=range lines{
  line=strings.TrimSpace(line)
  if strings.HasPrefix(line,"# "){
   if in{break}
   in=line=="# 智能总结"
   continue
  }
  if !in||line==""||strings.HasPrefix(line,"#"){continue}
  out=append(out,strings.TrimSpace(strings.TrimPrefix(line,"- ")))
 }
 r:=[]rune(strings.Join(out," "))
 if len(r)>240{r=r[:240]}
 return string(r)
}
func (a *api) deviceContent(w http.ResponseWriter,r *http.Request){
 s:=a.s
 w.Header().Set("Content-Type","application/json")
 q:=r.URL.Query()
 req:=deviceSummaryRequest{Device:q.Get("device_id"),Record:q.Get("record_id"),Template:q.Get("template")}
 switch r.URL.Path{
 case "/v3/device/content/templates","/v3/device/content/record":
  if r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","GET required."));return}
 case "/v3/device/content/summary":
  if r.Method!="POST"{libraryFail(w,liberr(405,"method_not_allowed","POST required."));return}
  if readBoundedJSON(w,r,&req,16384)!=nil||req.Expected<0||
     (req.Action!="select"&&req.Action!="regenerate"){
   libraryFail(w,liberr(400,"invalid_action","Invalid summary request."));return
  }
 default:http.NotFound(w,r);return
 }
 s.mu.Lock();defer s.mu.Unlock()
 if !validHex(req.Device,16)||!s.deviceOK(r,req.Device){libraryFail(w,liberr(401,"device_required","Device token invalid or revoked."));return}
 if r.URL.Path=="/v3/device/content/templates"{
  items:=[]deviceContentTemplate{}
  for _,id:=range builtinTemplateIDs{
   t,e:=getSummaryTemplate(s.db,id);if e!=nil{libraryFail(w,e);return}
   items=append(items,deviceContentTemplate{t.ID,t.Name,t.Revision,t.Builtin})
  }
  rows,e:=s.db.Query("SELECT id,name,revision FROM custom_summary_templates ORDER BY name,id")
  if e!=nil{libraryFail(w,e);return}
  defer rows.Close()
  for rows.Next(){var t deviceContentTemplate;if e=rows.Scan(&t.ID,&t.Name,&t.Revision);e!=nil{libraryFail(w,e);return};items=append(items,t)}
  if e=rows.Err();e!=nil{libraryFail(w,e);return}
  writeJSON(w,map[string]any{"items":items});return
 }
 if e:=s.activeRecord(req.Device,req.Record);e!=nil{libraryFail(w,e);return}
 if r.Method=="POST"{
  if !templateID(req.Template){libraryFail(w,liberr(400,"invalid_template","Unknown summary template."));return}
  if _,e:=getSummaryTemplate(s.db,req.Template);errors.Is(e,sql.ErrNoRows){libraryFail(w,liberr(404,"template_not_found","Template not found."));return}else if e!=nil{libraryFail(w,e);return}
  // Existing summary selection never spends AI credits. Generation is
  // queued through the existing generation guard and transcript revision.
  _,e:=loadSummaryInput(s.db,req.Device,req.Record,req.Template)
  if e!=nil&&!errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
  if req.Action=="regenerate"||errors.Is(e,sql.ErrNoRows){
   if s.phaseB==nil||s.phaseB.ai==nil{libraryFail(w,liberr(409,"ai_not_configured","Configure AI on the server first."));return}
   if e=s.dbWriteBudget();e!=nil{libraryFail(w,e);return}
   if _,e=s.queueSummary(req.Device,req.Record,req.Template,req.Expected,req.Action=="regenerate");e!=nil{libraryFail(w,e);return}
  }
  if _,e=s.db.Exec("INSERT INTO pwa_record_preferences(device_id,record_id,template) VALUES(?,?,?) ON CONFLICT(device_id,record_id) DO UPDATE SET template=excluded.template",req.Device,req.Record,req.Template);e!=nil{libraryFail(w,e);return}
 }
 v,e:=s.getLibrary(req.Device,req.Record);if e!=nil{libraryFail(w,e);return}
 if req.Template==""{
  e=s.db.QueryRow("SELECT COALESCE((SELECT template FROM pwa_record_preferences WHERE device_id=? AND record_id=?),'general')",req.Device,req.Record).Scan(&req.Template)
  if e!=nil{libraryFail(w,e);return}
 }
 if !templateID(req.Template){libraryFail(w,liberr(400,"invalid_template","Unknown summary template."));return}
 out:=deviceContentResult{Record:req.Record,Title:v.Name,Template:req.Template,State:"not_started"}
 if v.DisplayTitle!=""{out.Title=v.DisplayTitle}
 e=s.db.QueryRow("SELECT state,result FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='summary' AND template=?",req.Device,req.Record,req.Template).Scan(&out.State,&out.Summary)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 if e==nil{
  in,err:=loadSummaryInput(s.db,req.Device,req.Record,req.Template)
  if err!=nil&&!errors.Is(err,sql.ErrNoRows){libraryFail(w,err);return}
  out.Generation=in.Generation
  if out.State=="done"{out.Overview=deviceOverview(out.Summary)}else{out.Summary=""}
 }
 // List rows request metadata only, with no full transcript/summary.
 if q.Get("view")=="list"{out.Summary="";writeJSON(w,out);return}
 var document string
 e=s.db.QueryRow("SELECT document_id FROM image_record_links WHERE device_id=? AND record_id=?",req.Device,req.Record).Scan(&document)
 if e==nil{
  m,_,state,err:=s.imageLoad(req.Device,document);if err!=nil{libraryFail(w,err);return}
  if state=="stored"&&m.Record==req.Record{
   out.ImagePages=m.Pages
   out.ImageOffsets,out.ImageTiming=s.recordingImageOffsets(m)
   out.Fusion,e=s.recordingFusion(req.Device,document,req.Record);if e!=nil{libraryFail(w,e);return}
  }
 }else if !errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 raw,e:=transcriptAt(s.db,req.Device,req.Record,1)
 if e==nil{
  out.Raw=&raw
  var annotation string
  e=s.db.QueryRow("SELECT segments FROM ai_timed_segments WHERE device_id=? AND record_id=? AND revision=1",req.Device,req.Record).Scan(&annotation)
  if e==nil{if e=json.Unmarshal([]byte(annotation),&out.Segments);e!=nil{libraryFail(w,e);return}}
  if e!=nil&&!errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 }else if !errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 writeJSON(w,out)
}
