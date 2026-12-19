package main

import (
 "context"
 "os"
 "strings"
 "testing"
)

func TestAndroidLocalIngestNoPaidASR(t *testing.T){
 for _,format:=range []string{"wav","mp3"}{t.Run(format,func(t *testing.T){testAndroidLocalIngestNoPaidASR(t,format)})}
}
func testAndroidLocalIngestNoPaidASR(t *testing.T,format string){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)}
 defer func(){if s!=nil{s.close()}}()
 p:=openProductionTest(t,s);p.login(testPass)
 dev,other,rec:=strings.Repeat("1",32),strings.Repeat("2",32),strings.Repeat("c",64)
 token,otherToken:=p.pair(dev),p.pair(other)
 p.request("POST","/v2/device/identity",deviceIdentityRequest{dev,"E2"},token,false,nil,200)
 audio:=[]byte("test-only audio payload")
 id:=uploadIdentity{1,dev,rec,format,int64(len(audio)),hashHex(audio)}
 meta:=androidRecordRequest{liveMetadata{dev,rec,1,"2026-12-15 12:00:00"},"本地转写测试","local",id.Format,id.Bytes,id.SHA}
 p.request("POST","/v3/sync/record",meta.liveMetadata,token,false,nil,409)
 p.request("POST","/v3/android/record",meta,otherToken,false,nil,401)
 p.request("POST","/v1/uploads/status",id,token,false,nil,409)
 p.request("POST","/v3/android/record",meta,token,false,nil,200)
 p.request("POST","/v3/android/record",meta,token,false,nil,200)
 conflict:=meta;conflict.Engine="cloud"
 p.request("POST","/v3/android/record",conflict,token,false,nil,409)
 wrong:=id;wrong.SHA=strings.Repeat("d",64)
 p.request("POST","/v1/uploads/status",wrong,token,false,nil,409)
 transcript:=androidTranscriptRequest{Device:dev,Record:rec,AudioSHA:id.SHA,Text:"这是一条本地转写测试。"}
 headers:=map[string]string{"X-E1-Device":dev}
 p.request("POST","/v3/android/transcript",transcript,otherToken,false,headers,401)
 p.request("POST","/v3/android/transcript",transcript,token,false,headers,409)
 p.upload(id,token,audio)
 remote,ai:=&fakeStageBRemote{},&fakeStageBAI{}
 b:=&stageB{s:s,remote:remote,ai:ai,asrModel:"fake-asr",chatModel:"fake-chat"};s.phaseB=b
 if ok,e:=b.step(context.Background());e!=nil||!ok{t.Fatal("remote audio copy",ok,e)}
 if ok,e:=b.step(context.Background());e!=nil||ok||len(ai.calls)!=0{t.Fatal("local reservation triggered AI before transcript",ok,e,ai.calls)}
 var state,model string;var attempts int
 if e=s.db.QueryRow("SELECT state,model,attempts FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr'",dev,rec).Scan(&state,&model,&attempts);e!=nil||state!="waiting_local"||model!="sogou-local"||attempts!=0{t.Fatal(state,model,attempts,e)}
 // Persist across a real database reopen, not merely an in-memory retry.
 p.ts.Close();s.close();s=nil
 s,e=openStore(dir);if e!=nil{t.Fatal(e)}
 p=openProductionTest(t,s);p.login(testPass)
 remote,ai=&fakeStageBRemote{},&fakeStageBAI{}
 b=&stageB{s:s,remote:remote,ai:ai,asrModel:"fake-asr",chatModel:"fake-chat"};s.phaseB=b
 if ok,e:=b.step(context.Background());e!=nil||ok||len(ai.calls)!=0{t.Fatal("restart caused cloud ASR",ok,e)}
 p.request("POST","/v3/android/transcript",transcript,token,false,headers,200)
 p.request("POST","/v3/android/transcript",transcript,token,false,headers,200)
 changed:=transcript;changed.Text="different text"
 p.request("POST","/v3/android/transcript",changed,token,false,headers,409)
 if e=s.db.QueryRow("SELECT state,model,attempts FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr'",dev,rec).Scan(&state,&model,&attempts);e!=nil||state!="done"||model!="sogou-local"||attempts!=0{t.Fatal(state,model,attempts,e)}
 v,e:=currentTranscript(s.db,dev,rec);if e!=nil||v.Text!=transcript.Text{t.Fatal(v,e)}
 for i:=0;i<2;i++{if ok,e:=b.step(context.Background());e!=nil||!ok{t.Fatal("AI downstream",ok,e)}}
 if len(ai.calls)!=2||ai.calls[0]!="proofread:"||ai.calls[1]!="summary:general"{t.Fatal("unexpected AI calls",ai.calls)}
 p.request("POST","/v1/admin/records/processing",processingRequest{dev,rec,"retry","asr",""},"",true,nil,409)
 // The same record receives the missing original without resetting ASR.
 otherFormat:="mp3";if format=="mp3"{otherFormat="wav"}
 companion:=uploadIdentity{1,dev,rec,otherFormat,int64(len(audio)),hashHex(audio)}
 p.request("POST","/v1/uploads/status",companion,token,false,nil,409)
 if format=="mp3"{p.request("POST","/v3/android/companion",companion,token,false,nil,409)}
 if _,e=s.db.Exec("INSERT INTO sync_settings(id,backup_original) VALUES(1,1) ON CONFLICT(id) DO UPDATE SET backup_original=1");e!=nil{t.Fatal(e)}
 p.request("POST","/v3/android/companion",companion,otherToken,false,nil,401)
 p.request("POST","/v3/android/companion",companion,token,false,nil,200)
 p.request("POST","/v3/android/companion",companion,token,false,nil,200)
 p.upload(companion,token,audio)
 if e=s.db.QueryRow("SELECT state,model,attempts FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr'",dev,rec).Scan(&state,&model,&attempts);e!=nil||state!="done"||model!="sogou-local"{t.Fatal(state,model,e)}
 var count int;if e=s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=?",dev,rec).Scan(&count);e!=nil||count!=2{t.Fatal(count,e)}
 if ok,e:=b.step(context.Background());e!=nil||!ok{t.Fatal("companion remote copy",ok,e)}
 // Explicit cloud mode is distinct, and cannot submit a local result.
 cloud:=meta;cloud.Record=strings.Repeat("a",64);cloud.Engine="cloud"
 p.request("POST","/v3/android/record",cloud,token,false,nil,200)
 cloudID:=id;cloudID.Record=cloud.Record;p.upload(cloudID,token,audio)
 cloudText:=transcript;cloudText.Record=cloud.Record
 p.request("POST","/v3/android/transcript",cloudText,token,false,headers,409)
 if ok,e:=b.step(context.Background());e!=nil||!ok{t.Fatal("cloud audio copy",ok,e)}
 if e=b.discover();e!=nil{t.Fatal(e)}
 if e=s.db.QueryRow("SELECT state FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr'",dev,cloud.Record).Scan(&state);e!=nil||state!="queued"{t.Fatal("cloud route not queued",state,e)}
 // Deletion stays authoritative even on exact retries.
 row:=p.record(dev,rec)
 p.request("POST","/v1/admin/records/action",libraryAction{Device:dev,Record:rec,Request:strings.Repeat("e",32),Action:"delete_cloud",Revision:row.Revision},"",true,nil,200)
 p.request("POST","/v3/android/companion",companion,token,false,nil,410)
 p.request("POST","/v3/android/record",meta,token,false,nil,410)
 p.request("POST","/v3/android/transcript",transcript,token,false,headers,410)
}
