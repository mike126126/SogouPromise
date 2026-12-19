package main
import("context";"crypto/x509";"encoding/json";"net/http";"net/http/httptest";"strings";"sync/atomic";"testing")
func TestDeviceContentFixedRoute(t *testing.T){
 d,r,tok:=strings.Repeat("a",32),strings.Repeat("b",64),strings.Repeat("c",64)
 var calls atomic.Int32
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,q *http.Request){
  calls.Add(1)
  if q.Header.Get("Authorization")!="Bearer "+tok||q.URL.Path!="/v3/device/content/record"||q.URL.Query().Get("record_id")!=r||q.URL.Query().Get("device_id")!=d||q.URL.Query().Get("view")!="list"{t.Error("unexpected request")}
  json.NewEncoder(w).Encode(map[string]any{"record_id":r,"title":"测试","template":"general","generation":1,"summary_state":"done","overview":"概览","summary":"not for list","raw":map[string]string{"text":"not for list"},"unexpected":"secret"})
 }))
 defer srv.Close()
 roots:=x509.NewCertPool();roots.AddCert(srv.Certificate())
 tr,e:=newSyncTransport(cloudHTTP(roots),cloudDisk{Schema:1,Device:d,Origin:srv.URL,Token:tok});if e!=nil{t.Fatal(e)}
 raw,e:=tr.content(context.Background(),contentRequest{Op:"list",Record:r});if e!=nil{t.Fatal(e)}
 if !strings.Contains(string(raw),"概览")||strings.Contains(string(raw),"not for list")||strings.Contains(string(raw),"secret"){t.Fatal(string(raw))}
 if _,e=tr.content(context.Background(),contentRequest{Op:"detail",Record:r,Template:"../admin"});e==nil{t.Fatal("invalid template accepted")}
 if calls.Load()!=1{t.Fatal(calls.Load())}
}
