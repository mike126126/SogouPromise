package main
import("bytes";"context";"image";"image/jpeg";"net/http";"os";"path/filepath";"strings";"testing")
func TestRecordingImageParentLifecycle(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 d:=localBackend(s,strings.Repeat("a",64));d.reserve=0
 if e=d.probe(context.Background(),true,true);e!=nil{t.Fatal(e)}
 s.phaseB=&stageB{s:s,remote:d}
 p:=openProductionTest(t,s);p.login(testPass)
 dev,rec,id:=strings.Repeat("1",32),strings.Repeat("2",64),strings.Repeat("3",64)
 tok,other:=p.pair(dev),p.pair(strings.Repeat("4",32))
 p.request("POST","/v3/sync/record",liveMetadata{dev,rec,1,"2026-12-19 12:00"},tok,false,nil,200)
 var jpg bytes.Buffer;if e=jpeg.Encode(&jpg,image.NewRGBA(image.Rect(0,0,8,8)),nil);e!=nil{t.Fatal(e)}
 raw:=jpg.Bytes()
 page:=imageDocumentPage{strings.Repeat("5",64),0,"2026.12/12.19/20261219_120005_238_rec.jpg",int64(len(raw)),hashHex(raw)}
 m:=imageDocumentManifest{Device:dev,Document:id,Title:"录音图片",Extract:true,Pages:[]imageDocumentPage{page},Record:rec,NativeMarks:[]int64{5000}}
 api:="/v3/device/images/";q:="?device_id="+dev+"&document_id="+id;recordQ:="?device_id="+dev+"&record_id="+rec
 bad:=m;bad.Record="";if bad.valid(){t.Fatal("recording photo accepted as document")}
 p.request("POST",api+"register",m,other,false,nil,401)
 p.request("POST",api+"register",m,tok,false,nil,200)
 req,e:=http.NewRequest("PUT",p.ts.URL+api+"page"+q+"&ordinal=0",bytes.NewReader(raw));if e!=nil{t.Fatal(e)}
 req.Header.Set("Authorization","Bearer "+tok);req.Header.Set("Content-Type","image/jpeg")
 res,e:=p.ts.Client().Do(req);if e!=nil{t.Fatal(e)};res.Body.Close();if res.StatusCode!=200{t.Fatal(res.StatusCode)}
 _,list:=p.request("GET","/v1/admin/images/list",nil,"",true,nil,200)
 if v:=decodeStageA[struct{Total int}](t,list);v.Total!=0{t.Fatal("record photo entered document library")}
 p.request("GET",api+"record"+recordQ,nil,other,false,nil,401)
 _,data:=p.request("GET",api+"record"+recordQ,nil,tok,false,nil,200)
 v:=decodeStageA[struct{Items []recordingImageResult}](t,data)
 if len(v.Items)!=1||v.Items[0].NativeMarks[0]!=5000||v.Items[0].Record!=rec||v.Items[0].State!="stored"{t.Fatal(v)}
 p.request("POST",api+"delete"+q+"&confirm=cloud",nil,tok,false,nil,409)
 // Parent tombstone blocks reads and uploads immediately, with cleanup
 // delegated to the ordinary storage worker rather than the UI thread.
 if _,e=s.db.Exec("UPDATE record_library SET cloud_deleted=1,cleanup_pending=1 WHERE device_id=? AND record_id=?",dev,rec);e!=nil{t.Fatal(e)}
 p.request("GET",api+"record"+recordQ,nil,tok,false,nil,410)
 p.request("GET","/v1/admin/images/original"+q+"&ordinal=0",nil,"",true,nil,410)
 p.request("POST",api+"register",m,tok,false,nil,410)
 if ok,e:=s.phaseB.recordingImageCleanup(context.Background());!ok||e!=nil{t.Fatal(ok,e)}
 if _,e=os.Stat(filepath.Join(d.path(),imageOriginalPath(dev,page)));!os.IsNotExist(e){t.Fatal("original image retained",e)}
 if ok,e:=s.phaseB.recordingImageCleanup(context.Background());ok||e!=nil{t.Fatal(ok,e)}
}
