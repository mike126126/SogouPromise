package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strings"
 "time"
 "unicode/utf8"
)

const textSchema = `
CREATE TABLE IF NOT EXISTS transcript_edits (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, revision INTEGER NOT NULL CHECK(revision>=3),
 text TEXT NOT NULL, updated_at INTEGER NOT NULL,
 PRIMARY KEY(device_id,record_id,revision),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
CREATE TABLE IF NOT EXISTS custom_summary_templates (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, instruction TEXT NOT NULL,
 revision INTEGER NOT NULL CHECK(revision>=1), updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS summary_inputs (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, kind TEXT NOT NULL DEFAULT 'summary' CHECK(kind='summary'),
 template TEXT NOT NULL, generation INTEGER NOT NULL CHECK(generation>=1),
 transcript_revision INTEGER NOT NULL, template_revision INTEGER NOT NULL,
 template_name TEXT NOT NULL, instruction TEXT NOT NULL, source_sha TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,template),
 FOREIGN KEY(device_id,record_id,kind,template) REFERENCES ai_jobs(device_id,record_id,kind,template) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS ai_text_steps (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, kind TEXT NOT NULL, template TEXT NOT NULL,
 phase TEXT NOT NULL, ordinal INTEGER NOT NULL, input_sha TEXT NOT NULL, model TEXT NOT NULL, result TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,kind,template,phase,ordinal),
 FOREIGN KEY(device_id,record_id,kind,template) REFERENCES ai_jobs(device_id,record_id,kind,template) ON DELETE CASCADE
);
`

const maxTranscriptEdit = 4<<20
type transcriptView struct {
 Revision int64 `json:"revision"`
 Source string `json:"source"`
 Text string `json:"text"`
 Updated int64 `json:"updated_at"`
}
type sqlReader interface{QueryRow(string,...any)*sql.Row}

func transcriptAt(db sqlReader,device,record string,rev int64)(transcriptView,error){
 v:=transcriptView{Revision:rev}
 if rev>=3{
  v.Source="manual"
  e:=db.QueryRow("SELECT text,updated_at FROM transcript_edits WHERE device_id=? AND record_id=? AND revision=?",device,record,rev).Scan(&v.Text,&v.Updated)
  return v,e
 }
 kind:="asr";v.Source="asr"
 if rev==2{kind="proofread";v.Source="proofread"}else if rev!=1{return v,sql.ErrNoRows}
 e:=db.QueryRow("SELECT result,updated_at FROM ai_jobs WHERE device_id=? AND record_id=? AND kind=? AND template='' AND state='done'",device,record,kind).Scan(&v.Text,&v.Updated)
 return v,e
}
func currentTranscript(db sqlReader,device,record string)(transcriptView,error){
 var rev int64
 e:=db.QueryRow("SELECT COALESCE(MAX(revision),0) FROM transcript_edits WHERE device_id=? AND record_id=?",device,record).Scan(&rev)
 if e!=nil{return transcriptView{},e}
 if rev>=3{return transcriptAt(db,device,record,rev)}
 v,e:=transcriptAt(db,device,record,2)
 if errors.Is(e,sql.ErrNoRows){return transcriptAt(db,device,record,1)}
 return v,e
}
func (s *store) activeRecord(device,record string)error{
 if !validHex(device,16)||!validHex(record,32){return liberr(400,"invalid_identity","Invalid device or recording.")}
 var deleted int64
 e:=s.db.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?",device,record).Scan(&deleted)
 if e!=nil{return recordMissing(e)}
 if deleted!=0{return liberr(410,"cloud_deleted","Recording deleted.")}
 return nil
}

