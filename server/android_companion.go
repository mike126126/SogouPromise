package main

import("database/sql";"errors";"net/http")

// A companion never changes the ASR identity, primary admission or existing
// transcript. The original recording is the only parent of both formats.
const androidCompanionSchema=`
CREATE TABLE IF NOT EXISTS android_companions(
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, format TEXT NOT NULL CHECK(format IN ('wav','mp3')),
 size INTEGER NOT NULL CHECK(size>0), sha256 TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,format),
 FOREIGN KEY(device_id,record_id) REFERENCES android_ingest(device_id,record_id)
);`
type companionPlan struct{
 Record string `json:"record_id"`
 Primary string `json:"primary"`
 Wanted string `json:"wanted"`
 Verified bool `json:"verified"`
}
func(a *api) androidCompanion(w http.ResponseWriter,r *http.Request){
 s:=a.s;q:=r.URL.Query()
 var id uploadIdentity
 switch r.Method{
 case "GET":id.Device=q.Get("device_id");id.Record=q.Get("record_id")
 case "POST":
  if readJSON(w,r,&id)!=nil||!validUploadLimit(id,liveMaxAudio){http.Error(w,"invalid companion identity",400);return}
 default:http.Error(w,"method not allowed",405);return
 }
 s.mu.Lock();defer s.mu.Unlock()
 if !validHex(id.Device,16)||!s.deviceOK(r,id.Device){http.Error(w,"device unauthorized",401);return}
 if e:=s.activeRecord(id.Device,id.Record);e!=nil{libraryFail(w,e);return}
 var primary,sha string;var size int64
 e:=s.db.QueryRow("SELECT format,size,sha256 FROM android_ingest WHERE device_id=? AND record_id=?",id.Device,id.Record).Scan(&primary,&size,&sha)
 if errors.Is(e,sql.ErrNoRows){http.Error(w,"Android parent admission required",409);return}
 if e!=nil{libraryFail(w,e);return}
 original,e:=s.uploadStatus(uploadIdentity{1,id.Device,id.Record,primary,size,sha})
 if e!=nil||!original.Verified{http.Error(w,"verified primary required",409);return}
 var backup bool
 if e=s.db.QueryRow("SELECT COALESCE((SELECT backup_original FROM sync_settings WHERE id=1),0)").Scan(&backup);e!=nil{libraryFail(w,e);return}
 plan:=companionPlan{Record:id.Record,Primary:primary}
 if primary=="wav"{plan.Wanted="mp3"}else if backup{plan.Wanted="wav"}
 // If a companion was admitted already, finish it even after a policy change,
 // but never admit a new WAV while quick sync is enabled.
 var pinnedFormat,pinnedSHA string;var pinnedSize int64
 e=s.db.QueryRow("SELECT format,size,sha256 FROM android_companions WHERE device_id=? AND record_id=?",id.Device,id.Record).Scan(&pinnedFormat,&pinnedSize,&pinnedSHA)
 if e==nil{
  plan.Wanted=pinnedFormat
  if receipt,err:=s.uploadStatus(uploadIdentity{1,id.Device,id.Record,pinnedFormat,pinnedSize,pinnedSHA});err==nil{plan.Verified=receipt.Verified}
 }else if !errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 if r.Method=="POST"{
  if id.Format!=plan.Wanted||id.Format==primary{http.Error(w,"companion not requested by current policy",409);return}
  if pinnedFormat!=""{if pinnedFormat!=id.Format||pinnedSHA!=id.SHA||pinnedSize!=id.Bytes{http.Error(w,"companion identity conflict",409);return}}else{
   if e=s.dbWriteBudget();e!=nil{libraryFail(w,e);return}
   if _,e=s.db.Exec("INSERT INTO android_companions VALUES(?,?,?,?,?)",id.Device,id.Record,id.Format,id.Bytes,id.SHA);e!=nil{libraryFail(w,e);return}
  }
 }
 writeJSON(w,plan)
}
