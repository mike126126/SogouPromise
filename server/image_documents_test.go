package main

import (
 "bytes"
 "context"
 "image"
 "image/jpeg"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
type fakeDocumentAI struct{calls int}
func(a *fakeDocumentAI) recognize(_ context.Context,raw []byte)(string,error){a.calls++;return "第"+string(rune('0'+a.calls))+"页原文\n",nil}
func(a *fakeDocumentAI) summarize(_ context.Context,raw string)(imageSummary,error){if raw!="第1页原文\n\n\n第2页原文\n"{return imageSummary{},&providerError{"page_order_invalid",true}};return imageSummary{"智能文档标题","文档总结"},nil}
func TestE2DocumentOriginalFilesAndDeletion(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(root,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(root);if e!=nil{t.Fatal(e)};defer s.close()
 d:=localBackend(s,strings.Repeat("a",64));d.reserve=0
 if e=d.probe(context.Background(),true,true);e!=nil{t.Fatal(e)}
 s.phaseB=&stageB{s:s,remote:d}
 p:=openProductionTest(t,s);p.login(testPass)
 dev,id:=strings.Repeat("1",32),strings.Repeat("b",64)
 tok,other:=p.pair(dev),p.pair(strings.Repeat("2",32))
 var jpg bytes.Buffer
 if e=jpeg.Encode(&jpg,image.NewRGBA(image.Rect(0,0,8,8)),nil);e!=nil{t.Fatal(e)}
 data:=jpg.Bytes()
 m:=imageDocumentManifest{Device:dev,Document:id,Title:"12月19日的文档",Extract:true,Pages:[]imageDocumentPage{
 {strings.Repeat("c",64),0,"2026.12/12.19/20261219_213751_238_doc.jpg",int64(len(data)),hashHex(data)},
 {strings.Repeat("d",64),1,"2026.12/12.19/20261219_213752_239_doc.jpg",int64(len(data)),hashHex(data)},
 }}
 api:="/v3/device/images/"
 q:="?device_id="+dev+"&document_id="+id
 p.request("POST",api+"register",m,other,false,nil,401)
 p.request("POST",api+"register",m,"",true,nil,401)
 bad:=m;bad.Extract=false;p.request("POST",api+"register",bad,tok,false,nil,400)
 p.request("POST",api+"register",m,tok,false,nil,200)
 p.request("POST",api+"register",m,tok,false,nil,200)
 conflict:=m;conflict.Document=strings.Repeat("e",64);p.request("POST",api+"register",conflict,tok,false,nil,409)
 send:=func(ordinal string,body []byte,want int){
  t.Helper()
  req,e:=http.NewRequest("PUT",p.ts.URL+api+"page"+q+"&ordinal="+ordinal,bytes.NewReader(body));if e!=nil{t.Fatal(e)}
  req.Header.Set("Authorization","Bearer "+tok);req.Header.Set("Content-Type","image/jpeg")
  res,e:=p.ts.Client().Do(req);if e!=nil{t.Fatal(e)};defer res.Body.Close()
  if res.StatusCode!=want{t.Fatalf("page %s status %d want %d",ordinal,res.StatusCode,want)}
 }
 corrupt:=append([]byte(nil),data...);corrupt[len(corrupt)-1]^=1
 send("0",corrupt,422)
 send("0",data,200)
 _,raw:=p.request("GET",api+"status"+q,nil,tok,false,nil,200)
 v:=decodeStageA[imageDocumentStatus](t,raw);if v.State!="pending"||len(v.Stored)!=1{t.Fatal(v)}
 send("0",data,200);send("1",data,200)
 _,raw=p.request("GET",api+"status"+q,nil,tok,false,nil,200)
 v=decodeStageA[imageDocumentStatus](t,raw);if v.State!="stored"||len(v.Stored)!=2{t.Fatal(v)}
 for _,page:=range m.Pages{if !verifyObject(filepath.Join(d.path(),imageOriginalPath(dev,page)),page.Size,page.SHA){t.Fatal("original bytes or path changed")}}
 ai:=&fakeDocumentAI{}
 for i:=0;i<3;i++{if ok,e:=s.phaseB.imageStepWith(context.Background(),ai);e!=nil||!ok{t.Fatal(i,ok,e)}}
 if ai.calls!=2{t.Fatal("unexpected OCR calls",ai.calls)}
 _,raw=p.request("GET",api+"detail"+q,nil,tok,false,nil,200)
 v=decodeStageA[imageDocumentStatus](t,raw)
 if v.Processing!="done"||v.Title!="智能文档标题"||v.Summary!="文档总结"||len(v.Raw)!=2||v.Raw[0]!="第1页原文\n"||v.Raw[1]!="第2页原文\n"{t.Fatalf("bad image result %+v",v)}
 // The PWA library is administrator-only; no device token can read
 // other devices' documents, and original bytes are served without caching.
 adminAPI:="/v1/admin/images/"
 p.request("GET",adminAPI+"list",nil,tok,false,nil,401)
 _,listing:=p.request("GET",adminAPI+"list",nil,"",true,nil,200)
 list:=decodeStageA[struct{Items []imageLibraryRow;Total int}](t,listing)
 if list.Total!=1||len(list.Items)!=1||list.Items[0].Title!="智能文档标题"||list.Items[0].Count!=2{t.Fatalf("invalid library %+v",list)}
 p.request("GET",adminAPI+"detail"+q,nil,tok,false,nil,401)
 p.request("GET",adminAPI+"detail"+q,nil,"",true,nil,200)
 res,original:=p.request("GET",adminAPI+"original"+q+"&ordinal=0",nil,"",true,nil,200)
 if res.Header.Get("Content-Type")!="image/jpeg"||!bytes.Equal(original,data){t.Fatal("PWA original changed")}
 p.request("GET",adminAPI+"original"+q+"&ordinal=2",nil,"",true,nil,400)
 neighbor:=filepath.Join(d.path(),"搜狗 E2-"+dev,"2026.12/12.19/20261219_213750_interview.wav")
 if e=os.WriteFile(neighbor,[]byte("keep"),0600);e!=nil{t.Fatal(e)}
 p.request("GET",api+"status"+q,nil,other,false,nil,401)
 p.request("POST",api+"delete"+q,nil,tok,false,nil,400)
 p.request("POST",adminAPI+"delete"+q+"&confirm=cloud",nil,tok,false,nil,403)
 p.request("POST",adminAPI+"delete"+q,nil,"",true,nil,400)
 p.request("POST",adminAPI+"delete"+q+"&confirm=cloud",nil,"",true,nil,200)
 for _,page:=range m.Pages{if _,e=os.Stat(filepath.Join(d.path(),imageOriginalPath(dev,page)));!os.IsNotExist(e){t.Fatal("image not deleted",e)}}
 if _,e=os.Stat(neighbor);e!=nil{t.Fatal("neighbor deleted",e)}
 var count int;if e=s.db.QueryRow("SELECT (SELECT count(*) FROM image_ai_jobs)+(SELECT count(*) FROM image_ocr_pages)").Scan(&count);e!=nil||count!=0{t.Fatal("OCR results retained",count,e)}
 p.request("GET",adminAPI+"detail"+q,nil,"",true,nil,410)
 p.request("GET",adminAPI+"original"+q+"&ordinal=0",nil,"",true,nil,410)
 p.request("POST",api+"register",m,tok,false,nil,410)
 send("0",data,410)
 p.request("POST",api+"delete"+q+"&confirm=cloud",nil,tok,false,nil,200)
}
func TestE2DocumentPath(t *testing.T){
 for _,p:=range []string{"2026.12/12.19/20261219_213751_238_rec.jpg","2026.12/12.18/20261219_213751_238_doc.jpg","../2026.12/12.19/20261219_213751_238_doc.jpg","2026.02/02.30/20260230_213751_238_doc.jpg"}{if imageDocPathValid(p){t.Fatal(p)}}
}
