package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "sync"
 "strings"
 "time"
)

const stageBSchema = `
CREATE TABLE IF NOT EXISTS stageb_config (id INTEGER PRIMARY KEY CHECK(id=1), target TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS ai_pause (id INTEGER PRIMARY KEY CHECK(id=1), reason TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS remote_assets (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, format TEXT NOT NULL, sha256 TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'queued', attempts INTEGER NOT NULL DEFAULT 0,
 next_at INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '', verified_at INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(device_id,record_id,format,sha256),
 FOREIGN KEY(device_id,record_id,format,sha256) REFERENCES uploads(device_id,record_id,format,sha256)
);
CREATE TABLE IF NOT EXISTS ai_jobs (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, kind TEXT NOT NULL, template TEXT NOT NULL DEFAULT '',
 state TEXT NOT NULL DEFAULT 'queued', attempts INTEGER NOT NULL DEFAULT 0, next_at INTEGER NOT NULL DEFAULT 0,
 error TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '',
 updated_at INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(device_id,record_id,kind,template),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
`

type remoteBackend interface {
 persist(context.Context,uploadIdentity,string)error
 remove(context.Context,uploadIdentity)error
}
type recordingAI interface {
 transcribe(context.Context,string,int64)(string,error)
 chat(context.Context,string,string,string)(string,error)
}
type stageB struct {
 s *store
 remote remoteBackend
 ai recordingAI
 tencent *tencentASR
 asrModel,chatModel,summaryModel,visionModel string
 nextMetadata time.Time
}
func configureStageB(s *store)(*stageB,error){
 d,e:=newDogeStore();if e!=nil{return nil,e}
 ai,e:=newSiliconClient();if e!=nil{return nil,e}
 var target string
 e=s.db.QueryRow("SELECT target FROM stageb_config WHERE id=1").Scan(&target)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return nil,e}
 if d==nil{
  if target!=""||ai!=nil{return nil,errors.New("configured DogeCloud storage is required; cannot silently revert to local-only storage")}
  return nil,nil
 }
 newTarget:=d.bucket+"/"+d.prefix
 if target!=""&&target!=newTarget{return nil,errors.New("DogeCloud bucket/prefix differs from persisted configuration; migration required")}
 if _,e=s.db.Exec("INSERT OR IGNORE INTO stageb_config(id,target) VALUES(1,?)",newTarget);e!=nil{return nil,e}
 bindOriginalNaming(d,s,newTarget)
 b:=&stageB{s:s,remote:d}
 if ai!=nil{b.ai=ai;b.asrModel=ai.asrModel;b.chatModel=ai.chatModel;b.visionModel=os.Getenv("SOGOU_VISION_MODEL");if b.visionModel!=""&&!validModel(b.visionModel){return nil,errors.New("invalid vision model")}}
 return b,nil
}

