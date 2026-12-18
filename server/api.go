package main

import (
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "sync"
 "time"
)
type api struct {
 s *store
 origin string
 maxUploadBytes int64
 production bool
 nas bool
 loginMu sync.Mutex
 loginFailures int
 loginUntil time.Time
}
func newAPI(s *store,origin string)(*api,error){
 if !validOrigin(origin){return nil,errors.New("HTTPS origin required")}
 return &api{s:s,origin:origin},nil
}
func readJSON(w http.ResponseWriter,r *http.Request,v any)error{
 if r.Header.Get("Content-Type")!="application/json"{return errors.New("JSON required")}
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384));d.DisallowUnknownFields()
 if e:=d.Decode(v);e!=nil{return e}
 var extra any;if d.Decode(&extra)!=io.EOF{return errors.New("unexpected trailing data")};return nil
}
func writeJSON(w http.ResponseWriter,v any){w.Header().Set("Content-Type","application/json");_ =json.NewEncoder(w).Encode(v)}
func(a *api)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 if r.TLS==nil&&!a.lanHTTP(r){http.Error(w,"HTTPS required",400);return}
 switch r.URL.Path{
 case "/v1/admin/login":a.login(w,r)
 case "/v1/admin/pair/grant":a.grant(w,r)
 case "/v1/devices/enroll":a.enroll(w,r)
 case "/v2/pair/start":a.startPair(w,r)
 case "/v2/pair/poll":a.pollPair(w,r)
 case "/v2/pair/cancel":a.cancelPair(w,r)
 case "/v2/device/status":a.deviceStatus(w,r)
 case "/v2/device/identity":a.deviceIdentity(w,r)
 case "/v2/device/unbind":a.deviceUnbind(w,r)
 case "/v2/admin/pair/approve":a.approvePair(w,r)
 case "/v1/admin/devices/revoke":a.revoke(w,r)
 case "/v1/uploads/status","/v1/uploads/chunk","/v1/uploads/commit":a.upload(w,r)
 default:http.NotFound(w,r)
 }
}
