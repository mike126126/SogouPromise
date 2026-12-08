package main

import (
 "bytes"
 "context"
 "fmt"
 "io"
 "net/http"
 "strings"
 "testing"
 "time"
)

func TestC5DogePreflight(t *testing.T){
 for _,mode:=range []string{"private","static_s3","public","wrong_range","delete_unconfirmed","ambiguous_put","put_and_cleanup_denied","cleanup_denied"}{
  t.Run(mode,func(t *testing.T){
   d:=&dogeStore{prefix:"test",physical:"test-bucket",endpoint:"cos.test.myqcloud.com",expiry:time.Now().Add(time.Hour).Unix(),creds:dogeCredentials{Access:"test",Secret:"private-test-secret",Token:"private-test-token"}}
   if mode=="static_s3"{d.region="auto";d.pathStyle=true;d.endpoint="s3.example.com";d.creds.Token="";d.expiry=0}
   var data []byte;var key string;deleted:=false;puts:=0
   d.client=&http.Client{Transport:rangeRoundTripper(func(r *http.Request)(*http.Response,error){
    if key==""{key=r.URL.Path}
    prefix:="/sogoupromise/test/c5-probe-";if mode=="static_s3"{prefix="/test-bucket"+prefix;if r.URL.Host!="s3.example.com"{t.Fatal("static S3 contacted unexpected endpoint")};if auth:=r.Header.Get("Authorization");auth!=""&&!strings.Contains(auth,"/auto/s3/aws4_request"){t.Fatal("wrong static region")}}
    if key!=r.URL.Path||!strings.HasPrefix(key,prefix){t.Fatal("unexpected key")}
    signed:=r.Header.Get("Authorization")!=""
    code:=200;var raw []byte;h:=make(http.Header)
    switch r.Method{
    case "PUT":
     if !signed{t.Fatal("unsigned put")};puts++;data,_=io.ReadAll(r.Body)
     if mode=="ambiguous_put"{return nil,fmt.Errorf("network")}
     if mode=="put_and_cleanup_denied"{code=403;raw=[]byte("<Error><Code>SignatureDoesNotMatch</Code><Message>private-test-secret</Message></Error>")}
    case "DELETE":
     if !signed{t.Fatal("unsigned delete")};deleted=true;code=204
     if mode=="put_and_cleanup_denied"||mode=="cleanup_denied"{code=403;raw=[]byte("<Error><Code>AccessDenied</Code><Message>private-test-token</Message></Error>")}
    case "GET":
     if deleted{code=404;if mode=="delete_unconfirmed"{code=200}}
     if !deleted&&!signed{code=403;if mode=="public"{code=200;raw=data}}
     if !deleted&&signed{raw=data;if r.Header.Get("Range")!=""{code=206;raw=data[3:13];h.Set("Content-Range",fmt.Sprintf("bytes 3-12/%d",len(data)));if mode=="wrong_range"{raw=bytes.Repeat([]byte("x"),10)}}}
    default:t.Fatal("unexpected method")
    }
    return &http.Response{StatusCode:code,Header:h,ContentLength:int64(len(raw)),Body:io.NopCloser(bytes.NewReader(raw))},nil
   })}
   var out bytes.Buffer
   err:=checkDogeProbe(context.Background(),d,&out)
   if (err==nil)!=(mode=="private"||mode=="static_s3"){t.Fatalf("mode=%s err=%v output=%s",mode,err,&out)}
   if puts!=1||!deleted{t.Fatal("probe did not clean up")}
   if strings.Contains(out.String(),"private-test"){t.Fatal("secret leaked")}
   if mode=="private"&&!strings.Contains(out.String(),"PASS doge_delete_and_authenticated_404"){t.Fatal("missing delete confirmation")}
   if mode=="put_and_cleanup_denied"{
    report:=out.String()
    if !strings.Contains(report,"FAIL doge_put: doge_probe_put_http_403 (SignatureDoesNotMatch)")||!strings.Contains(report,"FAIL doge_cleanup: doge_delete_http_403 (AccessDenied)"){t.Fatal("first failure or cleanup failure hidden:",report)}
   }
   if mode=="cleanup_denied"&&!strings.Contains(out.String(),"FAIL doge_cleanup: doge_delete_http_403 (AccessDenied)"){t.Fatal("cleanup detail missing")}
  })
 }
}
func TestC5PreflightRequiresExplicitConsent(t *testing.T){
 var out bytes.Buffer
 if providerPreflight("fixture.mp3",false,&out)==nil||providerPreflight("",true,&out)==nil{t.Fatal("ambiguous billable probe accepted")}
 if out.Len()!=0{t.Fatal("unexpected probe output")}
}


func TestDogePreflightTokenRejection(t *testing.T){
 for _,tc:=range []struct{body,want string}{
  {`{"code":403,"err_code":"ERROR_PERMISSION_DENIED","msg":"private-test-secret"}`,"doge_token_rejected_api_403 (ERROR_PERMISSION_DENIED)"},
  {`{"code":403,"err_code":"private-test-token","msg":"private-test-secret"}`,"doge_token_rejected_api_403"},
  {"not JSON private-test-secret","doge_token_invalid_response"},
 }{
  t.Run(tc.want,func(t *testing.T){
   d:=&dogeStore{access:"test",secret:"private-test-secret",bucket:"test",prefix:"test"}
   calls:=0
   d.client=&http.Client{Transport:rangeRoundTripper(func(r *http.Request)(*http.Response,error){
    calls++
    if r.URL.Host!="api.dogecloud.com"||r.URL.Path!="/auth/tmp_token.json"||r.Method!="POST"{t.Fatal("unexpected object request")}
    return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(tc.body)),Header:make(http.Header)},nil
   })}
   var out bytes.Buffer
   err:=checkDogeProbe(context.Background(),d,&out)
   if err==nil||calls!=1||!strings.Contains(out.String(),"FAIL doge_temporary_credentials: "+tc.want)||strings.Contains(out.String(),"private-test")||strings.Contains(out.String(),"doge_cleanup"){t.Fatalf("calls=%d err=%v output=%q",calls,err,&out)}
  })
 }
}