type assetWork struct {id uploadIdentity; state string; attempts int}
type aiWork struct {device,record,kind,template,source,instruction,previousError string; attempts int; id uploadIdentity; summaryLines []summaryLine; transcriptRevision int64}
func (b *stageB) discover()error{
 // Scan durable receipts rather than relying on an in-memory notification: a crash
 // immediately after commit cannot lose an upload or transcription task.
 _,e:=b.s.db.Exec(`INSERT OR IGNORE INTO remote_assets(device_id,record_id,format,sha256)
 SELECT u.device_id,u.record_id,u.format,u.sha256 FROM uploads u JOIN record_library l USING(device_id,record_id)
 WHERE u.receipt<>'' AND l.cloud_deleted=0`)
 if e!=nil{return e}
 if b.ai==nil{return nil}
 _,e=b.s.db.Exec(`INSERT OR IGNORE INTO ai_jobs(device_id,record_id,kind,template)
 SELECT a.device_id,a.record_id,'asr','' FROM remote_assets a JOIN record_library l USING(device_id,record_id)
 WHERE a.state='verified' AND l.cloud_deleted=0 AND NOT EXISTS(SELECT 1 FROM android_ingest i WHERE i.device_id=a.device_id AND i.record_id=a.record_id AND i.engine='local') AND (a.format='mp3' OR EXISTS(SELECT 1 FROM record_primary p WHERE p.device_id=a.device_id AND p.record_id=a.record_id AND p.format=a.format))`)
 if e!=nil{return e}
 _,e=b.s.db.Exec(`INSERT OR IGNORE INTO ai_jobs(device_id,record_id,kind,template)
 SELECT j.device_id,j.record_id,'proofread','' FROM ai_jobs j JOIN record_library l USING(device_id,record_id)
 WHERE j.kind='asr' AND j.state='done' AND l.cloud_deleted=0`)
 if e!=nil{return e}
 // One-time recovery of the legacy permanent alignment failure. The new
 // worker validates and discards only malformed, matching checkpoints.
 // New format exhaustion uses a distinct error code, so this cannot loop.
 _,e=b.s.db.Exec(`UPDATE ai_jobs SET state='queued',attempts=0,next_at=0,error='',updated_at=?
 WHERE kind='proofread' AND template='' AND state='blocked' AND error='ai_proofread_alignment_invalid'
 AND EXISTS(SELECT 1 FROM record_library l WHERE l.device_id=ai_jobs.device_id AND l.record_id=ai_jobs.record_id AND l.cloud_deleted=0)
 AND EXISTS(SELECT 1 FROM ai_jobs a WHERE a.device_id=ai_jobs.device_id AND a.record_id=ai_jobs.record_id AND a.kind='asr' AND a.template='' AND a.state='done')
 AND EXISTS(SELECT 1 FROM ai_timed_segments t WHERE t.device_id=ai_jobs.device_id AND t.record_id=ai_jobs.record_id AND t.revision=1)`,time.Now().Unix())
 if e!=nil{return e}
 if e=b.s.backfillSummaryInputs();e!=nil{return e}
 if e=b.s.discoverSummaries();e!=nil{return e}
 // Only production text providers supporting explicit instructions can
 // generate titles. One distinct job per record, including old summaries.
 if _,ok:=b.ai.(instructionAI);!ok{return nil}
 _,e=b.s.db.Exec(`INSERT OR IGNORE INTO ai_jobs(device_id,record_id,kind,template)
 SELECT j.device_id,j.record_id,'title','' FROM ai_jobs j JOIN record_library l USING(device_id,record_id)
 WHERE j.kind='summary' AND j.template='general' AND j.state='done' AND l.cloud_deleted=0
 AND NOT EXISTS(SELECT 1 FROM library_operations o WHERE o.device_id=j.device_id AND o.record_id=j.record_id AND o.action='rename' AND o.state='applied')`)
 return e
}
func retryAt(attempts int)int64{
 if attempts>8{attempts=8};if attempts<0{attempts=0}
 return time.Now().Add(time.Duration(1<<attempts)*10*time.Second).Unix()
}
func (b *stageB) nextAsset(deleting bool)(assetWork,error){
 var w assetWork
 w.id.Protocol=1
 q:=`SELECT a.device_id,a.record_id,a.format,a.sha256,u.size,a.state,a.attempts FROM remote_assets a
 JOIN uploads u USING(device_id,record_id,format,sha256) JOIN record_library l USING(device_id,record_id)
 WHERE a.next_at<=? AND `
 if deleting{q+="l.cloud_deleted<>0 AND a.state<>'deleted'"}else{q+="l.cloud_deleted=0 AND a.state IN ('queued','retry','running')"}
 q+=" ORDER BY CASE a.format WHEN 'mp3' THEN 0 ELSE 1 END,a.next_at,a.device_id,a.record_id LIMIT 1"
 e:=b.s.db.QueryRow(q,time.Now().Unix()).Scan(&w.id.Device,&w.id.Record,&w.id.Format,&w.id.SHA,&w.id.Bytes,&w.state,&w.attempts)
 return w,e
}
func (b *stageB) asset(ctx context.Context,deleting bool)(bool,error){
 s:=b.s
 s.mu.Lock()
 w,e:=b.nextAsset(deleting)
 if e!=nil{s.mu.Unlock();if errors.Is(e,sql.ErrNoRows){return false,nil};return false,e}
 id:=w.id
 _,e=s.db.Exec("UPDATE remote_assets SET state='running',attempts=attempts+1 WHERE device_id=? AND record_id=? AND format=? AND sha256=?",id.Device,id.Record,id.Format,id.SHA)
 s.mu.Unlock()
 if e!=nil{return false,e}
 duration:=int64(0)
 if deleting{e=b.remote.remove(ctx,id)}else{duration=audioDuration(s.objectPath(id),id.Format);if id.Device==importNamespace{_ =s.db.QueryRow("SELECT duration_ms FROM manual_imports WHERE record_id=?",id.Record).Scan(&duration)};e=b.remote.persist(ctx,id,s.objectPath(id))}
 s.mu.Lock();defer s.mu.Unlock()
 state,next,msg,verified:="verified",int64(0),"",time.Now().Unix()
 if deleting{state="deleted";verified=0}
 if e!=nil{state="retry";next=retryAt(w.attempts+1);msg=e.Error();verified=0}
 // Adding a replica can overlap an in-flight primary PUT. The old primary
 // remains the home target; publish its durable copy before publishing verified.
 if state=="verified"&&s.phaseB!=nil&&s.phaseB!=b{
  if _,wasDual:=b.remote.(*dualStore);!wasDual{
   if d,isDual:=s.phaseB.remote.(*dualStore);isDual{if e=d.recordCopy(d.home.target,id,true);e!=nil{return true,e}}
  }
 }
 // A deletion may have been requested during the PUT. The worker will delete
 // this exact deterministic key next; never mark the local cleanup completed first.
 _,e=s.db.Exec("UPDATE remote_assets SET state=?,next_at=?,error=?,verified_at=? WHERE device_id=? AND record_id=? AND format=? AND sha256=?",state,next,msg,verified,id.Device,id.Record,id.Format,id.SHA)
 if e!=nil{return true,e}
 if !deleting&&state=="verified"{if _,e=s.db.Exec("INSERT OR REPLACE INTO audio_metadata VALUES(?,?,?,?,?)",id.Device,id.Record,id.Format,id.SHA,duration);e!=nil{return true,e}}
 if deleting&&state=="deleted"{return true,s.cleanupRecord(id.Device,id.Record)}
 return true,nil
}
func (b *stageB) nextAI()(aiWork,error){
 var w aiWork
 e:=b.s.db.QueryRow(`SELECT j.device_id,j.record_id,j.kind,j.template,j.attempts,j.error FROM ai_jobs j JOIN record_library l USING(device_id,record_id)
 WHERE l.cloud_deleted=0 AND j.state IN ('queued','retry','running') AND j.next_at<=? AND NOT (j.kind='asr' AND EXISTS(SELECT 1 FROM android_ingest i WHERE i.device_id=j.device_id AND i.record_id=j.record_id AND i.engine='local'))
 ORDER BY CASE j.kind WHEN 'asr' THEN 0 WHEN 'proofread' THEN 1 ELSE 2 END,j.next_at,j.device_id,j.record_id LIMIT 1`,time.Now().Unix()).Scan(&w.device,&w.record,&w.kind,&w.template,&w.attempts,&w.previousError)
 if e!=nil{return w,e}
 if w.kind=="asr"{
  w.id=uploadIdentity{Protocol:1,Device:w.device,Record:w.record}
  e=b.s.db.QueryRow("SELECT u.format,u.sha256,u.size FROM uploads u JOIN remote_assets a USING(device_id,record_id,format,sha256) WHERE u.device_id=? AND u.record_id=? AND u.receipt<>'' AND a.state='verified' ORDER BY u.format LIMIT 1",w.device,w.record).Scan(&w.id.Format,&w.id.SHA,&w.id.Bytes)
 }else if w.kind=="proofread"{
  e=b.s.db.QueryRow("SELECT result FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr' AND template='' AND state='done'",w.device,w.record).Scan(&w.source)
 }else if w.kind=="title"{
  e=b.s.db.QueryRow("SELECT result FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='summary' AND template='general' AND state='done'",w.device,w.record).Scan(&w.source)
 }else if w.kind=="summary"{
  in,err:=loadSummaryInput(b.s.db,w.device,w.record,w.template)
  if err!=nil{return w,err}
  v,err:=transcriptAt(b.s.db,w.device,w.record,in.TranscriptRevision)
  if err!=nil{return w,err}
  if hashHex([]byte(v.Text))!=in.SHA{return w,errors.New("summary source checksum mismatch")}
  w.source=v.Text;w.instruction=in.Instruction
  w.transcriptRevision=in.TranscriptRevision
  if summaryHasSourceEngine(w.instruction){w.summaryLines,e=summaryLines(b.s.db,w.device,w.record,in.TranscriptRevision,v.Text)}
 }else{return w,errors.New("unknown AI task kind")}
 return w,e
}
func(b *stageB) runAI(ctx context.Context)(bool,error){
 if b.ai==nil{return false,nil}
 s:=b.s
 s.mu.Lock()
 if s.phaseB!=nil&&s.phaseB!=b{s.mu.Unlock();return false,nil}
 if e:=s.dbWriteBudget();e!=nil{s.mu.Unlock();if isDiskPressure(e){return false,nil};return false,e}
 var paused int
 if e:=s.db.QueryRow("SELECT count(*) FROM ai_pause").Scan(&paused);e!=nil||paused!=0{s.mu.Unlock();return false,e}
 w,e:=b.nextAI()
 if e!=nil{s.mu.Unlock();if errors.Is(e,sql.ErrNoRows){return false,nil};return false,e}
 model:=b.chatModel
 if w.kind=="asr"{model,e=b.modelForASR(w);if e!=nil{s.mu.Unlock();return false,e}}else if _,ok:=b.ai.(*siliconClient);ok{
  if w.kind=="summary"&&b.summaryModel!=""{model=b.summaryModel}
  var pinned string
  if e=s.db.QueryRow("SELECT model FROM ai_jobs WHERE device_id=? AND record_id=? AND kind=? AND template=?",w.device,w.record,w.kind,w.template).Scan(&pinned);e!=nil{s.mu.Unlock();return false,e}
  if pinned!=""{model=pinned}
 }
 if w.kind=="proofread"||w.kind=="summary"{
  _,e=s.db.Exec("UPDATE ai_jobs SET state='running',attempts=attempts+1,model=?,updated_at=?,error='',next_at=0 WHERE device_id=? AND record_id=? AND kind=? AND template=?",model,time.Now().Unix(),w.device,w.record,w.kind,w.template)
 }else{
  _,e=s.db.Exec("UPDATE ai_jobs SET state='running',attempts=attempts+1,model=?,updated_at=? WHERE device_id=? AND record_id=? AND kind=? AND template=?",model,time.Now().Unix(),w.device,w.record,w.kind,w.template)
 }
 s.mu.Unlock()
 if e!=nil{return false,e}
 var result string
 var timed []pwaTranscriptSegment
 if w.kind=="asr"&&model==tencentModel{result,timed,e=b.transcribeTencent(ctx,w)}else if w.kind=="asr"{
  var path string
  var release func()
  path,release,e=b.audioForAI(ctx,w.id)
  if e==nil{
   task:=*b;task.asrModel=model
   if c,ok:=b.ai.(*siliconClient);ok{client:=*c;client.asrModel=model;task.ai=&client}
   if w.id.Device==importNamespace&&w.id.Format!="mp3"{result,e=task.transcribeImported(ctx,w,path)}else{result,e=task.transcribeRecording(ctx,w,path)};release()
  }
 }else{
  task:=*b;task.chatModel=model
  if c,ok:=b.ai.(*siliconClient);ok{client:=*c;client.chatModel=model;task.ai=&client}
  var raw string
  if w.kind=="proofread"{
   err:=s.db.QueryRow("SELECT segments FROM ai_timed_segments WHERE device_id=? AND record_id=? AND revision=1",w.device,w.record).Scan(&raw)
   if err==nil{var parts []pwaTranscriptSegment;if e=json.Unmarshal([]byte(raw),&parts);e==nil{result,timed,e=task.proofreadTimed(ctx,w,parts)}else{e=&providerError{"ai_text_input_invalid_or_too_large",true}}}else if errors.Is(err,sql.ErrNoRows){result,e=task.processText(ctx,w)}else{e=err}
  }else{result,e=task.processText(ctx,w)}
 }
 s.mu.Lock();defer s.mu.Unlock()
 // A newly committed proofreading batch resets the consecutive-failure
 // budget. Read the actual counter, not the stale pre-work snapshot.
 attempts:=w.attempts+1
 if w.kind=="proofread"||w.kind=="summary"{
  if err:=s.db.QueryRow("SELECT attempts FROM ai_jobs WHERE device_id=? AND record_id=? AND kind=? AND template=?",w.device,w.record,w.kind,w.template).Scan(&attempts);err!=nil{
   if errors.Is(err,sql.ErrNoRows){return true,nil};return true,err
  }
 }
 state,next,msg:="done",int64(0),""
 if e!=nil{
  state="retry";next=retryAt(attempts);msg=e.Error();result=""
  var limited *providerRetryAfter
  if (w.kind=="proofread"||w.kind=="summary")&&errors.As(e,&limited)&&limited.until>next{next=limited.until}
  var pe *providerError
  if errors.As(e,&pe)&&pe.permanent||attempts>=6{state="blocked";next=0}
  if msg=="ai_temporary_storage_pressure"{state="retry";next=time.Now().Add(30*time.Second).Unix()}
  if errors.Is(e,errASRPending){state="retry";next=time.Now().Add(15*time.Second).Unix();msg=""}
  if msg=="ai_empty_transcript"{state="no_speech";next=0;msg=""}
  if (w.kind=="proofread"||w.kind=="summary")&&ctx.Err()!=nil{state="retry";next=0;msg=""}
 }
 tx,e:=s.db.Begin();if e!=nil{return true,e};defer tx.Rollback()
 if msg=="ai_insufficient_balance"||msg=="ai_key_or_permission_invalid"{
  if _,e=tx.Exec("INSERT INTO ai_pause(id,reason) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET reason=excluded.reason",msg);e!=nil{return true,e}
 }
 // Never publish an AI response after the user deleted the recording.
 if msg=="ai_temporary_storage_pressure"||state=="retry"&&msg==""{
  if _,e=tx.Exec("UPDATE ai_jobs SET attempts=MAX(0,attempts-1) WHERE device_id=? AND record_id=? AND kind=? AND template=?",w.device,w.record,w.kind,w.template);e!=nil{return true,e}
 }
 _,e=tx.Exec(`UPDATE ai_jobs SET state=?,next_at=?,error=?,result=?,updated_at=?
 WHERE device_id=? AND record_id=? AND kind=? AND template=?
 AND EXISTS(SELECT 1 FROM record_library l WHERE l.device_id=ai_jobs.device_id AND l.record_id=ai_jobs.record_id AND l.cloud_deleted=0)`,state,next,msg,result,time.Now().Unix(),w.device,w.record,w.kind,w.template)
 if e!=nil{return true,e};if state=="done"&&len(timed)>0{raw,err:=json.Marshal(timed);if err!=nil{return true,err};rev:=1;if w.kind=="proofread"{rev=2};if _,e=tx.Exec(`INSERT OR REPLACE INTO ai_timed_segments SELECT ?,?,?,? WHERE EXISTS(SELECT 1 FROM record_library WHERE device_id=? AND record_id=? AND cloud_deleted=0)`,w.device,w.record,rev,string(raw),w.device,w.record);e!=nil{return true,e}};return true,tx.Commit()
}
func(b *stageB) step(ctx context.Context)(bool,error){
 if e:=b.s.finishCloudDeletes();e!=nil{return false,e}
 b.s.mu.Lock();e:=b.discover();b.s.mu.Unlock();if e!=nil{return false,e}
 if e=b.evictVerified();e!=nil{return false,e}
 if ok,e:=b.asset(ctx,true);ok||e!=nil{return ok,e}
 // ASR runs as soon as a verified MP3 exists, without waiting for WAV.
 if ok,e:=b.runAI(ctx);ok||e!=nil{return ok,e}
 return b.asset(ctx,false)
}
func(b *stageB) discoverLocked()error{
 b.s.mu.Lock();defer b.s.mu.Unlock();return b.discover()
}
func(b *stageB) storageStep(ctx context.Context)(bool,error){
 if ok,e:=b.recordingImageCleanup(ctx);ok||e!=nil{return ok,e}
 if e:=b.s.finishCloudDeletes();e!=nil{return false,e}
 if e:=b.discoverLocked();e!=nil{return false,e}
 if e:=b.evictVerified();e!=nil{return false,e}
 if ok,e:=b.asset(ctx,true);ok||e!=nil{return ok,e}
 if ok,e:=b.asset(ctx,false);ok||e!=nil{return ok,e}
 if ok,e:=b.originalNameStep(ctx);ok||e!=nil{return ok,e}
 return b.backfillDuration(ctx)
}
func(b *stageB) aiStep(ctx context.Context)(bool,error){
 if e:=b.discoverLocked();e!=nil{return false,e}
 if ok,e:=b.runAI(ctx);ok||e!=nil{return ok,e}
 return b.imageStep(ctx)
}
func(b *stageB) loop(ctx context.Context){
 // Independent workers let WAV storage continue while a long ASR or chat
 // request runs. The single store mutex serializes only state transitions.
 var wg sync.WaitGroup
 run:=func(step func(context.Context)(bool,error)){
  defer wg.Done()
  for ctx.Err()==nil{
   ok,e:=step(ctx)
   if ok&&e==nil{continue}
   select{case <-ctx.Done():return;case <-time.After(3*time.Second):}
  }
 }
 wg.Add(2);go run(b.storageStep);go run(b.aiStep);wg.Wait()
}

