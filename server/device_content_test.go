package main
import("os";"strings";"testing")
func TestDeviceContentScopeAndRaw(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 p:=openProductionTest(t,s);p.login(testPass)
 d,o,r:=strings.Repeat("1",32),strings.Repeat("2",32),strings.Repeat("c",64)
 tok,other:=p.pair(d),p.pair(o)
 p.request("POST","/v3/sync/record",liveMetadata{d,r,1,"2026-12-19 12:00"},tok,false,nil,200)
 if _,e=s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,template,state,result) VALUES(?,?,'asr','','done','原始文字'),(?,?,'proofread','','done','校对文字'),(?,?,'summary','general','done',?)",d,r,d,r,d,r,"# 智能总结\n\n## 主题\n内容概览\n# 章节概要\n其他");e!=nil{t.Fatal(e)}
 // Old existing summary without summary_inputs must not prevent reading.
 path:="/v3/device/content/record?device_id="+d+"&record_id="+r
 p.request("GET",path,nil,other,false,nil,401)
 p.request("GET",path,nil,"",true,nil,401)
 _,b:=p.request("GET",path,nil,tok,false,nil,200)
 v:=decodeStageA[deviceContentResult](t,b)
 if v.Raw==nil||v.Raw.Text!="原始文字"||v.Overview!="内容概览"||v.Summary==""{t.Fatalf("bad content %+v",v)}
 _,b=p.request("GET",path+"&view=list",nil,tok,false,nil,200)
 v=decodeStageA[deviceContentResult](t,b);if v.Raw!=nil||v.Summary!=""||v.Overview!="内容概览"{t.Fatal("unbounded list content")}
 p.request("GET","/v3/device/content/templates?device_id="+d,nil,other,false,nil,401)
 p.request("GET","/v3/device/content/templates?device_id="+d,nil,tok,false,nil,200)
 p.request("POST","/v3/device/content/summary",deviceSummaryRequest{Device:d,Record:r,Template:"general",Action:"delete"},tok,false,nil,400)
 p.request("POST","/v3/device/content/summary",deviceSummaryRequest{Device:d,Record:r,Template:"general",Action:"select"},other,false,nil,401)
 if _,e=s.db.Exec("UPDATE record_library SET cloud_deleted=1 WHERE device_id=? AND record_id=?",d,r);e!=nil{t.Fatal(e)}
 p.request("GET",path,nil,tok,false,nil,410)
}
func TestDeviceOverviewNoFalseSections(t *testing.T){
 if deviceOverview("# 章节概要\nfoo")!=""{t.Fatal("not overview")}
 if deviceOverview("# 智能总结\n## A\n概要\n# 待办事项\n任务")!="概要"{t.Fatal("wrong section")}
}