type transcriptEditRequest struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Expected int64 `json:"expected_revision"`
 Text string `json:"text"`
 Segments []pwaTranscriptSegment `json:"segments,omitempty"`
}
type pwaTranscriptSegment struct{
 Start *float64 `json:"start"`
 Speaker string `json:"speaker"`
 Text string `json:"text"`
}
func validatePwaSegments(parts []pwaTranscriptSegment,text string)(string,error){
 if len(parts)==0{return "",nil}
 if len(parts)>10000{return "",errors.New("too many segments")}
 all:=make([]string,0,len(parts))
 for _,v:=range parts{
  if len(v.Speaker)>240||strings.ContainsAny(v.Speaker,"\r\n\x00")||strings.TrimSpace(v.Text)==""||len(v.Text)>32000||v.Start!=nil&&(*v.Start<0||*v.Start>31_536_000){return "",errors.New("invalid manual segment")}
  all=append(all,v.Text)
 }
 if strings.Join(all,"\n")!=text{return "",errors.New("segment text differs from transcript")}
 raw,e:=json.Marshal(parts);return string(raw),e
}
func readBoundedJSON(w http.ResponseWriter,r *http.Request,v any,limit int64)error{
 if r.Header.Get("Content-Type")!="application/json"{return errors.New("JSON required")}
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,limit));d.DisallowUnknownFields()
 if e:=d.Decode(v);e!=nil{return e}
 var extra any;if d.Decode(&extra)!=io.EOF{return errors.New("unexpected trailing data")}
 return nil
}
func(a *api) transcript(w http.ResponseWriter,r *http.Request){
 s:=a.s
 mut:=r.Method=="POST"
 if !mut&&r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 // Authenticate before allocating the larger edit body; recheck after reading it.
 s.mu.Lock();ok:=a.adminOK(r,mut);s.mu.Unlock()
 if !ok{libraryFail(w,liberr(403,"admin_required","Login and CSRF required."));return}
 var req transcriptEditRequest
 if mut{
  select{case s.editSlots<-struct{}{}:defer func(){<-s.editSlots}();default:libraryFail(w,liberr(503,"edit_busy","Retry the transcript edit."));return}
  if readBoundedJSON(w,r,&req,24<<20)!=nil{libraryFail(w,liberr(400,"invalid_json","Invalid or oversized transcript edit."));return}
  if req.Expected<1||len(req.Text)>maxTranscriptEdit||!utf8.ValidString(req.Text)||strings.ContainsRune(req.Text,0)||strings.TrimSpace(req.Text)==""{libraryFail(w,liberr(400,"invalid_transcript","Transcript must be nonempty and at most 4 MiB."));return}
 }else{req.Device=r.URL.Query().Get("device_id");req.Record=r.URL.Query().Get("record_id")}
 s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,mut){libraryFail(w,liberr(403,"admin_required","Login and CSRF required."));return}
 if e:=s.activeRecord(req.Device,req.Record);e!=nil{libraryFail(w,e);return}
 v,e:=currentTranscript(s.db,req.Device,req.Record)
 if errors.Is(e,sql.ErrNoRows){libraryFail(w,liberr(409,"transcript_not_ready","正在等待语音转写完成，请稍候。"));return}
 if e!=nil{libraryFail(w,e);return}
 var annotation string
 if v.Revision<3{e=s.db.QueryRow("SELECT segments FROM ai_timed_segments WHERE device_id=? AND record_id=? AND revision=?",req.Device,req.Record,v.Revision).Scan(&annotation);if e!=nil&&!errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}}
 if v.Revision>=3{
  e=s.db.QueryRow("SELECT segments FROM pwa_transcript_annotations WHERE device_id=? AND record_id=? AND revision=?",req.Device,req.Record,v.Revision).Scan(&annotation)
  if e!=nil&&!errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 }
 if mut{
  if v.Revision!=req.Expected{libraryFail(w,liberr(409,"transcript_revision_conflict","Reload the transcript before saving; your draft has not been applied."));return}
  nextAnnotation,er:=validatePwaSegments(req.Segments,req.Text)
  if er!=nil{libraryFail(w,liberr(400,"invalid_segments","Invalid manual transcript annotations."));return}
  if req.Text!=v.Text||nextAnnotation!=""&&annotation!=nextAnnotation{
   if e=s.dbWriteBudget();e!=nil{if isDiskPressure(e){libraryFail(w,liberr(507,"storage_pressure","Server disk space is low; keep your draft and retry."))}else{libraryFail(w,e)};return}
   next:=v.Revision+1;if next<3{next=3}
   now:=time.Now().Unix()
   tx,er:=s.db.Begin();if er!=nil{libraryFail(w,er);return};defer tx.Rollback()
   if _,e=tx.Exec("INSERT INTO transcript_edits(device_id,record_id,revision,text,updated_at) VALUES(?,?,?,?,?)",req.Device,req.Record,next,req.Text,now);e!=nil{libraryFail(w,e);return}
   if nextAnnotation!=""{if _,e=tx.Exec("INSERT INTO pwa_transcript_annotations VALUES(?,?,?,?)",req.Device,req.Record,next,nextAnnotation);e!=nil{libraryFail(w,e);return}}
   if e=tx.Commit();e!=nil{libraryFail(w,e);return}
   annotation=nextAnnotation;v=transcriptView{next,"manual",req.Text,now}
  }
 }
 var parts []pwaTranscriptSegment
 if annotation!=""{if e=json.Unmarshal([]byte(annotation),&parts);e!=nil{libraryFail(w,e);return}}
 writeJSON(w,struct{transcriptView;Segments []pwaTranscriptSegment `json:"segments,omitempty"`}{v,parts})
}

