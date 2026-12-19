package main
import("context";"crypto/x509";"encoding/json";"net/http";"net/http/httptest";"strings";"sync/atomic";"testing")
func TestNativeLibraryCloudDelete(t *testing.T){
 dev,rec,tok:=strings.Repeat("1",32),strings.Repeat("2",64),strings.Repeat("3",64)
 var deleted atomic.Bool;var calls atomic.Int32
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+tok{t.Error("missing token")}
  switch r.URL.Path{
  case "/v3/device/library/record":
   if r.Method!="GET"||r.URL.Query().Get("device_id")!=dev||r.URL.Query().Get("record_id")!=rec{t.Error("wrong scope")}
   state:="complete";var at int64
   if deleted.Load(){state="deleted";at=1}
   _=json.NewEncoder(w).Encode(nativeLibraryStatus{Device:dev,Record:rec,Revision:2,State:state,Local:"present",Deleted:at,Pending:deleted.Load()})
  case "/v3/device/library/action":
   var v struct{Device string `json:"device_id"`;Record string `json:"record_id"`;Request string `json:"request_id"`;Action string `json:"action"`;Revision int64 `json:"expected_revision"`}
   if r.Method!="POST"||json.NewDecoder(r.Body).Decode(&v)!=nil||v.Device!=dev||v.Record!=rec||v.Action!="delete_cloud"||!validHex(v.Request,16)||v.Revision!=2{t.Error("unexpected mutation")}
   calls.Add(1);deleted.Store(true);w.Write([]byte("{}"))
  default:t.Error("unexpected endpoint");w.WriteHeader(404)
  }
 }))
 defer srv.Close();roots:=x509.NewCertPool();roots.AddCert(srv.Certificate())
 tr,e:=newSyncTransport(cloudHTTP(roots),cloudDisk{Schema:1,Device:dev,Origin:srv.URL,Token:tok});if e!=nil{t.Fatal(e)}
 var v nativeLibraryStatus
 raw,e:=tr.content(context.Background(),contentRequest{Op:"library_status",Record:rec});if e!=nil||json.Unmarshal(raw,&v)!=nil||v.State!="complete"{t.Fatal(v,e)}
 for i:=0;i<2;i++{raw,e=tr.content(context.Background(),contentRequest{Op:"delete_cloud",Record:rec});if e!=nil||json.Unmarshal(raw,&v)!=nil||v.Deleted==0||!v.Pending||v.Local!="present"{t.Fatal(v,e)}}
 if calls.Load()!=1{t.Fatal("repeated mutation")}
 if _,e=tr.content(context.Background(),contentRequest{Op:"delete_both",Record:rec});e==nil{t.Fatal("unverified local deletion accepted")}
}
