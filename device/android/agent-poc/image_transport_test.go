package main

import("bytes";"context";"crypto/x509";"encoding/json";"io";"net/http";"net/http/httptest";"strings";"testing")
func TestDocumentTransportOriginalAndScope(t *testing.T){
 dev,doc,tok:=strings.Repeat("1",32),strings.Repeat("2",64),strings.Repeat("3",64)
 data:=[]byte("original JPEG bytes")
 page:=documentPage{strings.Repeat("4",64),0,"2026.12/12.19/20261219_213751_238_doc.jpg",int64(len(data)),digest(data)}
 register:=imageRequest{Op:"register",Document:doc,Title:"原厂文档",Pages:[]documentPage{page}}
 if !register.valid(){t.Fatal("valid document rejected")}
 bad:=page;bad.Relative=strings.ReplaceAll(bad.Relative,"_doc.jpg","_rec.jpg");if bad.valid(){t.Fatal("record photo accepted")}
 if !bad.validFor(true){t.Fatal("record photo rejected in correct scope")}
 linked:=imageRequest{Op:"register",Document:doc,Title:"插图",Record:strings.Repeat("6",64),NativeMarks:[]int64{12},Pages:[]documentPage{bad}}
 if !linked.valid(){t.Fatal("linked image rejected")};linked.NativeMarks=nil;if linked.valid(){t.Fatal("missing native mark accepted")}
 bad=page;bad.Relative="2026.12/12.18/20261219_213751_238_doc.jpg";if bad.valid(){t.Fatal("invalid date accepted")}
 bad=page;bad.Relative="../"+page.Relative;if bad.valid(){t.Fatal("traversal accepted")}
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+tok||r.URL.Query().Get("device_id")!=dev||r.URL.Query().Get("document_id")!=doc{t.Error("identity")}
  switch r.URL.Path{
  case "/v3/device/images/register":
   var m struct{Device string `json:"device_id"`;Document string `json:"document_id"`;Extract bool `json:"extract"`;Pages []documentPage `json:"pages"`}
   if r.Method!="POST"||json.NewDecoder(r.Body).Decode(&m)!=nil||!m.Extract||m.Device!=dev||m.Document!=doc||len(m.Pages)!=1||m.Pages[0]!=page{t.Error("register manifest")}
  case "/v3/device/images/page":
   raw,e:=io.ReadAll(r.Body);if e!=nil||r.Method!="PUT"||r.Header.Get("Content-Type")!="image/jpeg"||r.ContentLength!=page.Size||r.URL.Query().Get("ordinal")!="0"||!bytes.Equal(raw,data){t.Error("original transfer")}
  case "/v3/device/images/delete":
   if r.Method!="POST"||r.URL.Query().Get("confirm")!="cloud"{t.Error("delete must be explicit")}
   _=json.NewEncoder(w).Encode(imageResult{Document:doc,State:"deleted",Stored:[]int{}});return
  default:t.Error("unexpected route")
  }
  _=json.NewEncoder(w).Encode(imageResult{Document:doc,State:"stored",Stored:[]int{0},Processing:"queued"})
 }))
 defer srv.Close()
 roots:=x509.NewCertPool();roots.AddCert(srv.Certificate())
 tr,e:=newSyncTransport(cloudHTTP(roots),cloudDisk{Schema:1,Device:dev,Origin:srv.URL,Token:tok});if e!=nil{t.Fatal(e)}
 if _,e=tr.image(context.Background(),register,nil);e!=nil{t.Fatal(e)}
 if _,e=tr.image(context.Background(),imageRequest{Op:"page",Document:doc,Binding:strings.Repeat("a",64),Page:&page},bytes.NewReader(data));e!=nil{t.Fatal(e)}
 if _,e=tr.image(context.Background(),imageRequest{Op:"delete",Document:doc},nil);e==nil{t.Fatal("unreviewed destructive op accepted")}
 deleted,e:=tr.image(context.Background(),imageRequest{Op:"delete_cloud",Document:doc},nil);if e!=nil||deleted.State!="deleted"{t.Fatal(deleted,e)}
}
