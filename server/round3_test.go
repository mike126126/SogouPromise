package main

import (
 "context"
 "bytes"
 "io"
 "fmt"
 "net/http"
 "net/url"
 "os"
 "os/exec"
 "strings"
 "testing"
 "time"
)

func TestRound3SessionRenewalAndSearch(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 if e=adminFromStdinForFeedback(s);e!=nil{t.Fatal(e)}
 p:=openProductionTest(t,s);p.login(testPass)
 if _,e=s.db.Exec("UPDATE sessions SET expires=?",time.Now().Add(time.Hour).Unix());e!=nil{t.Fatal(e)}
 res,_:=p.request("GET","/v1/admin/session",nil,"",true,nil,200)
 cookies:=res.Cookies();if len(cookies)!=1||!cookies[0].HttpOnly||!cookies[0].Secure||cookies[0].Expires.Before(time.Now().Add(360*24*time.Hour)){t.Fatal("session not renewed safely")}
 d,r:=strings.Repeat("a",32),strings.Repeat("b",64);token:=p.pair(d)
 p.request("POST","/v3/sync/record",map[string]any{"device_id":d,"record_id":r,"record_type":1,"created":"2026-12-08 12:00:00"},token,false,nil,200)
 if _,e=s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,state,result) VALUES(?,?,'asr','done','独有测试词')",d,r);e!=nil{t.Fatal(e)}
 _,raw:=p.request("GET","/v1/admin/records?q="+url.QueryEscape("独有测试词"),nil,"",true,nil,200)
 if !strings.Contains(string(raw),r){t.Fatal("full text search missed ASR")}
 if _,e=s.db.Exec("UPDATE sessions SET expires=?",time.Now().Add(-time.Hour).Unix());e!=nil{t.Fatal(e)}
 p.request("GET","/v1/admin/session",nil,"",true,nil,401)
}
func TestRound3S3DeliveryRange(t *testing.T){
 called:=false
 d:=&dogeStore{region:"us-east-1",endpoint:"s3.example.com",physical:"test",prefix:"private",creds:dogeCredentials{Access:"test-access",Secret:"private-key"},client:&http.Client{Transport:feedbackRoundTrip(func(req *http.Request)(*http.Response,error){
  called=true
  if req.Header.Get("Range")!="bytes=0-0"||req.URL.Query().Get("X-Amz-Signature")==""||strings.Contains(req.URL.String(),"private-key"){t.Fatal("invalid signed range")}
  return &http.Response{StatusCode:206,ContentLength:1,Header:http.Header{"Content-Range":[]string{"bytes 0-0/123"}},Body:http.NoBody},nil
 })}}
 id:=uploadIdentity{1,strings.Repeat("a",32),strings.Repeat("b",64),"mp3",123,strings.Repeat("c",64)}
 u,e:=d.asrDirectURL(context.Background(),id);if e!=nil||!called||u==""{t.Fatal("signed route preflight",e)}
}
func TestRound3ImportProbeFormats(t *testing.T){
 if _,e:=exec.LookPath("ffmpeg");e!=nil{t.Skip("ffmpeg not installed")}
 for _,format:=range []string{"mp3","wav","m4a","aac","flac"}{
  t.Run(format,func(t *testing.T){path:=fmt.Sprintf("%s/test.%s",t.TempDir(),format)
   cmd:=exec.Command("ffmpeg","-nostdin","-v","error","-f","lavfi","-i","sine=frequency=440:duration=1","-y",path)
   if data,e:=cmd.CombinedOutput();e!=nil{t.Fatalf("fixture %v %s",e,data)}
   n,e:=probeImport(context.Background(),path,format);if e!=nil||n<900||n>1200{t.Fatalf("duration=%d err=%v",n,e)}
   if _,e=probeImport(context.Background(),path,"ogg");e==nil{t.Fatal("unsupported type accepted")}
  })
 }
}

