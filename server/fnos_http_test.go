package main

import (
 "bytes"
 "context"
 "encoding/json"
 "net"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "testing"
)

func TestFNOSHTTPTransport(t *testing.T){
 t.Run("LAN first",func(t *testing.T){testFNOSHTTPTransport(t,false)})
 t.Run("HTTPS first",func(t *testing.T){testFNOSHTTPTransport(t,true)})
}
func testFNOSHTTPTransport(t *testing.T, httpsFirst bool){
 t.Setenv("SOGOU_FNOS","1")
 s,e:=openWebStore(filepath.Join(t.TempDir(),"data"));if e!=nil{t.Fatal(e)}
 defer s.close()
 s.storage,e=storagePolicyFromEnv();if e!=nil{t.Fatal(e)}
 rt,e:=newWebRuntime(s,"");if e!=nil{t.Fatal(e)}
 lan:="http://192.168.1.10:18888"
 https:="https://record.example.com"
 req:=func(method,origin,path,peer,scheme,originHeader string,body any,cookie *http.Cookie,csrf string)*httptest.ResponseRecorder{
  var raw []byte
  if body!=nil{raw,_=json.Marshal(body)}
  r:=httptest.NewRequest(method,origin+path,bytes.NewReader(raw))
  r.TLS=nil;r.RemoteAddr=peer
  r=r.WithContext(context.WithValue(r.Context(),http.LocalAddrContextKey,&net.TCPAddr{IP:net.ParseIP("192.168.1.10"),Port:18888}))
  if scheme!=""{r.Header.Set("X-Forwarded-Proto",scheme)}
  if body!=nil{r.Header.Set("Content-Type","application/json")}
  if originHeader!=""{r.Header.Set("Origin",originHeader)}
  if cookie!=nil{r.AddCookie(cookie)}
  if csrf!=""{r.Header.Set("X-CSRF-Token",csrf)}
  w:=httptest.NewRecorder();rt.ServeHTTP(w,r);return w
 }
 private:="192.168.1.20:12345"
 proxy:="127.0.0.1:12345"
 if w:=req("GET",lan,"/v1/setup/status",private,"","",nil,nil,"");w.Code!=200||!strings.Contains(w.Body.String(),"\"fnos\":true"){t.Fatalf("LAN setup: %d %s",w.Code,w.Body.String())}
 for _,v:=range []struct{origin,peer,scheme string}{
  {"http://attacker.example:18888",private,""},{lan,"198.51.100.7:12345",""},{https,private,"https"},{lan,private,"http"},
 }{if w:=req("GET",v.origin,"/v1/setup/status",v.peer,v.scheme,"",nil,nil,"");w.Code!=400{t.Fatalf("unsafe origin accepted: %+v: %d",v,w.Code)}}
 data:=map[string]string{"username":testUser,"password":testPass}
 if w:=req("POST",https,"/v1/setup/admin",proxy,"https","https://evil.example",data,nil,"");w.Code!=403{t.Fatalf("cross-origin HTTPS setup accepted: %d",w.Code)}
 if w:=req("POST",https,"/v1/setup/admin",private,"https",https,data,nil,"");w.Code!=400{t.Fatalf("spoofed proxy setup accepted: %d",w.Code)}
 if w:=req("POST",lan,"/v1/setup/admin",private,"","http://evil.example",data,nil,"");w.Code!=403{t.Fatalf("cross-origin setup accepted: %d",w.Code)}
 if httpsFirst{
  if w:=req("POST",https,"/v1/setup/admin",proxy,"https",https,data,nil,"");w.Code!=200{t.Fatalf("HTTPS setup failed: %d %s",w.Code,w.Body.String())}
 }else{
  if w:=req("POST",lan,"/v1/setup/admin",private,"",lan,data,nil,"");w.Code!=200{t.Fatalf("LAN setup failed: %d %s",w.Code,w.Body.String())}
 }
 if w:=req("POST",lan,"/v1/setup/admin",private,"",lan,data,nil,"");w.Code!=409{t.Fatalf("reinitialization accepted: %d",w.Code)}
 if w:=req("POST",https,"/v1/setup/admin",proxy,"https",https,data,nil,"");w.Code!=409{t.Fatalf("HTTPS reinitialization accepted: %d",w.Code)}
 login:=loginRequest{testUser,testPass}
 w:=req("POST",lan,"/v1/admin/login",private,"",lan,login,nil,"")
 if w.Code!=200||len(w.Result().Cookies())!=1{t.Fatalf("LAN login: %d %s",w.Code,w.Body.String())}
 lc:=w.Result().Cookies()[0]
 if lc.Secure||!lc.HttpOnly||lc.Name!="sogoupromise_lan_session"{t.Fatalf("incorrect LAN cookie: %+v",lc)}
 if w=req("GET",lan,"/v1/admin/session",private,"","",nil,lc,"");w.Code!=200{t.Fatalf("LAN session: %d %s",w.Code,w.Body.String())}
 var session map[string]string
 if e=json.Unmarshal(w.Body.Bytes(),&session);e!=nil{t.Fatal(e)}
 if w=req("GET",lan,"/v1/admin/settings/providers",private,"","",nil,lc,"");w.Code!=200{t.Fatalf("provider status: %d %s",w.Code,w.Body.String())}
 if w=req("POST",lan,"/v1/admin/logout",private,"","http://evil.example",nil,lc,session["csrf_token"]);w.Code!=403{t.Fatal("cross-origin mutation accepted")}
 if w=req("GET",lan,"/v1/uploads/status",private,"","",nil,nil,"");w.Code!=403&&w.Code!=503{t.Fatal("HTTP device endpoint allowed")}
 replay:=*lc;replay.Name="__Host-e1_session"
 if w=req("GET",https,"/v1/admin/session",proxy,"https","",nil,&replay,"");w.Code!=401{t.Fatalf("LAN token replay to HTTPS: %d",w.Code)}
 w=req("POST",https,"/v1/admin/login",proxy,"https",https,login,nil,"")
 if w.Code!=200||len(w.Result().Cookies())!=1{t.Fatalf("HTTPS login: %d %s",w.Code,w.Body.String())}
 hc:=w.Result().Cookies()[0]
 if !hc.Secure||hc.Name!="__Host-e1_session"{t.Fatal("HTTPS cookie weakened")}
 if w=req("GET",https,"/v1/admin/session",proxy,"https","",nil,hc,"");w.Code!=200{t.Fatalf("HTTPS session: %d",w.Code)}
 replay=*hc;replay.Name="sogoupromise_lan_session"
 if w=req("GET",lan,"/v1/admin/session",private,"","",nil,&replay,"");w.Code!=401{t.Fatal("HTTPS token replay to LAN")}
 if w=req("POST",lan,"/v1/admin/logout",private,"",lan,nil,lc,session["csrf_token"]);w.Code!=200{t.Fatalf("LAN logout: %d",w.Code)}
 if w=req("GET",lan,"/v1/admin/session",private,"","",nil,lc,"");w.Code!=401{t.Fatal("LAN token not revoked")}
 if _,e=newWebRuntime(s,"");e!=nil{t.Fatalf("restart failed: %v",e)}
}
