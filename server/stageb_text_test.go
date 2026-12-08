package main

import (
 "sync"
 "context"
 "database/sql"
 "errors"
 "encoding/json"
 "fmt"
 "os"
 "strings"
 "testing"
 "unicode/utf8"
)

func TestTextSplitLossless(t *testing.T){
 source:="第一句。第二句！\n"+strings.Repeat("汉字🙂AB",123)+"\n"+strings.Repeat("Z",2000)
 for _,limit:=range []int{4,7,29,100,601}{
  parts:=splitText(source,limit)
  if strings.Join(parts,"")!=source{t.Fatal("source changed during splitting")}
  for _,part:=range parts{if len(part)>limit||!utf8.ValidString(part)||part==""{t.Fatalf("invalid split limit=%d size=%d",limit,len(part))}}
 }
}

type longTextTestAI struct{
 mu sync.Mutex
 calls int
 failAt int
 mapCalls,reduceCalls,finalCalls,proofCalls int
 lastInstruction,lastSource string
}
func(f *longTextTestAI) transcribe(_ context.Context,_ string,_ int64)(string,error){return "unused",nil}
func(f *longTextTestAI) chat(_ context.Context,kind,template,source string)(string,error){return "",errors.New("legacy chat unexpectedly used")}
func(f *longTextTestAI) chatInstruction(_ context.Context,instruction,source string)(string,error){
 f.mu.Lock();defer f.mu.Unlock()
 f.calls++;f.lastInstruction=instruction;f.lastSource=source
 if (!strings.HasPrefix(instruction,summaryV2Rules)&&!strings.HasPrefix(instruction,summaryV3Rules)&&!strings.HasPrefix(instruction,summaryV5Rules)&&!strings.HasPrefix(instruction,summaryV5ContextPrompt)&&len(source)>textChunkBytes)||!utf8.ValidString(source){return "",errors.New("unbounded or invalid chunk")}
 if f.calls==f.failAt{return "",&providerError{"ai_insufficient_balance",true}}
 switch{
 case strings.HasPrefix(instruction,summaryV5ContextPrompt):return `{"scene":"unknown","anchors":[]}`,nil
 case strings.HasPrefix(instruction,summaryV5Rules)||strings.HasPrefix(instruction,summaryV3Rules):
  profile:="已整理";if strings.Contains(instruction,"观点甲"){profile="观点甲"}else if strings.Contains(instruction,"观点乙"){profile="观点乙"}
  return mockSummaryV3(instruction,source,profile)
 case strings.HasPrefix(instruction,summaryV2Rules):
  rows,err:=decodeSummaryTestInput(source)
  if err!=nil||len(rows)==0{return "",errors.New("invalid v2 input")}
  if strings.Contains(instruction,summaryV2Modules[2].prompt)||strings.Contains(instruction,summaryV2Modules[3].prompt){return "[]",nil}
  profile:="已整理";if strings.Contains(instruction,"观点甲"){profile="观点甲"}else if strings.Contains(instruction,"观点乙"){profile="观点乙"}
  raw,e:=json.Marshal([]summaryItem{{ID:rows[0].ID,Title:profile,Text:rows[0].Text}});return string(raw),e
 case instruction==proofreadPrompt:
  f.proofCalls++;return source,nil
 case strings.HasPrefix(instruction,evidencePrompt):
  f.mapCalls++;return fmt.Sprintf("证据%d：",f.mapCalls)+strings.Repeat("事实",310),nil
 case strings.HasPrefix(instruction,reducePrompt):
  f.reduceCalls++;return "汇总证据："+strings.Repeat("事实",305),nil
 case strings.HasPrefix(instruction,finalPrompt):
  f.finalCalls++;return "最终总结："+instruction[len(finalPrompt):],nil
 default:return "",errors.New("unknown instruction")
 }
}
func setupTextFixture(t *testing.T)(*store,*productionTest,*stageB,*longTextTestAI,string,string,string){
 t.Helper()
 dir:=t.TempDir()
 if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)}
 p:=openProductionTest(t,s);p.login(testPass)
 dev,rec:=strings.Repeat("5",32),strings.Repeat("a",64)
 token:=p.pair(dev)
 p.request("POST","/v3/sync/record",liveMetadata{dev,rec,7,"2026-12-07 12:00"},token,false,nil,200)
 ai:=&longTextTestAI{}
 b:=&stageB{s:s,remote:&fakeStageBRemote{},ai:ai,asrModel:"asr",chatModel:"chat"}
 s.phaseB=b
 return s,p,b,ai,dev,rec,token
}
func putCompletedASR(t *testing.T,s *store,d,r,raw string){
 t.Helper()
 if _,e:=s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,state,result,model,updated_at) VALUES(?,?,'asr','done',?,'asr',1)",d,r,raw);e!=nil{t.Fatal(e)}
}
func TestStageBLongTextResumeAndSummaryReduce(t *testing.T){
 s,p,b,ai,d,r,_:=setupTextFixture(t);defer s.close()
 raw:=strings.Repeat("会议讨论了具体的项目事实与执行事项。",3600)
 if len(raw)<=180000{t.Fatal("fixture is not longer than old limit")}
 putCompletedASR(t,s,d,r,raw)
 ai.failAt=2
 step:=func(){t.Helper();ok,e:=b.aiStep(context.Background());if !ok||e!=nil{t.Fatalf("AI step: %v %v",ok,e)}}
 step()
 var count int
 if e:=s.db.QueryRow("SELECT count(*) FROM ai_text_steps WHERE kind='proofread'").Scan(&count);e!=nil||count!=1{t.Fatalf("checkpoint not saved: %d %v",count,e)}
 var state string
 if e:=s.db.QueryRow("SELECT state FROM ai_jobs WHERE kind='proofread'").Scan(&state);e!=nil||state!="blocked"{t.Fatalf("quota not blocked: %s %v",state,e)}
 // Recreate the worker and preserve SQLite checkpoints. No external calls
 // are made for completed segments.
 b=&stageB{s:s,remote:b.remote,ai:ai,asrModel:"asr",chatModel:"chat"};s.phaseB=b
 processing:="/v1/admin/records/processing"
 p.request("POST",processing,processingRequest{d,r,"retry","proofread",""},"",true,nil,200)
 step()
 parts:=splitText(raw,textChunkBytes)
 if ai.proofCalls!=len(parts)||ai.calls!=len(parts)+1{t.Fatalf("proofread duplicated successful call: %d / %d",ai.proofCalls,ai.calls)}
 var result string
 if e:=s.db.QueryRow("SELECT result,state FROM ai_jobs WHERE kind='proofread'").Scan(&result,&state);e!=nil||state!="done"||result!=strings.Join(parts,"\n\n"){t.Fatal("long proofread result missing or truncated")}
 // Simulate a pre-upgrade queued job. Legacy plan must resume unchanged.
 if e:=b.discoverLocked();e!=nil{t.Fatal(e)}
 if _,e:=s.db.Exec("UPDATE summary_inputs SET instruction=?,template_revision=1 WHERE template='general'",summaryTemplates["general"]);e!=nil{t.Fatal(e)}
 ai.failAt=ai.calls+2
 step() // legacy automatic general summary, fails after saving first map checkpoint
 if e:=s.db.QueryRow("SELECT state FROM ai_jobs WHERE kind='summary' AND template='general'").Scan(&state);e!=nil||state!="blocked"{t.Fatal("summary interruption not blocked")}
 if e:=s.db.QueryRow("SELECT count(*) FROM ai_text_steps WHERE kind='summary' AND phase='map'").Scan(&count);e!=nil||count!=1{t.Fatal("summary map checkpoint missing")}
 p.request("POST",processing,processingRequest{d,r,"retry","summary","general"},"",true,nil,200)
 step()
 if ai.mapCalls!=len(splitText(result,textChunkBytes))||ai.reduceCalls<1||ai.finalCalls!=1{t.Fatalf("summary did not map/reduce/resume: %d %d %d",ai.mapCalls,ai.reduceCalls,ai.finalCalls)}
 if e:=s.db.QueryRow("SELECT result,state FROM ai_jobs WHERE kind='summary' AND template='general'").Scan(&result,&state);e!=nil||state!="done"||!strings.Contains(result,summaryTemplates["general"]){t.Fatal("final summary missing")}
 // Deletion also deletes all intermediate checkpoints and summary snapshots.
 v:=p.record(d,r)
 p.request("POST","/v1/admin/records/action",libraryAction{Device:d,Record:r,Request:strings.Repeat("f",32),Action:"delete_cloud",Revision:v.Revision},"",true,nil,200)
 for _,table:=range []string{"ai_text_steps","summary_inputs","ai_jobs"}{
  if e:=s.db.QueryRow("SELECT count(*) FROM "+table).Scan(&count);e!=nil||count!=0{t.Fatalf("%s retained after deletion",table)}
 }
}