type summaryTemplateView struct{
 ID string `json:"id"`
 Name string `json:"name"`
 Instruction string `json:"instruction"`
 Revision int64 `json:"revision"`
 Builtin bool `json:"builtin"`
}
var builtinTemplateNames=map[string]string{"visual":"图文纪要","client":"客户沟通","mentor":"带教复盘","training":"培训分享","class":"课堂笔记","child":"孩子成长","elder":"长辈回忆","medical":"看诊记录","general":"通用记录","meeting":"会议纪要","interview":"访谈记录","study":"学习笔记"}
var builtinTemplateIDs=[]string{"general","visual","interview","client","mentor","training","class","child","elder","medical","meeting","study"}
func templateID(id string)bool{
 return summaryTemplates[id]!=""||strings.HasPrefix(id,"custom-")&&validHex(strings.TrimPrefix(id,"custom-"),16)
}
func getSummaryTemplate(db sqlReader,id string)(summaryTemplateView,error){
 if prompt:=summaryTemplates[id];prompt!=""{return summaryTemplateView{id,builtinTemplateNames[id],summaryV2Themes[id],2,true},nil}
 var v summaryTemplateView;v.ID=id
 if !templateID(id){return v,sql.ErrNoRows}
 e:=db.QueryRow("SELECT name,instruction,revision FROM custom_summary_templates WHERE id=?",id).Scan(&v.Name,&v.Instruction,&v.Revision)
 return v,e
}
type templateRequest struct{
 Action string `json:"action"`
 ID string `json:"id"`
 Name string `json:"name"`
 Instruction string `json:"instruction"`
 Expected int64 `json:"expected_revision"`
}
func(a *api) templates(w http.ResponseWriter,r *http.Request){
 s:=a.s;mut:=r.Method=="POST"
 if !mut&&r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 var req templateRequest
 if mut&&readJSON(w,r,&req)!=nil{libraryFail(w,liberr(400,"invalid_json","Invalid template request."));return}
 s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,mut){libraryFail(w,liberr(403,"admin_required","Login and CSRF required."));return}
 if mut{
  var e error
  if req.Action=="create"||req.Action=="update"{
   req.Name=strings.TrimSpace(req.Name);req.Instruction=strings.TrimSpace(req.Instruction)
   if req.Name==""||len(req.Name)>120||req.Instruction==""||len(req.Instruction)>4000||strings.ContainsRune(req.Name,0)||strings.ContainsRune(req.Instruction,0){libraryFail(w,liberr(400,"invalid_template","Name and instruction are required; maximum 120 and 4000 UTF-8 bytes."));return}
  }
  switch req.Action{
  case "create":
   if req.ID!=""||req.Expected!=0{e=liberr(400,"invalid_template","Create does not accept an existing ID or revision.");break}
   var count int
   e=s.db.QueryRow("SELECT count(*) FROM custom_summary_templates").Scan(&count)
   if e!=nil{break}
   if count>=100{e=liberr(409,"template_limit","At most 100 custom templates.");break}
   id,er:=randomHex(16);if er!=nil{e=er;break}
   req.ID="custom-"+id
   _,e=s.db.Exec("INSERT INTO custom_summary_templates(id,name,instruction,revision,updated_at) VALUES(?,?,?,1,?)",req.ID,req.Name,req.Instruction,time.Now().Unix())
  case "update","delete":
   if !strings.HasPrefix(req.ID,"custom-")||!templateID(req.ID)||req.Expected<1{e=liberr(400,"invalid_template","Only custom templates can be changed.");break}
   var res sql.Result
   if req.Action=="update"{res,e=s.db.Exec("UPDATE custom_summary_templates SET name=?,instruction=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?",req.Name,req.Instruction,time.Now().Unix(),req.ID,req.Expected)}else{
    res,e=s.db.Exec("DELETE FROM custom_summary_templates WHERE id=? AND revision=?",req.ID,req.Expected)
   }
   if e==nil{n,er:=res.RowsAffected();if er!=nil{e=er}else if n!=1{e=liberr(409,"template_revision_conflict","Reload the template before changing it.")}}
  default:e=liberr(400,"invalid_action","Unknown template action.")
  }
  if e!=nil{libraryFail(w,e);return}
  if req.Action=="delete"{writeJSON(w,map[string]any{"id":req.ID,"deleted":true});return}
  v,e:=getSummaryTemplate(s.db,req.ID);if e!=nil{libraryFail(w,e);return}
  writeJSON(w,v);return
 }
 items:=[]summaryTemplateView{}
 for _,id:=range builtinTemplateIDs{v,_:=getSummaryTemplate(s.db,id);items=append(items,v)}
 rows,e:=s.db.Query("SELECT id,name,instruction,revision FROM custom_summary_templates ORDER BY name,id")
 if e!=nil{libraryFail(w,e);return}
 for rows.Next(){var v summaryTemplateView;if e=rows.Scan(&v.ID,&v.Name,&v.Instruction,&v.Revision);e!=nil{break};items=append(items,v)}
 if e==nil{e=rows.Err()};rows.Close()
 if e!=nil{libraryFail(w,e);return}
 writeJSON(w,map[string]any{"items":items})
}

