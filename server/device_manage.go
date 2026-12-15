package main

import (
 "database/sql"
 "errors"
 "net/http"
 "time"
)

// Device lifecycle endpoints: the bound device authenticates with its own
// bearer and can operate on itself only. Revocation never deletes audio.
type deviceSelfRequest struct{ Device string `json:"device_id"` }
func(a *api)deviceStatus(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var v deviceSelfRequest
 if readJSON(w,r,&v)!=nil||!validHex(v.Device,16){http.Error(w,"invalid device",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.s.deviceOK(r,v.Device){http.Error(w,"device revoked or unauthorized",401);return}
 writeJSON(w,map[string]any{"device_id":v.Device,"bound":true})
}
// The already bound device can declare its own supported hardware model.
type deviceIdentityRequest struct{Device string `json:"device_id"`; Model string `json:"model"`}
func(a *api)deviceIdentity(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var v deviceIdentityRequest
 if readJSON(w,r,&v)!=nil||!validHex(v.Device,16)||(v.Model!="E1"&&v.Model!="E2"&&v.Model!="S1"){http.Error(w,"invalid device identity",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.s.deviceOK(r,v.Device){http.Error(w,"device revoked or unauthorized",401);return}
 // Pin the first explicit model; an accidental later report cannot silently change it.
 if _,e:=a.s.db.Exec("INSERT OR IGNORE INTO device_models(device_id,model) VALUES(?,?)",v.Device,v.Model);e!=nil{http.Error(w,"identity unavailable",503);return}
 var model string
 if e:=a.s.db.QueryRow("SELECT model FROM device_models WHERE device_id=?",v.Device).Scan(&model);e!=nil{http.Error(w,"identity unavailable",503);return}
 if model!=v.Model{http.Error(w,"device model conflict",409);return}
 writeJSON(w,map[string]string{"device_id":v.Device,"model":model})
}
func(a *api)deviceUnbind(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var v deviceSelfRequest
 if readJSON(w,r,&v)!=nil||!validHex(v.Device,16){http.Error(w,"invalid device",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.s.deviceOK(r,v.Device){http.Error(w,"device revoked or unauthorized",401);return}
 tx,e:=a.s.db.Begin();if e!=nil{http.Error(w,"revocation unavailable",503);return};defer tx.Rollback()
 fail:=func(){http.Error(w,"revocation unavailable",503)}
 res,e:=tx.Exec("UPDATE devices SET revoked=? WHERE id=? AND revoked=0",time.Now().Unix(),v.Device)
 if e!=nil{fail();return};n,e:=res.RowsAffected();if e!=nil||n!=1{fail();return}
 if _,e=tx.Exec("DELETE FROM pair_grants WHERE device_id=?",v.Device);e!=nil{fail();return}
 if e=cancelLibraryCommands(tx,v.Device);e!=nil{fail();return}
 if _,e=tx.Exec("DELETE FROM pair_sessions WHERE device_id=?",v.Device);e!=nil{fail();return}
 if e=tx.Commit();e!=nil{fail();return}
 writeJSON(w,map[string]bool{"revoked":true})
}
func(a *api)cancelPair(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var v pairPoll
 if readJSON(w,r,&v)!=nil||!validHex(v.Nonce,16)||!validHex(v.Token,32){http.Error(w,"invalid pairing cancellation",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 tx,e:=a.s.db.Begin();if e!=nil{http.Error(w,"pair cancellation unavailable",503);return};defer tx.Rollback()
 var poll,dev string; var expiry int64
 e=tx.QueryRow("SELECT poll_hash,device_id,expires FROM pair_sessions WHERE nonce=?",v.Nonce).Scan(&poll,&dev,&expiry)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){http.Error(w,"pair cancellation unavailable",503);return}
 if e!=nil||expiry<=time.Now().Unix()||!eqPair(poll,hashHex([]byte(v.Token))){http.Error(w,"pairing session expired or unauthorized",403);return}
 // If a grant was already consumed, leave the device and receipt intact.
 if _,e=tx.Exec("DELETE FROM pair_grants WHERE device_id=? AND nonce=? AND used_token_hash=''",dev,v.Nonce);e!=nil{http.Error(w,"pair cancellation failed",503);return}
 if _,e=tx.Exec("DELETE FROM pair_sessions WHERE nonce=?",v.Nonce);e!=nil{http.Error(w,"pair cancellation failed",503);return}
 if e=tx.Commit();e!=nil{http.Error(w,"pair cancellation failed",503);return}
 writeJSON(w,map[string]bool{"cancelled":true})
}
