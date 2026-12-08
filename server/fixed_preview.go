package main

import (
 "bytes"
 "context"
 "crypto/tls"
 "crypto/x509"
 "encoding/pem"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "os/signal"
 "path/filepath"
 "syscall"
 "time"
)

const fixedPreviewPort = "18443"
const fixedPreviewDays = 90

// Root key is never serialized. Only the single IP-constrained TLS leaf key
// and its public chain are retained inside the user's private Mac directory.
type fixedIdentity struct {
 Version int `json:"version"`
 MacIP string `json:"mac_ip"`
 Port string `json:"port"`
 Password string `json:"password"`
 CA []byte `json:"ca_pem"`
 Chain []byte `json:"chain_pem"`
 Key []byte `json:"leaf_key_pem"`
}

func newFixedIdentity(mac string)(fixedIdentity,error){
 if !privateIPv4(mac){return fixedIdentity{},errors.New("private Mac IPv4 required")}
 id:=fixedIdentity{Version:1,MacIP:mac,Port:fixedPreviewPort}
 rnd,e:=randomHex(16);if e!=nil{return id,e}
 id.Password="Preview-A1!"+rnd
 cert,ca,e:=makePreviewTLS(mac,fixedPreviewDays*24*time.Hour,"E1 Local Development CA "+time.Now().Format("20060102-150405"))
 if e!=nil{return id,e}
 id.CA=ca
 for _,der:=range cert.Certificate{id.Chain=append(id.Chain,pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der})...)}
 key,e:=x509.MarshalPKCS8PrivateKey(cert.PrivateKey);if e!=nil{return id,e}
 id.Key=pem.EncodeToMemory(&pem.Block{Type:"PRIVATE KEY",Bytes:key})
 return id,nil
}

func validateFixedIdentity(id fixedIdentity,mac string,now time.Time)(tls.Certificate,*x509.Certificate,error){
 var empty tls.Certificate
 if id.Version!=1||id.Port!=fixedPreviewPort||!validPassword(id.Password)||!privateIPv4(id.MacIP){return empty,nil,errors.New("invalid fixed fixture identity; no regeneration")}
 if mac!=id.MacIP{return empty,nil,fmt.Errorf("Mac IP changed: fixed address is %s, current is %s; restore the reserved Wi-Fi IP (no automatic certificate regeneration)",id.MacIP,mac)}
 block,rest:=pem.Decode(id.CA)
 if block==nil||block.Type!="CERTIFICATE"||len(bytes.TrimSpace(rest))!=0{return empty,nil,errors.New("invalid saved root CA")}
 root,e:=x509.ParseCertificate(block.Bytes);if e!=nil||!root.IsCA{return empty,nil,errors.New("invalid saved root certificate")}
 if e=root.CheckSignatureFrom(root);e!=nil{return empty,nil,errors.New("saved root signature invalid")}
 cert,e:=tls.X509KeyPair(id.Chain,id.Key)
 if e!=nil||len(cert.Certificate)!=2||!bytes.Equal(cert.Certificate[1],root.Raw){return empty,nil,errors.New("saved leaf/chain/key mismatch")}
 leaf,e:=x509.ParseCertificate(cert.Certificate[0]);if e!=nil{return empty,nil,e}
 roots:=x509.NewCertPool();roots.AddCert(root)
 if _,e=leaf.Verify(x509.VerifyOptions{Roots:roots,DNSName:mac,CurrentTime:now,KeyUsages:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}});e!=nil{return empty,nil,fmt.Errorf("saved certificate not valid: %w; no automatic certificate regeneration",e)}
 cert.Leaf=leaf
 return cert,root,nil
}

func fixedWriteOnce(path string,data []byte)error{
 st,e:=os.Lstat(path)
 if e==nil{
  if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()!=int64(len(data)){return errors.New("existing certificate output unsafe or mismatched; no overwrite")}
  old,e:=os.ReadFile(path);if e!=nil||!bytes.Equal(old,data){return errors.New("existing certificate output differs; no overwrite")}
  return nil
 }
 if !errors.Is(e,os.ErrNotExist){return e}
 f,e:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return e}
 _,e=f.Write(data);if e==nil{e=f.Sync()};ce:=f.Close();if e==nil{e=ce};return e
}

func loadOrCreateFixedIdentity(dir,mac string,mayCreate bool)(fixedIdentity,bool,error){
 path:=filepath.Join(dir,"fixed-identity.json")
 var id fixedIdentity
 if _,e:=os.Lstat(path);e==nil{e=readPrivateJSON(path,&id);return id,false,e}else if !errors.Is(e,os.ErrNotExist){return id,false,e}
 if !mayCreate{return id,false,errors.New("fixed identity missing from existing database; no regeneration")}
 id,e:=newFixedIdentity(mac);if e!=nil{return id,false,e}
 if e=writePrivateJSON(path,id);e!=nil{return id,false,e}
 return id,true,nil
}