func TestRound3Schema11Migration(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)}
 d,r,h:=strings.Repeat("a",32),strings.Repeat("b",64),strings.Repeat("c",64)
 _,e=s.db.Exec("INSERT INTO devices(id,token_hash,created) VALUES(?,?,1)",d,h);if e!=nil{t.Fatal(e)}
 _,e=s.db.Exec("INSERT INTO live_records VALUES(?,?,1,'2026-12-08')",d,r);if e!=nil{t.Fatal(e)}
 _,e=s.db.Exec("INSERT INTO record_library(device_id,record_id,name) VALUES(?,?,'原录音')",d,r);if e!=nil{t.Fatal(e)}
 _,e=s.db.Exec("INSERT INTO uploads VALUES(?,?,'mp3',?,1,1,'receipt')",d,r,h);if e!=nil{t.Fatal(e)}
 _,e=s.db.Exec("INSERT INTO remote_assets(device_id,record_id,format,sha256,state) VALUES(?,?,'mp3',?,'verified')",d,r,h);if e!=nil{t.Fatal(e)}
 _,e=s.db.Exec("INSERT INTO record_primary VALUES(?,?,'mp3')",d,r);if e!=nil{t.Fatal(e)}
 _,e=s.db.Exec("PRAGMA user_version=11");if e!=nil{t.Fatal(e)}
 s.close()
 s,e=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 if e=s.assertWAL();e!=nil{t.Fatal(e)}
 var receipt,state string
 e=s.db.QueryRow("SELECT u.receipt,a.state FROM uploads u JOIN remote_assets a USING(device_id,record_id,format,sha256) WHERE u.device_id=? AND u.record_id=?",d,r).Scan(&receipt,&state)
 if e!=nil||receipt!="receipt"||state!="verified"{t.Fatalf("old data lost: %v",e)}
 if _,e=s.db.Exec("INSERT INTO uploads VALUES(?,?,'flac',?,1,1,'import')",d,r,h);e!=nil{t.Fatal(e)}
 if _,e=s.db.Exec("INSERT INTO uploads VALUES(?,?,'ogg',?,1,1,'invalid')",d,r,h);e==nil{t.Fatal("OGG accepted")}
}

func TestRound3CloudImportNoDeviceAndIdempotent(t *testing.T){
 if _,e:=exec.LookPath("ffmpeg");e!=nil{t.Skip("ffmpeg not installed")}
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 if e=adminFromStdinForFeedback(s);e!=nil{t.Fatal(e)}
 d:=localBackend(s,strings.Repeat("a",64));d.reserve=0
 if e=d.probe(context.Background(),true,true);e!=nil{t.Fatal(e)}
 b:=&stageB{s:s,remote:d,ai:&testSegmentAI{},asrModel:"test",chatModel:"test"}
 s.phaseB=b
 p:=openProductionTest(t,s);p.login(testPass)
 rec:=strings.Repeat("d",64);name:="原始文件.flac"
 path:=dir+"/test.flac"
 cmd:=exec.Command("ffmpeg","-nostdin","-v","error","-f","lavfi","-i","sine=frequency=440:duration=1","-y",path)
 if raw,e:=cmd.CombinedOutput();e!=nil{t.Fatalf("fixture: %v %s",e,raw)}
 raw,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
 send:=func(body []byte,want int){
  req,e:=http.NewRequest("POST",p.ts.URL+"/v1/admin/import",bytes.NewReader(body));if e!=nil{t.Fatal(e)}
  req.AddCookie(p.cookie);req.Header.Set("Origin",p.ts.URL);req.Header.Set("X-CSRF-Token",p.csrf)
  req.Header.Set("Content-Type","application/octet-stream");req.Header.Set("X-Import-ID",rec);req.Header.Set("X-Import-Name",url.PathEscape(name))
  res,e:=p.ts.Client().Do(req);if e!=nil{t.Fatal(e)};defer res.Body.Close()
  data,_:=io.ReadAll(res.Body);if res.StatusCode!=want{t.Fatalf("import: %d %s",res.StatusCode,data)}
 }
 send(raw,200);send(raw,200)
 var count int
 if e=s.db.QueryRow("SELECT count(*) FROM manual_imports").Scan(&count);e!=nil||count!=1{t.Fatal("duplicate import",e,count)}
 if ok,e:=b.storageStep(context.Background());!ok||e!=nil{t.Fatal("storage step",ok,e)}
 id:=uploadIdentity{1,importNamespace,rec,"flac",int64(len(raw)),hashHex(raw)}
 if !d.verify(context.Background(),id){t.Fatal("original FLAC missing from main storage")}
 item,e:=s.getLibrary(importNamespace,rec);if e!=nil||item.Source!="import"||item.OriginalFilename!=name||item.CloudState!="complete"{t.Fatal("invalid imported library item",e,item)}
 if _,e=s.db.Exec("UPDATE record_library SET cloud_deleted=1 WHERE record_id=?",rec);e!=nil{t.Fatal(e)}
 send(raw,410)
}
