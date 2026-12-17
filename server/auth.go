package main

import (
 "crypto/pbkdf2"
 "crypto/sha256"
 "crypto/subtle"
 "database/sql"
 "encoding/hex"
 "errors"
 "net/http"
 "strings"
 "time"
 "unicode"
)

const passwordIterations=600000
const sessionLifetime=365*24*time.Hour
func validPassword(p string)bool{
 if len(p)<12||len(p)>128{return false}
 var upper,lower,digit,symbol bool
 for _,r:=range p{
  switch{case unicode.IsUpper(r):upper=true;case unicode.IsLower(r):lower=true;case unicode.IsDigit(r):digit=true;case unicode.IsPunct(r)||unicode.IsSymbol(r):symbol=true}
 }
 return upper&&lower&&digit&&symbol
}
func passwordHash(password,salt string)(string,error){
 raw,e:=hex.DecodeString(salt);if e!=nil||len(raw)!=16{return "",errors.New("invalid password salt")}
 b,e:=pbkdf2.Key(sha256.New,password,raw,passwordIterations,32);return hex.EncodeToString(b),e
}
func(s *store)setAdmin(username,password string,reset bool)error{
 if !validPassword(password){return errors.New("password needs >=12 bytes, uppercase, lowercase, digit and symbol")}
 if strings.TrimSpace(username)!=username||len(username)==0||len(username)>64{return errors.New("invalid username")}
 salt,e:=randomHex(16);if e!=nil{return e}
 hash,e:=passwordHash(password,salt);if e!=nil{return e}
 s.mu.Lock();defer s.mu.Unlock()
 tx,e:=s.db.Begin();if e!=nil{return e};defer tx.Rollback()
 if reset{
  res,e:=tx.Exec("UPDATE admin SET salt=?,password_hash=? WHERE id=1 AND username=?",salt,hash,username);if e!=nil{return e}
  n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("administrator not found")}
  if _,e=tx.Exec("DELETE FROM sessions");e!=nil{return e}
 }else{
  if _,e=tx.Exec("INSERT INTO admin(id,username,salt,password_hash) VALUES(1,?,?,?)",username,salt,hash);e!=nil{return errors.New("administrator already exists or initialization failed")}
 }
 return tx.Commit()
}
func(s *store)checkPassword(username,password string)bool{
 if len(password)>128{return false}
 var u,salt,want string
 e:=s.db.QueryRow("SELECT username,salt,password_hash FROM admin WHERE id=1").Scan(&u,&salt,&want)
 if e!=nil{return false}
 got,e:=passwordHash(password,salt)
 return e==nil&&subtle.ConstantTimeCompare([]byte(got),[]byte(want))==1&&u==username
}
type loginRequest struct{Username string `json:"username"`; Password string `json:"password"`}
func(a *api)login(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 if o:=r.Header.Get("Origin");o!=""&&o!=a.requestOrigin(r){http.Error(w,"origin rejected",403);return}
 var req loginRequest
 if readJSON(w,r,&req)!=nil{http.Error(w,"invalid login",400);return}
 // Globally bounded login attempts suit a single-admin preview; no user-registration endpoint.
 a.loginMu.Lock();defer a.loginMu.Unlock()
 now:=time.Now()
 if now.After(a.loginUntil){a.loginFailures=0;a.loginUntil=now.Add(time.Minute)}
 if a.loginFailures>=5{http.Error(w,"too many login attempts",429);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.s.checkPassword(req.Username,req.Password){a.loginFailures++;http.Error(w,"invalid credentials",401);return}
 token,e:=randomHex(32);if e!=nil{http.Error(w,"session failed",500);return}
 csrf,e:=randomHex(32);if e!=nil{http.Error(w,"session failed",500);return}
 if a.production{csrf=sessionCSRF(token)}
 exp:=now.Add(a.sessionDuration(r))
 if _,e=a.s.db.Exec("DELETE FROM sessions WHERE expires<=?",now.Unix());e!=nil{http.Error(w,"session failed",500);return}
 if _,e=a.s.db.Exec("INSERT INTO sessions(token_hash,csrf_hash,expires) VALUES(?,?,?)",a.sessionHash(r,token),hashHex([]byte(csrf)),exp.Unix());e!=nil{http.Error(w,"session failed",500);return}
 a.loginFailures=0
 http.SetCookie(w,&http.Cookie{Name:a.cookieName(r),Value:token,Path:"/",Secure:!a.lanHTTP(r),HttpOnly:true,SameSite:http.SameSiteStrictMode,Expires:exp})
 writeJSON(w,map[string]string{"csrf_token":csrf})
}
func(a *api)adminOK(r *http.Request,mutate bool)bool{
 c,e:=r.Cookie(a.cookieName(r));if e!=nil||!validHex(c.Value,32){return false}
 var csrf string;var expiry int64
 if e=a.s.db.QueryRow("SELECT csrf_hash,expires FROM sessions WHERE token_hash=?",a.sessionHash(r,c.Value)).Scan(&csrf,&expiry);e!=nil||expiry<=time.Now().Unix(){return false}
 if mutate{
  if o:=r.Header.Get("Origin");o!=""&&o!=a.requestOrigin(r){return false}
  v:=r.Header.Get("X-CSRF-Token");if !validHex(v,32)||subtle.ConstantTimeCompare([]byte(hashHex([]byte(v))),[]byte(csrf))!=1{return false}
 }
 return true
}
func(s *store)deviceOK(r *http.Request,id string)bool{
 token,ok:=strings.CutPrefix(r.Header.Get("Authorization"),"Bearer ")
 if !ok||!validHex(token,32)||!validHex(id,16)||id==importNamespace{return false}
 var hash string;var revoked int64
 if e:=s.db.QueryRow("SELECT token_hash,revoked FROM devices WHERE id=?",id).Scan(&hash,&revoked);e!=nil||revoked!=0{return false}
 return subtle.ConstantTimeCompare([]byte(hashHex([]byte(token))),[]byte(hash))==1
}
func(a *api)grant(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var d pairDescriptor
 if readJSON(w,r,&d)!=nil||!validDescriptor(d)||d.Version!=1{http.Error(w,"invalid pairing code",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.adminOK(r,true){http.Error(w,"administrator required",403);return}
 var revoked int64
 e:=a.s.db.QueryRow("SELECT revoked FROM devices WHERE id=?",d.Device).Scan(&revoked)
 if e==nil&&revoked==0{http.Error(w,"device already bound",409);return}
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){http.Error(w,"database unavailable",500);return}
 grant,e:=randomHex(32);if e!=nil{http.Error(w,"grant failed",500);return}
 expiry:=time.Now().Add(3*time.Minute).Unix()
 p:=pairPayload{a.requestOrigin(r),grant,d.Device,d.Nonce,expiry}
 env,e:=sealPair(d,p);if e!=nil{http.Error(w,"invalid pairing key",400);return}
 if _,e=a.s.db.Exec("DELETE FROM pair_grants WHERE expires<=?",time.Now().Unix());e!=nil{http.Error(w,"grant failed",500);return}
 if _,e=a.s.db.Exec("INSERT INTO pair_grants(grant_hash,device_id,nonce,expires) VALUES(?,?,?,?)",hashHex([]byte(grant)),d.Device,d.Nonce,expiry);e!=nil{http.Error(w,"grant failed",500);return}
 writeJSON(w,env)
}
type enrollRequest struct{
 Device string `json:"device_id"`
 Nonce string `json:"nonce"`
 Grant string `json:"grant"`
 TokenHash string `json:"token_hash"`
}
func(a *api)enroll(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var req enrollRequest
 if readJSON(w,r,&req)!=nil||!validHex(req.Device,16)||req.Device==importNamespace||!validHex(req.Nonce,16)||!validHex(req.Grant,32)||!validHex(req.TokenHash,32){http.Error(w,"invalid enrollment",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 tx,e:=a.s.db.Begin();if e!=nil{http.Error(w,"enrollment unavailable",500);return};defer tx.Rollback()
 var dev,nonce,used string;var exp int64
 if e=tx.QueryRow("SELECT device_id,nonce,expires,used_token_hash FROM pair_grants WHERE grant_hash=?",hashHex([]byte(req.Grant))).Scan(&dev,&nonce,&exp,&used);e!=nil||dev!=req.Device||nonce!=req.Nonce||exp<=time.Now().Unix(){http.Error(w,"invalid or expired grant",403);return}
 var existing string;var revoked int64
 e=tx.QueryRow("SELECT token_hash,revoked FROM devices WHERE id=?",dev).Scan(&existing,&revoked)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){http.Error(w,"enrollment unavailable",500);return}
 if used!=""{
  if used!=req.TokenHash||existing!=used||revoked!=0{http.Error(w,"grant already used",409);return}
  // A lost enrollment response can be retried with the identical device token hash.
  writeJSON(w,map[string]any{"device_id":dev,"bound":true});return
 }
 if e==nil&&revoked==0{http.Error(w,"already bound",409);return}
 if _,e=tx.Exec("INSERT INTO devices(id,token_hash,created,revoked) VALUES(?,?,?,0) ON CONFLICT(id) DO UPDATE SET token_hash=excluded.token_hash,revoked=0 WHERE devices.revoked<>0",dev,req.TokenHash,time.Now().Unix());e!=nil{http.Error(w,"enrollment conflict",409);return}
 if _,e=tx.Exec("UPDATE pair_grants SET used_token_hash=? WHERE grant_hash=?",req.TokenHash,hashHex([]byte(req.Grant)));e!=nil{http.Error(w,"enrollment unavailable",500);return}
 if e=tx.Commit();e!=nil{http.Error(w,"enrollment unavailable",500);return}
 writeJSON(w,map[string]any{"device_id":dev,"bound":true})
}
func(a *api)revoke(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var v struct{Device string `json:"device_id"`}
 if readJSON(w,r,&v)!=nil||!validHex(v.Device,16){http.Error(w,"invalid device",400);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.adminOK(r,true){http.Error(w,"administrator required",403);return}
 tx,e:=a.s.db.Begin();if e!=nil{http.Error(w,"revocation unavailable",500);return};defer tx.Rollback()
 res,e:=tx.Exec("UPDATE devices SET revoked=? WHERE id=? AND revoked=0",time.Now().Unix(),v.Device)
 if e!=nil{http.Error(w,"revocation failed",500);return};n,e:=res.RowsAffected();if e!=nil||n!=1{http.Error(w,"device not active",404);return}
 if _,e=tx.Exec("DELETE FROM pair_grants WHERE device_id=?",v.Device);e!=nil{http.Error(w,"revocation failed",500);return}
 if e=cancelLibraryCommands(tx,v.Device);e!=nil{http.Error(w,"revocation failed",500);return}
 if _,e=tx.Exec("DELETE FROM pair_sessions WHERE device_id=?",v.Device);e!=nil{http.Error(w,"revocation failed",500);return}
 if e=tx.Commit();e!=nil{http.Error(w,"revocation failed",500);return}
 writeJSON(w,map[string]bool{"revoked":true})
}
