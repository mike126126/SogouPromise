package main

import (
 "crypto/subtle"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "time"
)

// All v2 messages travel via the configured HTTPS origin. A QR never contains
// the independent polling credential. Neither the PWA nor server dials E1.
type pairStart struct {
 Device string `json:"device_id"`
 Nonce string `json:"nonce"`
 Public string `json:"public_key"`
 SecretHash string `json:"secret_hash"`
 PollHash string `json:"poll_hash"`
}
type pairPoll struct {
 Nonce string `json:"nonce"`
 Token string `json:"poll_token"`
}
type pairPollReply struct {
 State string `json:"state"`
 Envelope *pairEnvelope `json:"envelope,omitempty"`
}
func eqPair(a,b string)bool{return subtle.ConstantTimeCompare([]byte(a),[]byte(b))==1}
func validStart(v pairStart)bool{return v.Device!=importNamespace&&validHex(v.Device,16)&&validHex(v.Nonce,16)&&validHex(v.Public,32)&&validHex(v.SecretHash,32)&&validHex(v.PollHash,32)}
func(a *api)startPair(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var v pairStart
 if readJSON(w,r,&v)!=nil||!validStart(v){http.Error(w,"invalid pairing session",400);return}
 now:=time.Now().Unix()
 a.s.mu.Lock();defer a.s.mu.Unlock()
 tx,e:=a.s.db.Begin();if e!=nil{http.Error(w,"pairing unavailable",503);return};defer tx.Rollback()
 fail:=func(){http.Error(w,"pairing unavailable",503)}
 if _,e=tx.Exec("DELETE FROM pair_sessions WHERE expires<=?",now);e!=nil{fail();return}
 var dev,pub,secret,poll string;var exp int64
 e=tx.QueryRow("SELECT device_id,public_key,secret_hash,poll_hash,expires FROM pair_sessions WHERE nonce=?",v.Nonce).Scan(&dev,&pub,&secret,&poll,&exp)
 if e==nil{
  if dev!=v.Device||pub!=v.Public||!eqPair(secret,v.SecretHash)||!eqPair(poll,v.PollHash){http.Error(w,"pairing session conflict",409);return}
 }else if errors.Is(e,sql.ErrNoRows){
  var n int
  if e=tx.QueryRow("SELECT count(*) FROM pair_sessions").Scan(&n);e!=nil{fail();return}
  if n>=64{http.Error(w,"too many active pairing sessions",429);return}
  exp=now+300
  if _,e=tx.Exec("INSERT INTO pair_sessions(nonce,device_id,public_key,secret_hash,poll_hash,expires) VALUES(?,?,?,?,?,?)",v.Nonce,v.Device,v.Public,v.SecretHash,v.PollHash,exp);e!=nil{fail();return}
 }else{fail();return}
 if e=tx.Commit();e!=nil{fail();return}
 writeJSON(w,map[string]int64{"expires":exp})
}
func(a *api)pollPair(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var v pairPoll
 if readJSON(w,r,&v)!=nil||!validHex(v.Nonce,16)||!validHex(v.Token,32){http.Error(w,"invalid pairing poll",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 var poll string;var exp int64;var box []byte
 e:=a.s.db.QueryRow("SELECT poll_hash,expires,envelope FROM pair_sessions WHERE nonce=?",v.Nonce).Scan(&poll,&exp,&box)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){http.Error(w,"pairing unavailable",503);return}
 if e!=nil||exp<=time.Now().Unix()||!eqPair(poll,hashHex([]byte(v.Token))){http.Error(w,"pairing session expired or unauthorized",403);return}
 if len(box)==0{writeJSON(w,pairPollReply{State:"waiting"});return}
 var env pairEnvelope
 if e=json.Unmarshal(box,&env);e!=nil{http.Error(w,"pairing unavailable",503);return}
 writeJSON(w,pairPollReply{State:"approved",Envelope:&env})
}
func(a *api)approvePair(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 if r.Header.Get("Origin")!=a.requestOrigin(r){http.Error(w,"origin rejected",403);return}
 var d pairDescriptor
 if readJSON(w,r,&d)!=nil||d.Version!=2||!validDescriptor(d){http.Error(w,"invalid E1P2 pairing code",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.adminOK(r,true){http.Error(w,"administrator required",403);return}
 tx,e:=a.s.db.Begin();if e!=nil{http.Error(w,"pairing unavailable",503);return};defer tx.Rollback()
 fail:=func(){http.Error(w,"pairing unavailable",503)}
 var dev,pub,secret string;var exp int64;var box []byte
 e=tx.QueryRow("SELECT device_id,public_key,secret_hash,expires,envelope FROM pair_sessions WHERE nonce=?",d.Nonce).Scan(&dev,&pub,&secret,&exp,&box)
 now:=time.Now().Unix()
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){fail();return}
 if e!=nil||exp<=now||dev!=d.Device||pub!=d.Public||!eqPair(secret,hashHex([]byte(d.Secret))){http.Error(w,"QR expired, invalid or registered on a different server",403);return}
 // A repeat scan of the same live session is idempotent, including a lost reply.
 if len(box)>0{writeJSON(w,map[string]string{"state":"approved"});return}
 var revoked int64
 e=tx.QueryRow("SELECT revoked FROM devices WHERE id=?",d.Device).Scan(&revoked)
 if e==nil&&revoked==0{http.Error(w,"device already bound",409);return}
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){fail();return}
 expiry:=now+180;if exp<expiry{expiry=exp}
 grant,e:=randomHex(32);if e!=nil{fail();return}
 env,e:=sealPair(d,pairPayload{a.requestOrigin(r),grant,d.Device,d.Nonce,expiry});if e!=nil{http.Error(w,"invalid pairing key",400);return}
 raw,e:=json.Marshal(env);if e!=nil{fail();return}
 if _,e=tx.Exec("DELETE FROM pair_grants WHERE expires<=?",now);e!=nil{fail();return}
 if _,e=tx.Exec("INSERT INTO pair_grants(grant_hash,device_id,nonce,expires) VALUES(?,?,?,?)",hashHex([]byte(grant)),d.Device,d.Nonce,expiry);e!=nil{fail();return}
 if _,e=tx.Exec("UPDATE pair_sessions SET envelope=? WHERE nonce=?",raw,d.Nonce);e!=nil{fail();return}
 if e=tx.Commit();e!=nil{fail();return}
 writeJSON(w,map[string]string{"state":"approved"})
}
