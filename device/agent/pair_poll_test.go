package main

import (
 "context"
 "crypto/x509"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync/atomic"
 "testing"
)
func TestPairPostTrustedHTTPS(t *testing.T){
 var calls int32
 s:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  atomic.AddInt32(&calls,1)
  if r.Method!="POST"||r.URL.Path!="/v2/pair/poll"||r.TLS==nil||r.Header.Get("Authorization")!=""||r.Header.Get("Content-Type")!="application/json"{t.Errorf("unexpected request");w.WriteHeader(400);return}
  var p pairPoll
  if e:=json.NewDecoder(r.Body).Decode(&p);e!=nil||p.Nonce!=strings.Repeat("a",32)||p.Token!=strings.Repeat("b",64){t.Error("wrong poll credential");w.WriteHeader(400);return}
  w.Header().Set("Content-Type","application/json")
  _=json.NewEncoder(w).Encode(pairPollReply{State:"waiting"})
 }));defer s.Close()
 roots:=x509.NewCertPool();roots.AddCert(s.Certificate())
 token:=strings.Repeat("b",64);q:=pairPoll{strings.Repeat("a",32),token}
 c,e:=newUploadClient(s.URL,token,roots);if e!=nil{t.Fatal(e)};defer c.close()
 var reply pairPollReply
 if e=pairPost(context.Background(),c,"/v2/pair/poll",q,&reply);e!=nil||reply.State!="waiting"||reply.Envelope!=nil{t.Fatalf("TLS poll failed: %v",e)}
 wrong,e:=newUploadClient(s.URL,token,x509.NewCertPool());if e!=nil{t.Fatal(e)};defer wrong.close()
 if e=pairPost(context.Background(),wrong,"/v2/pair/poll",q,&reply);e==nil{t.Fatal("untrusted certificate accepted")}
 if _,e=newUploadClient("http://127.0.0.1:1234",token,roots);e==nil{t.Fatal("plain HTTP accepted")}
 if atomic.LoadInt32(&calls)!=1{t.Fatal("unexpected poll requests")}
}
