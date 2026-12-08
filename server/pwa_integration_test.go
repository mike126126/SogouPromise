package main

import (
 "os"
 "strings"
 "testing"
)

func TestC6ProductionShellAndPreferences(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 p:=openProductionTest(t,s)
 for _,path:=range []string{"/","/app.js","/integration.js","/style.css","/sw.js","/manifest.webmanifest","/logo.webp"}{
  r,e:=p.ts.Client().Get(p.ts.URL+path);if e!=nil{t.Fatal(e)}
  r.Body.Close()
  if r.StatusCode!=200||!strings.Contains(r.Header.Get("Content-Security-Policy"),"script-src 'self'"){t.Fatalf("shell %s: %d",path,r.StatusCode)}
 }
 p.request("GET","/v1/admin/records",nil,"",false,nil,401)
 p.request("GET","/v1/admin/pwa/preferences",nil,"",false,nil,403)
 p.request("GET","/v1/unknown",nil,"",false,nil,404)
 p.login(testPass)
 d,r:=strings.Repeat("a",32),strings.Repeat("b",64);token:=p.pair(d)
 p.request("POST","/v3/sync/record",liveMetadata{d,r,7,"2026-12-07 12:00"},token,false,nil,200)
 pref:=pwaPreferenceRequest{Device:d,Record:r,Action:"favorite",Favorite:true}
 p.request("POST","/v1/admin/pwa/preferences",pref,"",true,map[string]string{"X-CSRF-Token":"bad"},403)
 p.request("POST","/v1/admin/pwa/preferences",pref,"",true,nil,200)
 pref.Action="template";pref.Template="medical"
 p.request("POST","/v1/admin/pwa/preferences",pref,"",true,nil,200)
 _,raw:=p.request("GET","/v1/admin/pwa/preferences",nil,"",true,nil,200)
 v:=decodeStageA[struct{Items []pwaPreference}](t,raw)
 if len(v.Items)!=1||!v.Items[0].Favorite||v.Items[0].Template!="medical"{t.Fatalf("preference not durable: %+v",v)}
 _,raw=p.request("GET","/v1/admin/summary-templates",nil,"",true,nil,200)
 ts:=decodeStageA[struct{Items []summaryTemplateView}](t,raw)
 if len(ts.Items)!=12{t.Fatalf("missing ten current and two compatible templates: %d",len(ts.Items))}
 _,raw=p.request("GET","/v1/admin/pwa/preferences?device_id="+d+"&record_id="+r+"&template=medical",nil,"",true,nil,200)
 if len(decodeStageA[struct{Done []string}](t,raw).Done)!=0{t.Fatal("unexpected tasks")}
 if _,e=s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,state,result) VALUES(?,?,'asr','done','原始文字')",d,r);e!=nil{t.Fatal(e)}
 start:=12.0
 edit:=transcriptEditRequest{Device:d,Record:r,Expected:1,Text:"人工校对",Segments:[]pwaTranscriptSegment{{Start:&start,Speaker:"用户标注",Text:"人工校对"}}}
 p.request("POST","/v1/admin/records/transcript",edit,"",true,nil,200)
 _,raw=p.request("GET","/v1/admin/records/transcript?device_id="+d+"&record_id="+r,nil,"",true,nil,200)
 annotated:=decodeStageA[struct{transcriptView;Segments []pwaTranscriptSegment}](t,raw)
 if annotated.Revision!=3||len(annotated.Segments)!=1||annotated.Segments[0].Start==nil||*annotated.Segments[0].Start!=12||annotated.Segments[0].Speaker!="用户标注"{t.Fatalf("annotations not persisted: %s",raw)}
 p.request("POST","/v1/admin/records/transcript",edit,"",true,nil,409)
 rec:=p.record(d,r)
 p.request("POST","/v1/admin/records/action",libraryAction{Device:d,Record:r,Request:strings.Repeat("c",32),Action:"delete_cloud",Revision:rec.Revision},"",true,nil,200)
 for _,table:=range []string{"pwa_record_preferences","pwa_transcript_annotations","pwa_summary_todos"}{
  var n int;if e=s.db.QueryRow("SELECT count(*) FROM "+table).Scan(&n);e!=nil||n!=0{t.Fatal("deleted recording retained preferences",table,n,e)}
 }
}
