package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "strings"
 "time"
 "unicode/utf8"
)

// Per-record routing is immutable. A local reservation and its non-runnable
// ASR placeholder are committed before accepting the first audio byte.
const androidIngestSchema = `
CREATE TABLE IF NOT EXISTS android_ingest (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL,
 engine TEXT NOT NULL CHECK(engine IN ('local','cloud')),
 format TEXT NOT NULL CHECK(format IN ('wav','mp3')),
 size INTEGER NOT NULL CHECK(size>0), sha256 TEXT NOT NULL,
 transcript_sha TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(device_id,record_id),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
`
type androidRecordRequest struct {
 liveMetadata
 Name string `json:"name"`
 Engine string `json:"engine"`
 Format string `json:"format"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
}
type androidTranscriptRequest struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 AudioSHA string `json:"audio_sha256"`
 Text string `json:"text"`
 Segments []pwaTranscriptSegment `json:"segments,omitempty"`
}
func androidModel(db sqlReader,device string)(bool,error){
 var model string
 e:=db.QueryRow("SELECT COALESCE((SELECT model FROM device_models WHERE device_id=?),'E1')",device).Scan(&model)
 return model=="E2"||model=="S1",e
}
func(a *api) androidRegister(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var m androidRecordRequest
 if readJSON(w,r,&m)!=nil||!validUploadLimit(uploadIdentity{1,m.Device,m.Record,m.Format,m.Size,m.SHA},liveMaxAudio)||m.Type<0||m.Type>32||!validLabel(m.Created,128,false)||!validLabel(m.Name,256,false)||(m.Engine!="local"&&m.Engine!="cloud"){http.Error(w,"invalid Android recording metadata",400);return}
 s:=a.s;s.mu.Lock();defer s.mu.Unlock()
 if !s.deviceOK(r,m.Device){http.Error(w,"device unauthorized",401);return}
 android,e:=androidModel(s.db,m.Device)
 if e!=nil{libraryFail(w,e);return};if !android{http.Error(w,"Android model declaration required",409);return}
 if e=s.dbWriteBudget();e!=nil{libraryFail(w,e);return}
 tx,e:=s.db.Begin();if e!=nil{libraryFail(w,e);return};defer tx.Rollback()
 fail:=func(e error){libraryFail(w,e)}
 var engine,format,sha string;var size int64
 e=tx.QueryRow("SELECT engine,format,size,sha256 FROM android_ingest WHERE device_id=? AND record_id=?",m.Device,m.Record).Scan(&engine,&format,&size,&sha)
 if e==nil{
  if engine!=m.Engine||format!=m.Format||size!=m.Size||sha!=m.SHA{http.Error(w,"Android recording identity or engine conflict",409);return}
  var deleted int64;var typ int;var created string
  if e=tx.QueryRow("SELECT l.cloud_deleted,r.record_type,r.created FROM record_library l JOIN live_records r USING(device_id,record_id) WHERE l.device_id=? AND l.record_id=?",m.Device,m.Record).Scan(&deleted,&typ,&created);e!=nil{fail(e);return}
  if deleted!=0{http.Error(w,"cloud copy deleted",410);return}
  if typ!=m.Type||created!=m.Created{http.Error(w,"recording metadata conflict",409);return}
  writeJSON(w,map[string]string{"record_id":m.Record,"engine":m.Engine});return
 }
 if !errors.Is(e,sql.ErrNoRows){fail(e);return}
 // Never adopt an existing legacy recording or replace a previously started ASR.
 var n int
 if e=tx.QueryRow("SELECT count(*) FROM live_records WHERE device_id=? AND record_id=?",m.Device,m.Record).Scan(&n);e!=nil{fail(e);return}
 if n!=0{http.Error(w,"legacy recording identity conflict",409);return}
 if _,e=tx.Exec("INSERT INTO live_records(device_id,record_id,record_type,created) VALUES(?,?,?,?)",m.Device,m.Record,m.Type,m.Created);e!=nil{fail(e);return}
 if _,e=tx.Exec("INSERT INTO record_library(device_id,record_id,name) VALUES(?,?,?)",m.Device,m.Record,m.Name);e!=nil{fail(e);return}
 if _,e=tx.Exec("INSERT INTO record_primary(device_id,record_id,format) VALUES(?,?,?)",m.Device,m.Record,m.Format);e!=nil{fail(e);return}
 if _,e=tx.Exec("INSERT INTO android_ingest(device_id,record_id,engine,format,size,sha256) VALUES(?,?,?,?,?,?)",m.Device,m.Record,m.Engine,m.Format,m.Size,m.SHA);e!=nil{fail(e);return}
 if m.Engine=="local"{
  if _,e=tx.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,template,state,model,updated_at) VALUES(?,?,'asr','','waiting_local','sogou-local',?)",m.Device,m.Record,time.Now().Unix());e!=nil{fail(e);return}
 }
 if e=tx.Commit();e!=nil{fail(e);return}
 writeJSON(w,map[string]string{"record_id":m.Record,"engine":m.Engine})
}

// Authenticated local text is accepted only for the pinned audio identity,
// after its durable upload receipt. No fabricated speaker names or timing.
func(a *api) androidTranscript(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 s:=a.s
 // Authenticate the claimed device before allocating a larger body, and recheck
 // under the write lock after reading the body.
 dev:=r.Header.Get("X-E1-Device")
 s.mu.Lock();authorized:=validHex(dev,16)&&s.deviceOK(r,dev);s.mu.Unlock()
 if !authorized{http.Error(w,"device unauthorized",401);return}
 select{case s.editSlots<-struct{}{}:defer func(){<-s.editSlots}();default:http.Error(w,"transcript busy",503);return}
 var v androidTranscriptRequest
 if readBoundedJSON(w,r,&v,16<<20)!=nil||v.Device!=dev||!validHex(v.Record,32)||!validHex(v.AudioSHA,32)||len(v.Text)>maxTranscriptEdit||!utf8.ValidString(v.Text)||strings.ContainsRune(v.Text,0){http.Error(w,"invalid local transcript",400);return}
 for _,p:=range v.Segments{if p.Speaker!=""{http.Error(w,"local ASR speaker identity not supported",400);return}}
 timed,e:=validatePwaSegments(v.Segments,v.Text);if e!=nil{http.Error(w,"invalid local transcript segments",400);return}
 raw,e:=json.Marshal(v);if e!=nil{http.Error(w,"invalid local transcript",400);return}
 digest:=hashHex(raw)
 s.mu.Lock();defer s.mu.Unlock()
 if !s.deviceOK(r,dev){http.Error(w,"device unauthorized",401);return}
 if e=s.activeRecord(dev,v.Record);e!=nil{libraryFail(w,e);return}
 var engine,format,sha,previous string;var size int64
 e=s.db.QueryRow("SELECT engine,format,size,sha256,transcript_sha FROM android_ingest WHERE device_id=? AND record_id=?",dev,v.Record).Scan(&engine,&format,&size,&sha,&previous)
 if errors.Is(e,sql.ErrNoRows){http.Error(w,"Android recording not admitted",409);return};if e!=nil{libraryFail(w,e);return}
 if engine!="local"||sha!=v.AudioSHA{http.Error(w,"local transcript identity conflict",409);return}
 if previous!=""{
  if previous!=digest{http.Error(w,"local transcript already committed",409);return}
  writeJSON(w,map[string]string{"record_id":v.Record,"transcript_sha256":digest});return
 }
 reply,e:=s.uploadStatus(uploadIdentity{1,dev,v.Record,format,size,sha})
 if e!=nil||!reply.Verified{http.Error(w,"audio receipt required",409);return}
 if e=s.dbWriteBudget();e!=nil{libraryFail(w,e);return}
 tx,e:=s.db.Begin();if e!=nil{libraryFail(w,e);return};defer tx.Rollback()
 phase:="done";if strings.TrimSpace(v.Text)==""{phase="no_speech"}
 res,e:=tx.Exec("UPDATE ai_jobs SET state=?,result=?,updated_at=? WHERE device_id=? AND record_id=? AND kind='asr' AND template='' AND state='waiting_local' AND model='sogou-local'",phase,v.Text,time.Now().Unix(),dev,v.Record)
 if e!=nil{libraryFail(w,e);return};n,e:=res.RowsAffected();if e!=nil||n!=1{http.Error(w,"local task state conflict",409);return}
 if phase=="done"&&timed!=""{if _,e=tx.Exec("INSERT INTO ai_timed_segments(device_id,record_id,revision,segments) VALUES(?,?,1,?)",dev,v.Record,timed);e!=nil{libraryFail(w,e);return}}
 if _,e=tx.Exec("UPDATE android_ingest SET transcript_sha=? WHERE device_id=? AND record_id=?",digest,dev,v.Record);e!=nil{libraryFail(w,e);return}
 if e=tx.Commit();e!=nil{libraryFail(w,e);return}
 writeJSON(w,map[string]string{"record_id":v.Record,"transcript_sha256":digest})
}

// Runs under the same mutex as the existing upload admission and receiver.
func(a *api) admitAndroidAsset(w http.ResponseWriter,id uploadIdentity)bool{
 android,e:=androidModel(a.s.db,id.Device)
 if e!=nil{http.Error(w,"storage unavailable",503);return false}
 var format,sha string;var size int64
 e=a.s.db.QueryRow("SELECT format,size,sha256 FROM android_ingest WHERE device_id=? AND record_id=?",id.Device,id.Record).Scan(&format,&size,&sha)
 if errors.Is(e,sql.ErrNoRows){
  if android{http.Error(w,"Android recording admission required",409);return false};return true
 }
 if e!=nil{http.Error(w,"storage unavailable",503);return false}
 if format!=id.Format{
  if e=a.s.db.QueryRow("SELECT size,sha256 FROM android_companions WHERE device_id=? AND record_id=? AND format=?",id.Device,id.Record,id.Format).Scan(&size,&sha);e!=nil{http.Error(w,"Android companion admission required",409);return false}
 }
 if size!=id.Bytes||sha!=id.SHA{http.Error(w,"Android asset identity conflict",409);return false}
 return true
}