func runFixedPreview(dir,mac,e1 string,out io.Writer, admission ...string)error{
 if !privateIPv4(mac)||!privateIPv4(e1)||mac==e1{return errors.New("distinct private Wi-Fi IPv4s required")}
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return errors.New("private fixed fixture directory required")}
 lockPath:=filepath.Join(dir,"fixture.lock")
 if st,e:=os.Lstat(lockPath);e==nil&&(!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0){return errors.New("unsafe fixture lock")}
 lock,e:=os.OpenFile(lockPath,os.O_CREATE|os.O_RDWR,0600);if e!=nil{return e};defer lock.Close()
 if e=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return errors.New("fixed development server already running; use the existing terminal and URL")}
 // Fixed address, no ephemeral fallback, no listener on public/other interfaces.
 ln,e:=net.Listen("tcp4",net.JoinHostPort(mac,fixedPreviewPort));if e!=nil{return fmt.Errorf("fixed port %s unavailable; no alternate port selected: %w",fixedPreviewPort,e)};defer ln.Close()
 dbDir:=filepath.Join(dir,"db")
 _,identityErr:=os.Lstat(filepath.Join(dir,"fixed-identity.json"))
 if identityErr==nil{
  if st,e:=os.Lstat(filepath.Join(dbDir,"app.sqlite"));e!=nil||!st.Mode().IsRegular(){return errors.New("existing fixed identity but database missing; refusing silent reset")}
 }else if !errors.Is(identityErr,os.ErrNotExist){return identityErr}
 s,e:=openStore(dbDir);if e!=nil{return e};defer s.close()
 if e=s.assertWAL();e!=nil{return e}
 var admins int
 if e=s.db.QueryRow("SELECT COUNT(*) FROM admin").Scan(&admins);e!=nil{return e}
 id,created,e:=loadOrCreateFixedIdentity(dir,mac,admins==0);if e!=nil{return e}
 cert,root,e:=validateFixedIdentity(id,mac,time.Now());if e!=nil{return e}
 if admins==0{if e=s.setAdmin(fixtureAdmin,id.Password,false);e!=nil{return e}}else if admins!=1||!s.checkPassword(fixtureAdmin,id.Password){return errors.New("fixed fixture administrator does not match saved credentials; no reset")}
 if e=fixedWriteOnce(filepath.Join(dir,"ca.pem"),id.CA);e!=nil{return e}
 if e=fixedWriteOnce(filepath.Join(dir,"preview-ca.cer"),root.Raw);e!=nil{return e}
 cfg:=fixtureConfig{"https://"+net.JoinHostPort(mac,fixedPreviewPort),mac,e1,id.Password}
 a,e:=newAPI(s,cfg.Origin);if e!=nil{return e}
 pwa,e:=newPWA(a,mac,e1);if e!=nil{return e}
 var handler http.Handler=pwa
 if len(admission)>0&&admission[0]!=""{allow,e:=readRealAllow(admission[0]);if e!=nil{return e};var count int;if e=s.db.QueryRow("SELECT COUNT(*) FROM devices WHERE id=? AND revoked=0",allow.MP3.Device).Scan(&count);e!=nil||count!=1{return errors.New("admitted sample device is not bound")};handler=&realGate{pwa,a,e1,allow}}
 if len(admission)>1&&admission[1]!=""{
  if admission[0]!=""{return errors.New("mixed admission modes refused")}
  g,e:=newSyncGate(pwa,a,e1,admission[1]);if e!=nil{return e};handler=g
 }
 if len(admission)>2&&admission[2]!=""{
  if admission[0]!=""||admission[1]!=""{return errors.New("mixed admission modes refused")}
  g,e:=newLiveGate(pwa,a,e1,admission[2],out);if e!=nil{return e};handler=g
 }
 if e=writePrivateJSON(filepath.Join(dir,"fixture-config.json"),cfg);e!=nil{return e}
 srv:=&http.Server{Handler:handler,TLSConfig:&tls.Config{MinVersion:tls.VersionTLS12,Certificates:[]tls.Certificate{cert}},ReadHeaderTimeout:5*time.Second,ReadTimeout:20*time.Second,WriteTimeout:20*time.Second,IdleTimeout:10*time.Second,MaxHeaderBytes:8192}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 done:=make(chan error,1);go func(){done<-srv.Serve(tls.NewListener(ln,srv.TLSConfig))}()
 defer srv.Close()
 state:="reused";if created{state="created"}
 fmt.Fprintf(out,"FIXED_SERVER_READY; identity=%s; origin=%s; CA expires=%s; SQLite WAL; restricted preview\n",state,cfg.Origin,root.NotAfter.Format(time.RFC3339))
 select{case e=<-done:if e!=nil&&!errors.Is(e,http.ErrServerClosed){return e};case <-ctx.Done():}
 shutdown,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 return srv.Shutdown(shutdown)
}
