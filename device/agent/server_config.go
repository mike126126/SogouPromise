package main

import (
 "errors"
 "net"
 "net/url"
 "os"
 "path/filepath"
 "strconv"
 "strings"
)

// The executable never embeds the deployment address. A configuration
// generation changes on an address change; even A->B->A cannot revive old tokens.
type serverConfig struct {
 Origin string `json:"server_origin"`
 Generation string `json:"generation"`
}

func canonicalServerOrigin(raw string)(string,error){
 u,e:=url.Parse(strings.TrimSpace(raw))
 if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||(u.Path!=""&&u.Path!="/")||u.RawPath!=""||u.Opaque!=""{return "",errors.New("enter an HTTPS server origin without a path, query or credentials")}
 host:=strings.ToLower(u.Hostname())
 if strings.ContainsAny(host,"\r\n\t %")||strings.HasSuffix(u.Host,":"){return "",errors.New("invalid server host")}
 if net.ParseIP(host)==nil{
  if len(host)>253{return "",errors.New("invalid server hostname")}
  for _,label:=range strings.Split(host,"."){
   if len(label)==0||len(label)>63||strings.HasPrefix(label,"-")||strings.HasSuffix(label,"-"){return "",errors.New("invalid server hostname")}
   for _,c:=range label{if !((c>='a'&&c<='z')||(c>='0'&&c<='9')||c=='-'){return "",errors.New("invalid server hostname")}}
  }
 }
 port:=u.Port()
 if port!=""{n,e:=strconv.Atoi(port);if e!=nil||n<1||n>65535{return "",errors.New("invalid server port")};port=strconv.Itoa(n)}
 if port=="443"{port=""}
 if port!=""{host=net.JoinHostPort(host,port)}else if strings.Contains(host,":"){host="["+host+"]"}
 return "https://"+host,nil
}
func loadServerConfig(dir string)(serverConfig,error){
 var cfg serverConfig
 if e:=privateDir(dir);e!=nil{return cfg,e}
 if e:=readPrivate(filepath.Join(dir,"server-config.json"),&cfg);e!=nil{return cfg,e}
 origin,e:=canonicalServerOrigin(cfg.Origin)
 if e!=nil||origin!=cfg.Origin||!validHex(cfg.Generation,16){return cfg,errors.New("invalid server configuration")}
 return cfg,nil
}
func setServerConfig(dir,raw string)(serverConfig,error){
 var cfg serverConfig
 if e:=privateDir(dir);e!=nil{return cfg,e}
 origin,e:=canonicalServerOrigin(raw);if e!=nil{return cfg,e}
 path:=filepath.Join(dir,"server-config.json")
 if _,e=os.Lstat(path);e==nil{
  old,e:=loadServerConfig(dir);if e!=nil{return cfg,e}
  if old.Origin==origin{return old,nil}
 }else if !errors.Is(e,os.ErrNotExist){return cfg,e}
 generation,e:=randomHex(16);if e!=nil{return cfg,e}
 cfg=serverConfig{origin,generation}
 if e=atomicJSON(path,cfg);e!=nil{return serverConfig{},e};return cfg,nil
}
func bindingMatchesConfig(dir string,b savedBinding)error{
 if b.Generation==""{ // legacy isolated LAN fixtures only
  if _,e:=os.Lstat(filepath.Join(dir,"server-config.json"));errors.Is(e,os.ErrNotExist){return nil}
  return errors.New("old fixture binding cannot be used with configured server")
 }
 cfg,e:=loadServerConfig(dir)
 if e!=nil||cfg.Origin!=b.Origin||cfg.Generation!=b.Generation{return errors.New("server address changed; rebind before syncing")}
 return nil
}
