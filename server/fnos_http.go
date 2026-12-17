package main

import (
 "context"
 "errors"
 "net"
 "net/http"
 "net/url"
 "os"
 "strconv"
 "strings"
 "time"
)
type fnosOriginKey struct{}
func fnosStoredOrigin(origin string) bool {
 u,e:=url.Parse(origin)
 if e!=nil||u.Host==""||u.User!=nil||u.Path!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.Opaque!=""||u.Host!=strings.ToLower(u.Host){return false}
 if u.Scheme=="https"{return validOrigin(origin)}
 ip:=net.ParseIP(u.Hostname())
 return u.Scheme=="http"&&ip!=nil&&ip.IsPrivate()&&u.Port()!=""
}
func fnosRequestOrigin(r *http.Request)(string,error){
 if strings.ContainsAny(r.Host,"/\\@?#%")||r.Host!=strings.ToLower(r.Host){return "",errors.New("invalid host")}
 if trustedHTTPSProxy(r){
  origin:="https://"+r.Host
  if fnosStoredOrigin(origin){return origin,nil}
  return "",errors.New("invalid HTTPS origin")
 }
 for _,name:=range []string{"Forwarded","X-Forwarded-Proto","X-Scheme","X-Forwarded-Host"}{
  if len(r.Header.Values(name))!=0{return "",errors.New("untrusted proxy")}
 }
 if r.TLS!=nil{return "",errors.New("unexpected TLS transport")}
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 if e!=nil{return "",errors.New("invalid peer")}
 ip:=net.ParseIP(peer)
 if ip==nil||!ip.IsPrivate(){return "",errors.New("private LAN required")}
 local,ok:=r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
 host,port,e:=net.SplitHostPort(r.Host)
 if !ok||e!=nil||local.IP==nil||!local.IP.IsPrivate()||!local.IP.Equal(net.ParseIP(host))||port!=strconv.Itoa(local.Port){return "",errors.New("NAS IP and port required")}
 origin:="http://"+r.Host
 if !fnosStoredOrigin(origin){return "",errors.New("invalid LAN origin")}
 return origin,nil
}
func newWebProduction(s *store,origin string)(*productionHandler,error){
 if !fnosStorageEnabled(){return newProduction(s,origin,true)}
 if !fnosStoredOrigin(origin){return nil,errors.New("invalid NAS origin")}
 u,_:=url.Parse(origin)
 a:=&api{s:s,origin:origin,production:true,maxUploadBytes:liveMaxAudio,nas:true}
 p:=&pwaFixture{fixture:&restrictedFixture{a:a},origin:origin}
 return &productionHandler{a,p,u.Host,true,make(chan struct{},64)},nil
}
func (a *api) requestOrigin(r *http.Request)string{
 if a.nas { if origin,ok:=r.Context().Value(fnosOriginKey{}).(string);ok{return origin};return "" }
 return a.origin
}
func (a *api) lanHTTP(r *http.Request)bool{return a.nas&&strings.HasPrefix(a.requestOrigin(r),"http://")}
func (a *api) cookieName(r *http.Request)string{if a.lanHTTP(r){return "sogoupromise_lan_session"};return "__Host-e1_session"}
func (a *api) sessionHash(r *http.Request,token string)string{
 if a.lanHTTP(r){return hashHex([]byte("sogoupromise-lan-session-v1:\x00"+a.requestOrigin(r)+"\x00"+token))}
 return hashHex([]byte(token))
}
func (a *api) sessionDuration(r *http.Request)time.Duration{if a.lanHTTP(r){return 12*time.Hour};return sessionLifetime}
func fnosSetupCode() string {return os.Getenv("SOGOU_FNOS_SETUP_CODE")}
func fnosContext(r *http.Request,origin string)*http.Request{return r.WithContext(context.WithValue(r.Context(),fnosOriginKey{},origin))}

func fnosLocalHealthHost(r *http.Request) bool {
 local,ok:=r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
 return ok&&local.IP.IsLoopback()&&r.Host==local.String()
}
