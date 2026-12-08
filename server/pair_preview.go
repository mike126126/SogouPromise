package main

import (
 "bytes"
 "context"
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/json"
 "encoding/pem"
 "errors"
 "fmt"
 "io"
 "math/big"
 "net"
 "net/http"
 "net/url"
 "os"
 "os/signal"
 "path/filepath"
 "strings"
 "syscall"
 "time"
)

type fixtureConfig struct{
 Origin string `json:"origin"`
 MacIP string `json:"mac_ip"`
 E1IP string `json:"e1_ip"`
 Password string `json:"fixture_password"`
}
const fixtureAdmin="fixture-admin"
func privateIPv4(s string)bool{ip:=net.ParseIP(s);return ip!=nil&&ip.To4()!=nil&&ip.String()==s&&ip.IsPrivate()}
func makeLANTLS(ip string)(tls.Certificate,[]byte,error){
 return makePreviewTLS(ip,3*time.Hour,"E1 pairing preview CA "+time.Now().Format("20060102-150405"))
}
func makePreviewTLS(ip string,validity time.Duration,name string)(tls.Certificate,[]byte,error){
 var cert tls.Certificate
 caKey,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil{return cert,nil,e}
 leafKey,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil{return cert,nil,e}
 now:=time.Now()
 ca:=&x509.Certificate{SerialNumber:big.NewInt(1),Subject:pkix.Name{CommonName:name},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(validity),BasicConstraintsValid:true,IsCA:true,KeyUsage:x509.KeyUsageCertSign|x509.KeyUsageDigitalSignature}
 caDER,e:=x509.CreateCertificate(rand.Reader,ca,ca,&caKey.PublicKey,caKey);if e!=nil{return cert,nil,e}
 leaf:=&x509.Certificate{SerialNumber:big.NewInt(2),Subject:pkix.Name{CommonName:"E1 pairing preview server"},NotBefore:ca.NotBefore,NotAfter:ca.NotAfter,IPAddresses:[]net.IP{net.ParseIP(ip)},KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
 leafDER,e:=x509.CreateCertificate(rand.Reader,leaf,ca,&leafKey.PublicKey,caKey);if e!=nil{return cert,nil,e}
 keyDER,e:=x509.MarshalECPrivateKey(leafKey);if e!=nil{return cert,nil,e}
 caPEM:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:caDER})
 certPEM:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:leafDER})
 keyPEM:=pem.EncodeToMemory(&pem.Block{Type:"EC PRIVATE KEY",Bytes:keyDER})
 cert,e=tls.X509KeyPair(append(certPEM,caPEM...),keyPEM);return cert,caPEM,e
}
func pairBytes(format string)[]byte{
 n:=chunkSize*2+123;seed:=byte(0x5a)
 if format=="wav"{n=chunkSize+97;seed=0xa5}
 b:=make([]byte,n);for i:=range b{b[i]=byte(i%251)^seed};return b
}
func fixtureID(dev,format string)uploadIdentity{
 data:=pairBytes(format)
 rec:=hashHex([]byte(dev+"\x00"+"1"+"\x00"+"synthetic-pair-fixture-v1"))
 return uploadIdentity{1,dev,rec,format,int64(len(data)),hashHex(data)}
}
// Strict wrapper around the real Server 01 API: only known synthetic asset
// identity and bytes can cross the test listener. No real audio can be accepted.
type restrictedFixture struct{a *api; mac,e1 string}
func(h *restrictedFixture)ServeHTTP(w http.ResponseWriter,r *http.Request){
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 if e!=nil||(peer!=h.mac&&peer!=h.e1){http.Error(w,"preview peer rejected",403);return}
 if strings.HasPrefix(r.URL.Path,"/v1/admin/")&&peer!=h.mac{http.Error(w,"preview administrator peer rejected",403);return}
 if strings.HasPrefix(r.URL.Path,"/v1/uploads/"){
  if peer!=h.e1{http.Error(w,"preview upload peer rejected",403);return}
  action:=strings.TrimPrefix(r.URL.Path,"/v1/uploads/")
  limit:=int64(16384);if action=="chunk"{limit=chunkSize}
  raw,e:=io.ReadAll(io.LimitReader(r.Body,limit+1));if e!=nil||int64(len(raw))>limit{http.Error(w,"fixture body too large",400);return}
  r.Body=io.NopCloser(bytes.NewReader(raw))
  c,e:=decodeUploadRequest(w,r,action);id:=c.uploadIdentity
  if e!=nil||!validUpload(id)||id!=fixtureID(id.Device,id.Format){http.Error(w,"only synthetic fixture identity accepted",400);return}
  if action=="chunk"{
   data:=pairBytes(id.Format);n:=int64(len(c.Data))
   if c.Offset<0||c.Offset>id.Bytes||n<=0||n>id.Bytes-c.Offset||!bytes.Equal(c.Data,data[c.Offset:c.Offset+n]){http.Error(w,"only synthetic fixture bytes accepted",400);return}
  }
  r.Body=io.NopCloser(bytes.NewReader(raw))
 }
 h.a.ServeHTTP(w,r)
}
func writePrivateJSON(path string,v any)error{
 b,e:=json.Marshal(v);if e!=nil{return e}
 f,e:=os.CreateTemp(filepath.Dir(path),".preview-");if e!=nil{return e}
 n:=f.Name();defer os.Remove(n)
 if _,e=f.Write(b);e!=nil{f.Close();return e}
 if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e};return os.Rename(n,path)
}
func readPrivateJSON(path string,v any)error{
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>16384{return errors.New("private preview file unavailable")}
 raw,e:=os.ReadFile(path);if e!=nil{return e};return json.Unmarshal(raw,v)
}
func readFixtureConfig(dir string)(fixtureConfig,error){
 var cfg fixtureConfig
 e:=readPrivateJSON(filepath.Join(dir,"fixture-config.json"),&cfg);if e!=nil{return cfg,e}
 u,e:=url.Parse(cfg.Origin)
 if e!=nil||!validOrigin(cfg.Origin)||u.Hostname()!=cfg.MacIP||!privateIPv4(cfg.MacIP)||!privateIPv4(cfg.E1IP)||cfg.MacIP==cfg.E1IP||!validPassword(cfg.Password){return cfg,errors.New("invalid private fixture config")}
 return cfg,nil
}
func runPairServer(dir,mac,e1 string,out io.Writer,browser bool)error{
 if !privateIPv4(mac)||!privateIPv4(e1)||mac==e1{return errors.New("distinct private IPv4s required")}
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return errors.New("private fixture directory required")}
 dbDir:=filepath.Join(dir,"db");if e=os.Mkdir(dbDir,0700);e!=nil{return e}
 s,e:=openStore(dbDir);if e!=nil{return e};defer s.close()
 if e=s.assertWAL();e!=nil{return e}
 rnd,e:=randomHex(16);if e!=nil{return e}
 password:="Preview-A1!"+rnd
 if e=s.setAdmin(fixtureAdmin,password,false);e!=nil{return e}
 cert,ca,e:=makeLANTLS(mac);if e!=nil{return e}
 ln,e:=net.Listen("tcp4",net.JoinHostPort(mac,"0"));if e!=nil{return e};defer ln.Close()
 cfg:=fixtureConfig{"https://"+ln.Addr().String(),mac,e1,password}
 a,e:=newAPI(s,cfg.Origin);if e!=nil{return e}
 var handler http.Handler=&restrictedFixture{a,mac,e1}
 if browser{handler,e=newPWA(a,mac,e1);if e!=nil{return e}}
 srv:=&http.Server{Handler:handler,TLSConfig:&tls.Config{MinVersion:tls.VersionTLS12,Certificates:[]tls.Certificate{cert}},ReadHeaderTimeout:5*time.Second,ReadTimeout:20*time.Second,WriteTimeout:20*time.Second,IdleTimeout:10*time.Second,MaxHeaderBytes:8192}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 done:=make(chan error,1);go func(){done<-srv.Serve(tls.NewListener(ln,srv.TLSConfig))}()
 defer srv.Close()
 if e=os.WriteFile(filepath.Join(dir,"ca.pem"),ca,0600);e!=nil{return e}
 if browser{block,_:=pem.Decode(ca);if block==nil{return errors.New("missing test CA")};if e=os.WriteFile(filepath.Join(dir,"preview-ca.cer"),block.Bytes,0600);e!=nil{return e}}
 if e=writePrivateJSON(filepath.Join(dir,"fixture-config.json"),cfg);e!=nil{return e}
 fmt.Fprintln(out,"PAIR_SERVER_READY; SQLite WAL; private TLS fixture")
 duration:=240*time.Second;if browser{duration=2*time.Hour};timer:=time.NewTimer(duration);defer timer.Stop()
 select{
 case e=<-done:if e!=nil&&!errors.Is(e,http.ErrServerClosed){return e}
 case <-timer.C:return errors.New("fixture server timed out")
 case <-ctx.Done():
 }
 shutdown,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 return srv.Shutdown(shutdown)
}
func clientFromFixture(dir string,cfg fixtureConfig)(*http.Client,error){
 ca,e:=os.ReadFile(filepath.Join(dir,"ca.pem"));if e!=nil{return nil,e}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(ca){return nil,errors.New("invalid fixture root")}
 dial:=&net.Dialer{Timeout:6*time.Second,LocalAddr:&net.TCPAddr{IP:net.ParseIP(cfg.MacIP).To4()}}
 return &http.Client{Transport:&http.Transport{DialContext:dial.DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12,RootCAs:roots},TLSHandshakeTimeout:8*time.Second},Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}},nil
}
func jsonPost(c *http.Client,endpoint string,v any,cookie *http.Cookie,csrf string,want int,out any)(*http.Response,error){
 raw,e:=json.Marshal(v);if e!=nil{return nil,e}
 req,e:=http.NewRequest("POST",endpoint,bytes.NewReader(raw));if e!=nil{return nil,e}
 req.Header.Set("Content-Type","application/json")
 if cookie!=nil{req.AddCookie(cookie)}
 if csrf!=""{req.Header.Set("X-CSRF-Token",csrf)}
 resp,e:=c.Do(req);if e!=nil{return nil,errors.New("preview network request failed")}
 defer resp.Body.Close()
 b,e:=io.ReadAll(io.LimitReader(resp.Body,16385));if e!=nil||len(b)>16384{return nil,errors.New("preview response invalid")}
 if resp.StatusCode!=want{return nil,fmt.Errorf("preview HTTP %d, expected %d",resp.StatusCode,want)}
 if out!=nil{if e=json.Unmarshal(b,out);e!=nil{return nil,e}}
 return resp,nil
}
func fixtureLogin(c *http.Client,cfg fixtureConfig)(*http.Cookie,string,error){
 var v map[string]string
 r,e:=jsonPost(c,cfg.Origin+"/v1/admin/login",loginRequest{fixtureAdmin,cfg.Password},nil,"",200,&v)
 if e!=nil{return nil,"",e}
 cookies:=r.Cookies()
 if len(cookies)!=1||!validHex(v["csrf_token"],32)||!cookies[0].Secure||!cookies[0].HttpOnly{return nil,"",errors.New("invalid administrator session")}
 return cookies[0],v["csrf_token"],nil
}
func relayPair(dir,descriptor string,out io.Writer)error{
 cfg,e:=readFixtureConfig(dir);if e!=nil{return e}
 var d pairDescriptor
 if e=readPrivateJSON(descriptor,&d);e!=nil||!validDescriptor(d){return errors.New("invalid scanned pairing descriptor")}
 u,e:=url.Parse(d.LAN);if e!=nil||u.Hostname()!=cfg.E1IP{return errors.New("descriptor does not match expected E1 Wi-Fi peer")}
 c,e:=clientFromFixture(dir,cfg);if e!=nil{return e};defer c.CloseIdleConnections()
 cookie,csrf,e:=fixtureLogin(c,cfg);if e!=nil{return e}
 var env pairEnvelope
 if _,e=jsonPost(c,cfg.Origin+"/v1/admin/pair/grant",d,cookie,csrf,200,&env);e!=nil{return e}
 // Simulate the PWA's local encrypted-envelope handoff. No plaintext token,
 // admin password, grant, or server URL is included in this HTTP request.
 dial:=&net.Dialer{Timeout:6*time.Second,LocalAddr:&net.TCPAddr{IP:net.ParseIP(cfg.MacIP).To4()}}
 local:=&http.Client{Transport:&http.Transport{DialContext:dial.DialContext},Timeout:10*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 defer local.CloseIdleConnections()
 bad:=env
 box:=[]byte(bad.Ciphertext);if len(box)<2{return errors.New("empty encrypted envelope")}
 if box[len(box)-1]=='0'{box[len(box)-1]='1'}else{box[len(box)-1]='0'};bad.Ciphertext=string(box)
 endpoint:=d.LAN+"/v1/pair/envelope"
 if _,e=jsonPost(local,endpoint,bad,nil,"",403,nil);e!=nil{return e}
 if _,e=jsonPost(local,endpoint,env,nil,"",202,nil);e!=nil{return e}
 if e=writePrivateJSON(filepath.Join(dir,"device.json"),map[string]string{"device_id":d.Device});e!=nil{return e}
 fmt.Fprintln(out,"PASS: Mac simulated authenticated PWA scan; altered envelope rejected; encrypted envelope delivered over Wi-Fi")
 return nil
}
func deviceFromFixture(dir string)(string,error){
 var m map[string]string
 if e:=readPrivateJSON(filepath.Join(dir,"device.json"),&m);e!=nil||!validHex(m["device_id"],16){return "",errors.New("preview device reference unavailable")}
 return m["device_id"],nil
}
func revokeFixture(dir string,out io.Writer)error{
 cfg,e:=readFixtureConfig(dir);if e!=nil{return e}
 dev,e:=deviceFromFixture(dir);if e!=nil{return e}
 c,e:=clientFromFixture(dir,cfg);if e!=nil{return e};defer c.CloseIdleConnections()
 cookie,csrf,e:=fixtureLogin(c,cfg);if e!=nil{return e}
 var reply map[string]bool
 if _,e=jsonPost(c,cfg.Origin+"/v1/admin/devices/revoke",map[string]string{"device_id":dev},cookie,csrf,200,&reply);e!=nil{return e}
 if !reply["revoked"]{return errors.New("revocation not acknowledged")}
 fmt.Fprintln(out,"PASS: Mac administrator revoked synthetic device")
 return nil
}
func inspectFixture(dir string,out io.Writer)error{
 dev,e:=deviceFromFixture(dir);if e!=nil{dev=""}
 s,e:=openStore(filepath.Join(dir,"db"));if e!=nil{return e};defer s.close()
 if e=s.assertWAL();e!=nil{return e}
 if dev==""{if e=s.db.QueryRow("SELECT id FROM devices LIMIT 1").Scan(&dev);e!=nil||!validHex(dev,16){return errors.New("fixture device unavailable")}}
 var tokenHash string;var revoked int64;var devices,objects int
 if e=s.db.QueryRow("SELECT token_hash,revoked FROM devices WHERE id=?",dev).Scan(&tokenHash,&revoked);e!=nil||!validHex(tokenHash,32)||revoked<=0{return errors.New("durable revoked device missing")}
 if e=s.db.QueryRow("SELECT count(*) FROM devices").Scan(&devices);e!=nil||devices!=1{return errors.New("unexpected fixture device count")}
 if e=s.db.QueryRow("SELECT count(*) FROM uploads WHERE receipt<>''").Scan(&objects);e!=nil||objects!=2{return errors.New("unexpected fixture object count")}
 for _,f:=range []string{"mp3","wav"}{
  id:=fixtureID(dev,f);r,e:=s.uploadStatus(id)
  if e!=nil||!r.Verified||r.Offset!=id.Bytes||!verifyObject(s.objectPath(id),id.Bytes,id.SHA){return fmt.Errorf("verified %s asset missing after database reopen",f)}
  fmt.Fprintf(out,"PASS: reopened SQLite %s asset, durable receipt, disk SHA256; bytes=%d\n",f,id.Bytes)
 }
 fmt.Fprintln(out,"PASS: MAC_PAIR_DATABASE_VERIFIED; revoked device and verified recordings retained")
 return nil
}
