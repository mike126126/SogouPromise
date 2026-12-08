package main

import (
 "database/sql"
 "errors"
 "net/http"
 "strconv"
)

const pwaPreferenceSchema = `
CREATE TABLE IF NOT EXISTS pwa_transcript_annotations (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, revision INTEGER NOT NULL,
 segments TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,revision),
 FOREIGN KEY(device_id,record_id,revision) REFERENCES transcript_edits(device_id,record_id,revision)
);
CREATE TABLE IF NOT EXISTS pwa_record_preferences (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL,
 favorite INTEGER NOT NULL DEFAULT 0 CHECK(favorite IN (0,1)),
 template TEXT NOT NULL DEFAULT 'general',
 PRIMARY KEY(device_id,record_id),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
CREATE TABLE IF NOT EXISTS pwa_summary_todos (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, template TEXT NOT NULL,
 generation INTEGER NOT NULL, task_key TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,template,generation,task_key),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
`
type pwaPreference struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Favorite bool `json:"favorite"`
 Template string `json:"template"`
}
type pwaPreferenceRequest struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Action string `json:"action"`
 Favorite bool `json:"favorite"`
 Template string `json:"template"`
 Generation int64 `json:"generation"`
 Key string `json:"key"`
 Done bool `json:"done"`
}
func(a *api) pwaPreferences(w http.ResponseWriter,r *http.Request){
 s:=a.s;mut:=r.Method=="POST"
 if !mut&&r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,mut){libraryFail(w,liberr(403,"admin_required","Login and CSRF required."));return}
 if !mut{
  device,record:=r.URL.Query().Get("device_id"),r.URL.Query().Get("record_id")
  if device!=""||record!=""{
   if e:=s.activeRecord(device,record);e!=nil{libraryFail(w,e);return}
   template:=r.URL.Query().Get("template")
   rows,e:=s.db.Query("SELECT t.task_key FROM pwa_summary_todos t JOIN summary_inputs i ON i.device_id=t.device_id AND i.record_id=t.record_id AND i.template=t.template AND i.generation=t.generation JOIN ai_jobs j ON j.device_id=i.device_id AND j.record_id=i.record_id AND j.kind=i.kind AND j.template=i.template WHERE t.device_id=? AND t.record_id=? AND t.template=? AND j.state='done'",device,record,template)
   if e!=nil{libraryFail(w,e);return}
   defer rows.Close();keys:=[]string{}
   for rows.Next(){var key string;if e=rows.Scan(&key);e!=nil{libraryFail(w,e);return};keys=append(keys,key)}
   if e=rows.Err();e!=nil{libraryFail(w,e);return}
   writeJSON(w,map[string]any{"done":keys});return
  }
  // Limit response size and paginate; don't expose deleted records.
  limit,offset:=100,0
  if e:=parsePwaPagination(r,&limit,&offset);e!=nil{libraryFail(w,e);return}
  rows,e:=s.db.Query("SELECT p.device_id,p.record_id,p.favorite,p.template FROM pwa_record_preferences p JOIN record_library l USING(device_id,record_id) WHERE l.cloud_deleted=0 ORDER BY p.device_id,p.record_id LIMIT ? OFFSET ?",limit,offset)
  if e!=nil{libraryFail(w,e);return};defer rows.Close()
  out:=[]pwaPreference{}
  for rows.Next(){var v pwaPreference;if e=rows.Scan(&v.Device,&v.Record,&v.Favorite,&v.Template);e!=nil{libraryFail(w,e);return};out=append(out,v)}
  if e=rows.Err();e!=nil{libraryFail(w,e);return}
  writeJSON(w,map[string]any{"items":out});return
 }
 var req pwaPreferenceRequest
 if readJSON(w,r,&req)!=nil{libraryFail(w,liberr(400,"invalid_json","Invalid preference."));return}
 if e:=s.activeRecord(req.Device,req.Record);e!=nil{libraryFail(w,e);return}
 if e:=s.dbWriteBudget();e!=nil{if isDiskPressure(e){libraryFail(w,liberr(507,"storage_pressure","Server disk is low."))}else{libraryFail(w,e)};return}
 var e error
 switch req.Action{
 case "favorite":
  _,e=s.db.Exec("INSERT INTO pwa_record_preferences(device_id,record_id,favorite) VALUES(?,?,?) ON CONFLICT(device_id,record_id) DO UPDATE SET favorite=excluded.favorite",req.Device,req.Record,req.Favorite)
 case "template":
  if _,e=getSummaryTemplate(s.db,req.Template);errors.Is(e,sql.ErrNoRows){e=liberr(404,"template_not_found","Template not found.")}
  if e==nil{_,e=s.db.Exec("INSERT INTO pwa_record_preferences(device_id,record_id,template) VALUES(?,?,?) ON CONFLICT(device_id,record_id) DO UPDATE SET template=excluded.template",req.Device,req.Record,req.Template)}
 case "todo":
  if !validHex(req.Key,32)||req.Generation<1||!templateID(req.Template){e=liberr(400,"invalid_task","Invalid task identity.");break}
  var generation int64;var state string
  e=s.db.QueryRow("SELECT i.generation,j.state FROM summary_inputs i JOIN ai_jobs j USING(device_id,record_id,kind,template) WHERE i.device_id=? AND i.record_id=? AND i.template=?",req.Device,req.Record,req.Template).Scan(&generation,&state)
  if errors.Is(e,sql.ErrNoRows)||e==nil&&(generation!=req.Generation||state!="done"){e=liberr(409,"summary_generation_conflict","Reload the summary.");break}
  if e!=nil{break}
  if req.Done{
   var n int
   e=s.db.QueryRow("SELECT count(*) FROM pwa_summary_todos WHERE device_id=? AND record_id=? AND template=? AND generation=?",req.Device,req.Record,req.Template,generation).Scan(&n)
   if e==nil&&n>=100{e=liberr(409,"task_limit","Too many task markers.")}
   if e==nil{_,e=s.db.Exec("INSERT OR IGNORE INTO pwa_summary_todos VALUES(?,?,?,?,?)",req.Device,req.Record,req.Template,generation,req.Key)}
  }else{_,e=s.db.Exec("DELETE FROM pwa_summary_todos WHERE device_id=? AND record_id=? AND template=? AND generation=? AND task_key=?",req.Device,req.Record,req.Template,generation,req.Key)}
 default:e=liberr(400,"invalid_action","Unknown preference action.")
 }
 if e!=nil{libraryFail(w,e);return}
 writeJSON(w,map[string]bool{"saved":true})
}

func parsePwaPagination(r *http.Request,limit,offset *int)error{
 for k,p:=range map[string]*int{"limit":limit,"offset":offset}{
  if raw:=r.URL.Query().Get(k);raw!=""{n,e:=strconv.Atoi(raw);if e!=nil||n<0||k=="limit"&&(n<1||n>100)||k=="offset"&&n>1000000{return liberr(400,"invalid_pagination","Invalid pagination.")};*p=n}
 }
 return nil
}