type processingRequest struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Action string `json:"action"`
 Kind string `json:"kind"`
 Template string `json:"template"`
}
func(a *api) processing(w http.ResponseWriter,r *http.Request){
 s:=a.s
 var req processingRequest
 mut:=r.Method=="POST"
 if r.Method!="GET"&&!mut{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 if mut{if readJSON(w,r,&req)!=nil{libraryFail(w,liberr(400,"invalid_json","Invalid JSON."));return}}else{req.Device=r.URL.Query().Get("device_id");req.Record=r.URL.Query().Get("record_id")}
 s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,mut){libraryFail(w,liberr(403,"admin_required","Login and CSRF required."));return}
 if !validHex(req.Device,16)||!validHex(req.Record,32){libraryFail(w,liberr(400,"invalid_identity","Invalid device or recording."));return}
 var deleted int64
 e:=s.db.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?",req.Device,req.Record).Scan(&deleted)
 if e!=nil{libraryFail(w,recordMissing(e));return}
 if deleted!=0{libraryFail(w,liberr(410,"cloud_deleted","Recording deleted."));return}
 if mut{
  if s.phaseB==nil||s.phaseB.ai==nil{libraryFail(w,liberr(409,"ai_not_configured","Configure SiliconFlow on the server first."));return}
  switch req.Action{
  case "retry":
   if req.Kind=="summary"{if !templateID(req.Template){libraryFail(w,liberr(400,"invalid_template","Unknown summary template."));return}}else if (req.Kind!="asr"&&req.Kind!="proofread")||req.Template!=""{libraryFail(w,liberr(400,"invalid_kind","Unknown task type."));return}
   if req.Kind=="asr"{
    var local int
    if e=s.db.QueryRow("SELECT count(*) FROM android_ingest WHERE device_id=? AND record_id=? AND engine='local'",req.Device,req.Record).Scan(&local);e!=nil{libraryFail(w,e);return}
    if local!=0{libraryFail(w,liberr(409,"local_asr_pinned","This recording uses device-local ASR."));return}
    if _,e=s.db.Exec(`DELETE FROM tencent_tasks WHERE device_id=? AND record_id=? AND task_id>0 AND EXISTS(SELECT 1 FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr' AND state='blocked' AND error='tencent_recognition_failed')`,req.Device,req.Record,req.Device,req.Record);e!=nil{libraryFail(w,e);return}
   }
   var res sql.Result
   res,e=s.db.Exec("UPDATE ai_jobs SET state='queued',attempts=0,next_at=0,error=CASE WHEN kind='summary' AND error IN ('ai_summary_output_invalid','ai_summary_recovery_retry','ai_response_invalid','ai_incomplete_response_check_model_context','ai_text_output_empty_or_too_large','ai_input_rejected_check_model_or_audio_limits','ai_text_input_too_large') THEN error ELSE '' END WHERE device_id=? AND record_id=? AND kind=? AND template=? AND state IN ('blocked','retry')",req.Device,req.Record,req.Kind,req.Template)
   if e==nil{n,er:=res.RowsAffected();if er!=nil{e=er}else if n!=1{e=liberr(409,"task_not_retryable","Only failed or blocked tasks can be retried.")}else{_,e=s.db.Exec("DELETE FROM ai_pause")}}
  case "summary":
   _,e=s.queueSummary(req.Device,req.Record,req.Template,0,false)
  default:e=liberr(400,"invalid_action","Unknown processing action.")
  }
  if e!=nil{libraryFail(w,e);return}
 }
 if e=s.backfillSummaryInputs();e!=nil{libraryFail(w,e);return}
 current,e:=currentTranscript(s.db,req.Device,req.Record)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 if errors.Is(e,sql.ErrNoRows){current=transcriptView{}}
 assets:=[]map[string]any{}
 rows,e:=s.db.Query("SELECT format,state,attempts,next_at,error,verified_at FROM remote_assets WHERE device_id=? AND record_id=? ORDER BY format",req.Device,req.Record)
 if e!=nil{libraryFail(w,e);return}
 for rows.Next(){
  var format,state,msg string;var attempts,next,verified int64
  if e=rows.Scan(&format,&state,&attempts,&next,&msg,&verified);e!=nil{break}
  assets=append(assets,map[string]any{"format":format,"state":state,"attempts":attempts,"next_at":next,"error":msg,"verified_at":verified})
 }
 if e==nil{e=rows.Err()};rows.Close()
 if e!=nil{libraryFail(w,e);return}
 jobs:=[]map[string]any{}
 rows,e=s.db.Query("SELECT kind,template,state,attempts,next_at,error,result,model,updated_at FROM ai_jobs WHERE device_id=? AND record_id=? ORDER BY kind,template",req.Device,req.Record)
 if e!=nil{libraryFail(w,e);return}
 for rows.Next(){
  var kind,template,state,msg,result,model string;var attempts,next,updated int64
  if e=rows.Scan(&kind,&template,&state,&attempts,&next,&msg,&result,&model,&updated);e!=nil{break}
  jobs=append(jobs,map[string]any{"kind":kind,"template":template,"state":state,"attempts":attempts,"next_at":next,"error":msg,"result":result,"model":model,"updated_at":updated})
 }
 if e==nil{e=rows.Err()};rows.Close()
 if e!=nil{libraryFail(w,e);return}
 for _,job:=range jobs{
  if job["kind"]=="proofread"{
   progress,err:=s.proofreadProgress(req.Device,req.Record,job["model"].(string),job["state"].(string))
   if err!=nil{libraryFail(w,err);return}
   if progress!=nil{job["progress"]=progress}
   continue
  }
  if job["kind"]!="summary"{continue}
  id:=job["template"].(string)
  in,err:=loadSummaryInput(s.db,req.Device,req.Record,id)
  if err!=nil{libraryFail(w,err);return}
  t,err:=getSummaryTemplate(s.db,id)
  if err!=nil&&!errors.Is(err,sql.ErrNoRows){libraryFail(w,err);return}
  job["generation"]=in.Generation;job["transcript_revision"]=in.TranscriptRevision;job["template_revision"]=in.TemplateRevision;job["template_name"]=in.Name
  if summaryHasSourceEngine(in.Instruction){
   job["summary_engine"]=2;if strings.HasPrefix(in.Instruction,summaryV3Prefix){job["summary_engine"]=3};if strings.HasPrefix(in.Instruction,summaryV4Prefix)||job["state"]!="done"{job["summary_engine"]=4}
   if strings.HasPrefix(in.Instruction,summaryV5Prefix){job["summary_engine"]=5}
   if job["state"]!="done"{var progress *proofreadProgress;var er error;if job["summary_engine"]==5{progress,er=s.summaryV5Progress(req.Device,req.Record,id,job["model"].(string),in)}else{progress,er=s.summaryV3Progress(req.Device,req.Record,id,job["model"].(string),job["state"].(string),in)};if er!=nil{libraryFail(w,er);return};job["progress"]=progress}
  }
  job["stale"]=current.Revision!=in.TranscriptRevision||err!=nil||t.Revision!=in.TemplateRevision
 }
 var pause string
 e=s.db.QueryRow("SELECT reason FROM ai_pause WHERE id=1").Scan(&pause)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){libraryFail(w,e);return}
 segments:=[]map[string]any{}
 rows,e=s.db.Query("SELECT ordinal,start_ms,end_ms,done,model FROM ai_segments WHERE device_id=? AND record_id=? ORDER BY ordinal",req.Device,req.Record)
 if e!=nil{libraryFail(w,e);return}
 for rows.Next(){var i,start,end int64;var done bool;var model string
  if e=rows.Scan(&i,&start,&end,&done,&model);e!=nil{break}
  segments=append(segments,map[string]any{"ordinal":i,"start_ms":start,"end_ms":end,"done":done,"model":model})
 }
 if e==nil{e=rows.Err()};rows.Close();if e!=nil{libraryFail(w,e);return}
 writeJSON(w,map[string]any{"transcript_revision":current.Revision,"transcript_source":current.Source,"segments":segments,"ai_paused_reason":pause,"assets":assets,"jobs":jobs,"storage_configured":s.phaseB!=nil,"ai_configured":s.phaseB!=nil&&s.phaseB.ai!=nil,"timestamps_supported":s.phaseB!=nil&&s.phaseB.tencent!=nil&&s.phaseB.asrModel==tencentModel,"templates":builtinTemplateIDs})
}

// Defer physical cleanup until all attempted remote object keys are deleted.
// No network call under the store mutex, no resurrection on restart.
func(s *store) remoteCleanupPending(device,record string)(bool,error){
 var n int
 e:=s.db.QueryRow("SELECT count(*) FROM remote_assets WHERE device_id=? AND record_id=? AND state<>'deleted'",device,record).Scan(&n)
 return n!=0,e
}