type summaryInput struct{
 Generation int64 `json:"generation"`
 TranscriptRevision int64 `json:"transcript_revision"`
 TemplateRevision int64 `json:"template_revision"`
 Name string `json:"template_name"`
 Instruction string `json:"-"`
 SHA string `json:"-"`
}
func loadSummaryInput(db sqlReader,device,record,template string)(summaryInput,error){
 var v summaryInput
 e:=db.QueryRow("SELECT generation,transcript_revision,template_revision,template_name,instruction,source_sha FROM summary_inputs WHERE device_id=? AND record_id=? AND template=?",device,record,template).Scan(&v.Generation,&v.TranscriptRevision,&v.TemplateRevision,&v.Name,&v.Instruction,&v.SHA)
 return v,e
}
// Backfill only preexisting built-in summary rows from schema 5. Those rows
// were always derived from the immutable AI proofreading result (revision 2).
func(s *store) backfillSummaryInputs()error{
 for _,id:=range builtinTemplateIDs{
  rows,e:=s.db.Query(`SELECT j.device_id,j.record_id,p.result FROM ai_jobs j JOIN ai_jobs p ON p.device_id=j.device_id AND p.record_id=j.record_id AND p.kind='proofread' AND p.template='' AND p.state='done'
 JOIN record_library l ON l.device_id=j.device_id AND l.record_id=j.record_id
 WHERE j.kind='summary' AND j.template=? AND l.cloud_deleted=0 AND NOT EXISTS(SELECT 1 FROM summary_inputs i WHERE i.device_id=j.device_id AND i.record_id=j.record_id AND i.template=j.template)`,id)
  if e!=nil{return e}
  type row struct{d,r,sha string}
  found:=[]row{}
  for rows.Next(){var v row;var source string;if e=rows.Scan(&v.d,&v.r,&source);e!=nil{break};v.sha=hashHex([]byte(source));found=append(found,v)}
  if e==nil{e=rows.Err()};rows.Close();if e!=nil{return e}
  for _,v:=range found{
   if _,e=s.db.Exec("INSERT OR IGNORE INTO summary_inputs(device_id,record_id,template,generation,transcript_revision,template_revision,template_name,instruction,source_sha) VALUES(?,?,?,1,2,1,?,?,?)",v.d,v.r,id,builtinTemplateNames[id],summaryTemplates[id],v.sha);e!=nil{return e}
  }
 }
 return nil
}
func(s *store) discoverSummaries()error{
 rows,e:=s.db.Query(`SELECT j.device_id,j.record_id FROM ai_jobs j JOIN record_library l USING(device_id,record_id)
 WHERE j.kind='proofread' AND j.template='' AND j.state='done' AND l.cloud_deleted=0
 AND NOT EXISTS(SELECT 1 FROM ai_jobs q WHERE q.device_id=j.device_id AND q.record_id=j.record_id AND q.kind='summary' AND q.template='general')`)
 if e!=nil{return e}
 ids:=[][2]string{}
 for rows.Next(){var v [2]string;if e=rows.Scan(&v[0],&v[1]);e!=nil{break};ids=append(ids,v)}
 if e==nil{e=rows.Err()};rows.Close();if e!=nil{return e}
 for _,v:=range ids{if _,e=s.queueSummary(v[0],v[1],"general",0,false);e!=nil{return e}}
 return nil
}
// All callers hold store.mu. A generation snapshots the source revision and
// template instruction, so subsequent edits cannot change in-flight work.
func(s *store) queueSummary(device,record,template string,expected int64,replace bool)(summaryInput,error){
 var zero summaryInput
 if !templateID(template){return zero,liberr(400,"invalid_template","Unknown summary template.")}
 if e:=s.backfillSummaryInputs();e!=nil{return zero,e}
 tx,e:=s.db.Begin();if e!=nil{return zero,e};defer tx.Rollback()
 old,e:=loadSummaryInput(tx,device,record,template)
 exists:=e==nil
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return zero,e}
 if exists&&!replace{return old,nil}
 if replace&&((exists&&expected!=old.Generation)||(!exists&&expected!=0)){return zero,liberr(409,"summary_generation_conflict","Reload the summary before regenerating.")}
 if exists{
  var state string
  if e=tx.QueryRow("SELECT state FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='summary' AND template=?",device,record,template).Scan(&state);e!=nil{return zero,e}
  if state=="running"{return zero,liberr(409,"summary_running","Wait for the running summary before regenerating.")}
 }
 t,e:=getSummaryTemplate(tx,template)
 if errors.Is(e,sql.ErrNoRows){return zero,liberr(404,"template_not_found","Summary template not found.")}
 if e!=nil{return zero,e}
 v,e:=currentTranscript(tx,device,record)
 if errors.Is(e,sql.ErrNoRows){return zero,liberr(409,"transcript_not_ready","正在等待语音转写完成，请稍候。")}
 if e!=nil{return zero,e}
 // An automatic or explicit summary should not silently use raw ASR when
 // proofreading is pending; the user may save their own edited transcript first.
 if v.Revision==1{return zero,liberr(409,"transcript_not_ready","正在等待自动校对完成，也可保存人工校对稿后生成总结。")}
 gen:=int64(1)
 if exists{gen=old.Generation+1
  if _,e=tx.Exec("DELETE FROM ai_text_steps WHERE device_id=? AND record_id=? AND kind='summary' AND template=?",device,record,template);e!=nil{return zero,e}
  // Explicit regeneration replaces the selected summary only. Editing the
  // transcript itself never changes an existing generated result.
  if _,e=tx.Exec("UPDATE ai_jobs SET state='queued',attempts=0,next_at=0,error='',result='',model='',updated_at=? WHERE device_id=? AND record_id=? AND kind='summary' AND template=?",time.Now().Unix(),device,record,template);e!=nil{return zero,e}
 }else{
  if _,e=tx.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,template) VALUES(?,?,'summary',?)",device,record,template);e!=nil{return zero,e}
 }
 vsha:=hashHex([]byte(v.Text))
 t.Instruction=summaryV5Prefix+t.Instruction
 if guide:=summaryV5Guides[template];guide!=""{t.Instruction+="\n"+guide}
 in:=summaryInput{gen,v.Revision,t.Revision,t.Name,t.Instruction,vsha}
 if _,e=tx.Exec(`INSERT INTO summary_inputs(device_id,record_id,template,generation,transcript_revision,template_revision,template_name,instruction,source_sha) VALUES(?,?,?,?,?,?,?,?,?)
 ON CONFLICT(device_id,record_id,template) DO UPDATE SET generation=excluded.generation,transcript_revision=excluded.transcript_revision,template_revision=excluded.template_revision,template_name=excluded.template_name,instruction=excluded.instruction,source_sha=excluded.source_sha`,device,record,template,gen,v.Revision,t.Revision,t.Name,t.Instruction,vsha);e!=nil{return zero,e}
 if e=tx.Commit();e!=nil{return zero,e}
 return in,nil
}
type regenerateRequest struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Template string `json:"template"`
 Expected int64 `json:"expected_generation"`
}
func(a *api) regenerateSummary(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 var req regenerateRequest
 if readJSON(w,r,&req)!=nil||req.Expected<0{libraryFail(w,liberr(400,"invalid_json","Invalid summary request."));return}
 s:=a.s;s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,true){libraryFail(w,liberr(403,"admin_required","Login and CSRF required."));return}
 if e:=s.activeRecord(req.Device,req.Record);e!=nil{libraryFail(w,e);return}
 if s.phaseB==nil||s.phaseB.ai==nil{libraryFail(w,liberr(409,"ai_not_configured","Configure SiliconFlow on the server first."));return}
 v,e:=s.queueSummary(req.Device,req.Record,req.Template,req.Expected,true)
 if e!=nil{libraryFail(w,e);return}
 writeJSON(w,v)
}
