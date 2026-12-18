package main

import(
 "bytes"
 "embed"
 "errors"
 "image"
 _ "image/jpeg"
 _ "image/png"
 "io"
 "io/fs"
 "net"
 "net/http"
 "strings"
 "github.com/makiuchi-d/gozxing"
 "github.com/makiuchi-d/gozxing/qrcode"
)
//go:embed web/*
var pwaAssets embed.FS

type pwaFixture struct{fixture *restrictedFixture; static http.Handler; origin string}

func newPWA(a *api,mac,e1 string)(*pwaFixture,error){
 assets,e:=fs.Sub(pwaAssets,"web");if e!=nil{return nil,e}
 return &pwaFixture{fixture:&restrictedFixture{a:a,mac:mac,e1:e1},static:http.FileServer(http.FS(assets)),origin:a.origin},nil
}
func browserPeer(r *http.Request)bool{
 p,_,e:=net.SplitHostPort(r.RemoteAddr);return e==nil&&privateIPv4(p)
}
func(p *pwaFixture)ServeHTTP(w http.ResponseWriter,r *http.Request){
 if r.TLS==nil||!browserPeer(r){http.Error(w,"private HTTPS preview only",403);return}
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("X-Frame-Options","DENY")
 w.Header().Set("Permissions-Policy","camera=(self), microphone=(), geolocation=()")
 w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
 if strings.HasPrefix(r.URL.Path,"/v1/uploads/")||r.URL.Path=="/v1/devices/enroll"||r.URL.Path=="/v2/pair/start"||r.URL.Path=="/v2/pair/poll"||r.URL.Path=="/v2/pair/cancel"||r.URL.Path=="/v2/device/status"||r.URL.Path=="/v2/device/unbind"{
  peer,_,_:=net.SplitHostPort(r.RemoteAddr)
  if peer!=p.fixture.e1{http.Error(w,"fixture device peer rejected",403);return}
  p.fixture.ServeHTTP(w,r);return
 }
 peer,_,_:=net.SplitHostPort(r.RemoteAddr)
 if peer==p.fixture.e1{http.Error(w,"browser peer rejected",403);return}
 if r.Method!="GET"&&r.Header.Get("Origin")!=p.origin{http.Error(w,"browser origin rejected",403);return}
 switch r.URL.Path{
 case "/v1/admin/devices":p.devices(w,r)
 case "/v1/admin/pair/decode":p.decode(w,r)
 case "/v1/admin/pair/text":p.text(w,r)
 case "/v1/admin/login","/v2/admin/pair/approve","/v1/admin/devices/revoke":p.fixture.a.ServeHTTP(w,r)
 case "/v1/admin/logout":p.logout(w,r)
 case "/","/index.html","/app.js","/style.css","/manifest.webmanifest","/sw.js","/icon-192.png","/icon-512.png":
  if r.Method!="GET"{http.Error(w,"method rejected",405);return}
  p.static.ServeHTTP(w,r)
 default:http.NotFound(w,r)
 }
}
type deviceView struct{ID string `json:"device_id"`; Created int64 `json:"created"`; Revoked int64 `json:"revoked"`; Assets int `json:"verified_assets"`; Model string `json:"model"`}
func(p *pwaFixture)devices(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{http.Error(w,"method rejected",405);return}
 a:=p.fixture.a;a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.adminOK(r,false){http.Error(w,"login required",401);return}
 rows,e:=a.s.db.Query("SELECT d.id,d.created,d.revoked,(SELECT count(*) FROM uploads u WHERE u.device_id=d.id AND u.receipt<>'') ,COALESCE((SELECT model FROM device_models m WHERE m.device_id=d.id),'E1') FROM devices d WHERE d.id<>'00000000000000000000000000000000' ORDER BY d.created DESC,d.id")
 if e!=nil{http.Error(w,"database unavailable",500);return};defer rows.Close()
 out:=[]deviceView{}
 for rows.Next(){var d deviceView;if e=rows.Scan(&d.ID,&d.Created,&d.Revoked,&d.Assets,&d.Model);e!=nil{http.Error(w,"database unavailable",500);return};out=append(out,d)}
 if rows.Err()!=nil{http.Error(w,"database unavailable",500);return}
 writeJSON(w,out)
}
func decodeQRImage(raw []byte)(string,error){
 cfg,_,e:=image.DecodeConfig(bytes.NewReader(raw))
 if e!=nil||cfg.Width<20||cfg.Height<20||cfg.Width>1600||cfg.Height>1600{return "",errors.New("invalid QR image")}
 img,_,e:=image.Decode(bytes.NewReader(raw));if e!=nil{return "",e}
 bb,e:=gozxing.NewBinaryBitmapFromImage(img);if e!=nil{return "",e}
 result,e:=qrcode.NewQRCodeReader().Decode(bb,map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER:true})
 if e!=nil||result==nil {
  // A pristine E1 bitmap can still defeat the perspective detector because
  // 224 pixels is not an integer multiple of the number of QR modules.
  // Decode its actual sampled modules rather than retrying with another QR.
  return decodeE1Grid(img)
 }
 text:=result.GetText()
 if _,e=expandDescriptor(text);e!=nil{return "",e}
 return text,nil
}
func(p *pwaFixture)decode(w http.ResponseWriter,r *http.Request){
 a:=p.fixture.a
 a.s.mu.Lock();ok:=a.adminOK(r,true);a.s.mu.Unlock()
 if !ok{http.Error(w,"login required",403);return}
 if r.Method!="POST"||r.Header.Get("Content-Type")!="application/octet-stream"{http.Error(w,"invalid QR image request",400);return}
 raw,e:=io.ReadAll(http.MaxBytesReader(w,r.Body,2<<20));if e!=nil{http.Error(w,"image too large",400);return}
 txt,e:=decodeQRImage(raw);if e!=nil{http.Error(w,"not an E1 QR code",422);return}
 // Do not store, log, or send images to third parties.
 d,e:=expandDescriptor(txt);if e!=nil{http.Error(w,"invalid QR code",422);return};writeJSON(w,d)
}
func(p *pwaFixture)logout(w http.ResponseWriter,r *http.Request){
 a:=p.fixture.a
 if r.Method!="POST"{http.Error(w,"method rejected",405);return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 if !a.adminOK(r,true){http.Error(w,"login required",403);return}
 c,_:=r.Cookie(a.cookieName(r))
 if _,e:=a.s.db.Exec("DELETE FROM sessions WHERE token_hash=?",a.sessionHash(r,c.Value));e!=nil{http.Error(w,"database unavailable",500);return}
 http.SetCookie(w,&http.Cookie{Name:a.cookieName(r),Value:"",Path:"/",Secure:!a.lanHTTP(r),HttpOnly:true,SameSite:http.SameSiteStrictMode,MaxAge:-1});writeJSON(w,map[string]bool{"logged_out":true})
}
// Browser uses same-origin authenticated v2 approval. Compact descriptor conversion
// is also available from QR image decoding; the decoded payload is never cached.

func(p *pwaFixture)text(w http.ResponseWriter,r *http.Request){
 a:=p.fixture.a
 a.s.mu.Lock();ok:=a.adminOK(r,true);a.s.mu.Unlock()
 if !ok{http.Error(w,"login required",403);return}
 if r.Method!="POST"{http.Error(w,"method rejected",405);return}
 var req struct{Text string `json:"text"`}
 if readJSON(w,r,&req)!=nil{http.Error(w,"invalid QR text",400);return}
 d,e:=expandDescriptor(strings.TrimSpace(req.Text));if e!=nil{http.Error(w,"not an E1 pairing code",422);return}
 writeJSON(w,d)
}