func getJob(t *testing.T,p *productionTest,d,r,id string)map[string]any{
 t.Helper()
 _,raw:=p.request("GET","/v1/admin/records/processing?device_id="+d+"&record_id="+r,nil,"",true,nil,200)
 result:=decodeStageA[struct{Jobs []map[string]any}](t,raw)
 for _,j:=range result.Jobs{if j["kind"]=="summary"&&j["template"]==id{return j}}
 t.Fatalf("summary missing: %s",id);return nil
}
func TestTranscriptRevisionAndCustomTemplateSnapshots(t *testing.T){
 s,p,b,ai,d,r,token:=setupTextFixture(t);defer s.close()
 putCompletedASR(t,s,d,r,"原始转写")
 path:="/v1/admin/records/transcript"
 query:=path+"?device_id="+d+"&record_id="+r
 p.request("GET",query,nil,token,false,nil,403)
 _,raw:=p.request("GET",query,nil,"",true,nil,200)
 v:=decodeStageA[transcriptView](t,raw)
 if v.Revision!=1||v.Source!="asr"{t.Fatal("raw transcript revision not available")}
 // Manual editing is available even before proofreading succeeds; the
 // later automatic proofread cannot overwrite manual edits.
 edit:=transcriptEditRequest{d,r,1,"第一次人工修改。",nil}
 p.request("POST",path,edit,"",true,map[string]string{"X-CSRF-Token":"bad"},403)
 _,raw=p.request("POST",path,edit,"",true,nil,200)
 v=decodeStageA[transcriptView](t,raw)
 if v.Revision!=3||v.Source!="manual"{t.Fatal("manual revision not assigned")}
 p.request("POST",path,edit,"",true,nil,409)
 ok,e:=b.aiStep(context.Background());if !ok||e!=nil{t.Fatalf("proofread step: %v %v",ok,e)}
 _,raw=p.request("GET",query,nil,"",true,nil,200)
 if got:=decodeStageA[transcriptView](t,raw);got!=v{t.Fatal("AI proofreading overwrote manual text")}
 // Custom templates use a server-generated stable ID and version CAS.
 tp:="/v1/admin/summary-templates"
 p.request("GET",tp,nil,"",false,nil,403)
 p.request("POST",tp,templateRequest{Action:"update",ID:"general",Name:"Bad",Instruction:"Bad",Expected:1},"",true,nil,400)
 _,raw=p.request("POST",tp,templateRequest{Action:"create",Name:"自定义访谈",Instruction:"提取观点甲。"},"",true,nil,200)
 tmpl:=decodeStageA[summaryTemplateView](t,raw)
 if !strings.HasPrefix(tmpl.ID,"custom-")||tmpl.Revision!=1||tmpl.Builtin{t.Fatal("custom template not created")}
 gen:="/v1/admin/records/summary"
 _,raw=p.request("POST",gen,regenerateRequest{d,r,tmpl.ID,0},"",true,nil,200)
 snapshot:=decodeStageA[summaryInput](t,raw)
 if snapshot.Generation!=1||snapshot.TranscriptRevision!=3||snapshot.TemplateRevision!=1{t.Fatalf("snapshot wrong: %+v",snapshot)}
 // The duplicate creation and stale regeneration must not make another job.
 p.request("POST",gen,regenerateRequest{d,r,tmpl.ID,0},"",true,nil,409)
 processing:="/v1/admin/records/processing"
 p.request("POST",processing,processingRequest{d,r,"summary","",tmpl.ID},"",true,nil,200)
 // Edit both inputs after queuing but before execution.
 edit.Expected=3;edit.Text="第二次人工修改。"
 _,raw=p.request("POST",path,edit,"",true,nil,200)
 v=decodeStageA[transcriptView](t,raw)
 if v.Revision!=4{t.Fatal("manual revision increment wrong")}
 p.request("POST",path,edit,"",true,nil,409)
 same:=edit;same.Expected=4
 _,raw=p.request("POST",path,same,"",true,nil,200)
 if decodeStageA[transcriptView](t,raw).Revision!=4{t.Fatal("identical save increments revision")}
 change:=templateRequest{Action:"update",ID:tmpl.ID,Name:"新版访谈",Instruction:"提取观点乙。",Expected:1}
 p.request("POST",tp,change,"",true,nil,200)
 p.request("POST",tp,change,"",true,nil,409)
 // Existing custom job must use its original transcript and template.
 // Automatic general job may be ordered before it; run both.
 for i:=0;i<2;i++{ok,e=b.aiStep(context.Background());if !ok||e!=nil{t.Fatalf("summary step: %v %v",ok,e)}}
 job:=getJob(t,p,d,r,tmpl.ID)
 if job["state"]!="done"||job["stale"]!=true||job["transcript_revision"]!=float64(3)||job["template_revision"]!=float64(1)||!strings.Contains(job["result"].(string),"观点甲"){t.Fatalf("queued snapshot lost: %+v",job)}
 var orig string
 if e=s.db.QueryRow("SELECT result FROM ai_jobs WHERE kind='asr'").Scan(&orig);e!=nil||orig!="原始转写"{t.Fatal("original transcript changed")}
 calls:=ai.calls
 // Regeneration is explicit, revision-checked and clears only this job.
 p.request("POST",gen,regenerateRequest{d,r,tmpl.ID,1},"",true,nil,200)
 p.request("POST",gen,regenerateRequest{d,r,tmpl.ID,1},"",true,nil,409)
 ok,e=b.aiStep(context.Background());if !ok||e!=nil||ai.calls!=calls+1{t.Fatalf("regeneration: %v %v %d",ok,e,ai.calls-calls)}
 job=getJob(t,p,d,r,tmpl.ID)
 if job["stale"]!=false||job["generation"]!=float64(2)||job["transcript_revision"]!=float64(4)||job["template_revision"]!=float64(2)||!strings.Contains(job["result"].(string),"观点乙")||!strings.Contains(ai.lastSource,"第二次人工修改。"){t.Fatalf("regeneration did not use latest inputs: %+v",job)}
 // Delete a template, retain historical summary, disallow new generations.
 p.request("POST",tp,templateRequest{Action:"delete",ID:tmpl.ID,Expected:2},"",true,nil,200)
 if job=getJob(t,p,d,r,tmpl.ID);job["stale"]!=true||job["state"]!="done"{t.Fatal("deleting template removed generated summary")}
 p.request("POST",gen,regenerateRequest{d,r,tmpl.ID,2},"",true,nil,404)
 // All manual revisions persist and are deleted with the recording.
 var count int
 if e=s.db.QueryRow("SELECT count(*) FROM transcript_edits").Scan(&count);e!=nil||count!=2{t.Fatalf("manual history count %d %v",count,e)}
 rec:=p.record(d,r)
 p.request("POST","/v1/admin/records/action",libraryAction{Device:d,Record:r,Request:strings.Repeat("b",32),Action:"delete_cloud",Revision:rec.Revision},"",true,nil,200)
 p.request("GET",query,nil,"",true,nil,410)
 if e=s.db.QueryRow("SELECT count(*) FROM transcript_edits").Scan(&count);e!=nil||count!=0{t.Fatal("manual edits retained")}
 if _,e=loadSummaryInput(s.db,d,r,tmpl.ID);!errors.Is(e,sql.ErrNoRows){t.Fatal("summary snapshot retained")}
}

func TestStageBExistingSummaryBackfill(t *testing.T){
 s,_,_,_,d,r,_:=setupTextFixture(t);defer s.close()
 putCompletedASR(t,s,d,r,"raw")
 if _,e:=s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,state,result) VALUES(?,?,'proofread','done','corrected')",d,r);e!=nil{t.Fatal(e)}
 if _,e:=s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,template,state,result) VALUES(?,?,'summary','meeting','done','old summary')",d,r);e!=nil{t.Fatal(e)}
 if e:=s.backfillSummaryInputs();e!=nil{t.Fatal(e)}
 in,e:=loadSummaryInput(s.db,d,r,"meeting")
 if e!=nil||in.Generation!=1||in.TranscriptRevision!=2||in.SHA!=hashHex([]byte("corrected")){t.Fatalf("legacy snapshot: %+v %v",in,e)}
}
