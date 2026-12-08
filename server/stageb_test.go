package main

import (
 "context"
 "errors"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
)

type fakeStageBRemote struct{ calls []string; fail bool }
func(f *fakeStageBRemote) persist(_ context.Context,id uploadIdentity,path string)error{
 f.calls=append(f.calls,"put:"+id.Format)
 if f.fail{return errors.New("test_remote_unavailable")}
 if !verifyObject(path,id.Bytes,id.SHA){return errors.New("bad test digest")}
 return nil
}
func(f *fakeStageBRemote) remove(_ context.Context,id uploadIdentity)error{
 f.calls=append(f.calls,"delete:"+id.Format)
 if f.fail{return errors.New("test_remote_unavailable")}
 return nil
}
type fakeStageBAI struct{ calls []string; quota bool }
func(f *fakeStageBAI) transcribe(_ context.Context,_ string,_ int64)(string,error){
 f.calls=append(f.calls,"asr")
 if f.quota{return "",&providerError{"ai_insufficient_balance",true}}
 return "原始转写",nil
}
func(f *fakeStageBAI) chat(_ context.Context,kind,template,source string)(string,error){
 f.calls=append(f.calls,kind+":"+template)
 if source==""{return "",errors.New("missing source")}
 return "处理结果 "+kind+" "+template,nil
}
func TestStageBQueues(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 p:=openProductionTest(t,s);p.login(testPass)
 dev,rec:=strings.Repeat("1",32),strings.Repeat("b",64)
 token:=p.pair(dev)
 p.request("POST","/v3/sync/record",liveMetadata{dev,rec,1,"2026-12-07 11:00"},token,false,nil,200)
 audio:=[]byte("test-mp3");wave:=[]byte("test-wav")
 mp3:=uploadIdentity{1,dev,rec,"mp3",int64(len(audio)),hashHex(audio)}
 wav:=uploadIdentity{1,dev,rec,"wav",int64(len(wave)),hashHex(wave)}
 p.upload(mp3,token,audio);p.upload(wav,token,wave)
 remote,ai:=&fakeStageBRemote{},&fakeStageBAI{quota:true}
 b:=&stageB{s:s,remote:remote,ai:ai,asrModel:"fake-asr",chatModel:"fake-chat"};s.phaseB=b
 step:=func(){t.Helper();ok,e:=b.step(context.Background());if e!=nil||!ok{t.Fatalf("work not done: %v %v",ok,e)}}
 step()
 if len(remote.calls)!=1||remote.calls[0]!="put:mp3"{t.Fatalf("MP3 not first: %v",remote.calls)}
 step()
 var state,reason string
 if e=s.db.QueryRow("SELECT state,error FROM ai_jobs WHERE kind='asr'").Scan(&state,&reason);e!=nil||state!="blocked"||reason!="ai_insufficient_balance"{t.Fatalf("quota not blocked: %s %s %v",state,reason,e)}
 step() // WAV is independent of blocked AI.
 if len(remote.calls)!=2||remote.calls[1]!="put:wav"{t.Fatal("WAV not independent")}
 if ok,e:=b.step(context.Background());ok||e!=nil{t.Fatalf("blocked task retried: %v %v",ok,e)}
 processing:="/v1/admin/records/processing"
 query:=processing+"?device_id="+dev+"&record_id="+rec
 p.request("GET",query,nil,"",false,nil,403)
 p.request("GET",query,nil,"",true,nil,200)
 ai.quota=false
 p.request("POST",processing,processingRequest{dev,rec,"retry","asr",""},"",true,nil,200)
 // Simulate an interrupted running task, persisted before provider response.
 if _,e=s.db.Exec("UPDATE ai_jobs SET state='running' WHERE kind='asr'");e!=nil{t.Fatal(e)}
 step();step();step()
 var count int
 if e=s.db.QueryRow("SELECT count(*) FROM ai_jobs WHERE state='done'").Scan(&count);e!=nil||count!=3{t.Fatalf("ASR/proof/summary not complete: %d %v",count,e)}
 p.request("POST",processing,processingRequest{dev,rec,"summary","","meeting"},"",true,nil,200)
 step()
 p.request("POST",processing,processingRequest{dev,rec,"summary","","meeting"},"",true,nil,200)
 if ok,e:=b.step(context.Background());ok||e!=nil{t.Fatalf("duplicate summary reran: %v %v",ok,e)}
 v:=p.record(dev,rec)
 p.request("POST","/v1/admin/records/action",libraryAction{Device:dev,Record:rec,Request:strings.Repeat("d",32),Action:"delete_cloud",Revision:v.Revision},"",true,nil,200)
 if !p.record(dev,rec).CleanupPending{t.Fatal("cleanup completed before remote deletion")}
 if _,e=os.Stat(s.objectPath(mp3));e!=nil{t.Fatal("local staging removed too early")}
 remote.fail=true;step()
 if !p.record(dev,rec).CleanupPending{t.Fatal("remote error lost cleanup state")}
 remote.fail=false
 if _,e=s.db.Exec("UPDATE remote_assets SET next_at=0");e!=nil{t.Fatal(e)}
 step();step()
 if v=p.record(dev,rec);v.CleanupPending||v.CloudState!="deleted"{t.Fatalf("cleanup pending: %+v",v)}
 if e=s.db.QueryRow("SELECT count(*) FROM ai_jobs").Scan(&count);e!=nil||count!=0{t.Fatal("deleted AI results retained")}
 if _,e=os.Stat(s.objectPath(mp3));!os.IsNotExist(e){t.Fatal("local object not removed")}
 p.request("GET",query,nil,"",true,nil,410)
}
func TestSiliconFlowMultipartAndQuota(t *testing.T){
 data:=[]byte("fake MP3 content")
 path:=t.TempDir()+"/audio.mp3";if e:=os.WriteFile(path,data,0600);e!=nil{t.Fatal(e)}
 quota:=false
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer test-key"{t.Error("missing auth")}
  if quota{w.WriteHeader(402);return}
  if r.URL.Path!="/audio/transcriptions"{t.Error("wrong route")}
  if e:=r.ParseMultipartForm(1<<20);e!=nil{t.Error(e);w.WriteHeader(400);return};defer r.MultipartForm.RemoveAll()
  if r.FormValue("model")!="FunAudioLLM/SenseVoiceSmall"{t.Error("wrong model")}
  f,_,e:=r.FormFile("file");if e!=nil{t.Error(e);w.WriteHeader(400);return};defer f.Close()
  raw,e:=io.ReadAll(f);if e!=nil||string(raw)!=string(data){t.Error("wrong audio payload")}
  w.Header().Set("Content-Type","application/json");_,_=io.WriteString(w,"{\"text\":\"转写\"}")
 }));defer srv.Close()
 c:=&siliconClient{key:"test-key",asrModel:"FunAudioLLM/SenseVoiceSmall",chatModel:"fake-chat",http:srv.Client(),base:srv.URL}
 out,e:=c.transcribe(context.Background(),path,int64(len(data)));if e!=nil||out!="转写"{t.Fatalf("transcribe: %s %v",out,e)}
 quota=true
 _,e=c.transcribe(context.Background(),path,int64(len(data)))
 var pe *providerError
 if !errors.As(e,&pe)||!pe.permanent||pe.code!="ai_insufficient_balance"{t.Fatalf("quota: %v",e)}
 _,e=c.transcribe(context.Background(),path,50_000_001)
 if !errors.As(e,&pe)||pe.code!="ai_audio_exceeds_50mb_limit"{t.Fatalf("limit: %v",e)}
}
