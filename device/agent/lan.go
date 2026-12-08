package main

// Temporary private LAN fixture. This is deliberately NOT the production server:
// only two deterministic synthetic content hashes are accepted, no OEM audio or
// database access, no internet listener, and no permanent pairing credentials.

import (
 "bytes"
 "context"
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/subtle"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/hex"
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
 "strconv"
 "strings"
 "sync"
 "syscall"
 "time"
)

type lanConfig struct {
 Origin string `json:"origin"`
 PeerIP string `json:"peer_ip"`
 CA string `json:"ca_pem"`
 Token string `json:"token"`
 Device string `json:"device_id"`
}
const lanCreated="synthetic-lan-fixture-v1"
func privateIPv4(s string)bool{
 ip:=net.ParseIP(s);return ip!=nil&&ip.To4()!=nil&&ip.String()==s&&ip.IsPrivate()
}
func randomHex(n int)(string,error){b:=make([]byte,n);_,e:=rand.Read(b);if e!=nil{return "",e};return hex.EncodeToString(b),nil}
func lanRow(root string)row{return row{ID:1,Type:1,Created:lanCreated,Playback:filepath.Join(root,"fixture.mp3"),Wave:filepath.Join(root,"fixture.wav")}}
func lanBytes(format string)[]byte{
 if format=="mp3"{return fixtureData(chunkSize*2+123,0x5a)}
 if format=="wav"{return fixtureData(chunkSize+97,0xa5)}
 return nil
}
func lanID(dev,format string)uploadIdentity{
 data:=lanBytes(format)
 return uploadIdentity{protocolVersion,dev,identity(dev,lanRow("")),format,int64(len(data)),digest(data)}
}
func validLANConfig(c lanConfig)bool{
 u,e:=url.Parse(c.Origin);if e!=nil||u.Scheme!="https"||!privateIPv4(u.Hostname())||u.Port()==""||u.User!=nil||u.Path!=""||u.RawQuery!=""||u.Fragment!=""||!privateIPv4(c.PeerIP)||c.PeerIP==u.Hostname()||len(c.Device)!=32||len(c.Token)!=64||len(c.CA)>8192||len(c.CA)==0{return false}
 for _,v:=range []string{c.Device,c.Token}{if _,e=hex.DecodeString(v);e!=nil{return false}}
 return true
}
func readLANConfig(path string)(lanConfig,error){
 var c lanConfig
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Size()>16384||st.Mode().Perm()&0077!=0{return c,errors.New("private fixture config unavailable")}
 raw,e:=os.ReadFile(path);if e!=nil{return c,e}
 if e=json.Unmarshal(raw,&c);e!=nil||!validLANConfig(c){return c,errors.New("invalid LAN fixture config")}
 return c,nil
}
func makeLANTLS(ip string)(tls.Certificate,string,error){
 var cert tls.Certificate
 caKey,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil{return cert,"",e}
 leafKey,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil{return cert,"",e}
 now:=time.Now()
 ca:=&x509.Certificate{SerialNumber:big.NewInt(1),Subject:pkix.Name{CommonName:"E1 temporary LAN test CA"},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(24*time.Hour),BasicConstraintsValid:true,IsCA:true,KeyUsage:x509.KeyUsageCertSign|x509.KeyUsageDigitalSignature}
 caDER,e:=x509.CreateCertificate(rand.Reader,ca,ca,&caKey.PublicKey,caKey);if e!=nil{return cert,"",e}
 leaf:=&x509.Certificate{SerialNumber:big.NewInt(2),Subject:pkix.Name{CommonName:"E1 temporary LAN receiver"},NotBefore:ca.NotBefore,NotAfter:ca.NotAfter,IPAddresses:[]net.IP{net.ParseIP(ip)},KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
 leafDER,e:=x509.CreateCertificate(rand.Reader,leaf,ca,&leafKey.PublicKey,caKey);if e!=nil{return cert,"",e}
 keyDER,e:=x509.MarshalECPrivateKey(leafKey);if e!=nil{return cert,"",e}
 caPEM:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:caDER})
 certPEM:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:leafDER})
 keyPEM:=pem.EncodeToMemory(&pem.Block{Type:"EC PRIVATE KEY",Bytes:keyDER})
 cert,e=tls.X509KeyPair(append(certPEM,caPEM...),keyPEM)
 return cert,string(caPEM),e
}
type lanReceiver struct{
 config lanConfig
 dir string
 mu sync.Mutex
}
func (s *lanReceiver) dataPath(format string)string{return filepath.Join(s.dir,format+".bin")}
func (s *lanReceiver) receiptPath(format string)string{return filepath.Join(s.dir,format+".receipt.json")}
func (s *lanReceiver) diskStatus(id uploadIdentity)(uploadReply,error){
 r:=uploadReply{uploadIdentity:id}
 data,e:=os.ReadFile(s.dataPath(id.Format))
 if errors.Is(e,os.ErrNotExist){data=nil}else if e!=nil{return r,e}
 expected:=lanBytes(id.Format)
 if len(data)>len(expected)||!bytes.Equal(data,expected[:len(data)]){return r,errors.New("receiver prefix mismatch")}
 r.Offset=int64(len(data))
 payload,e:=os.ReadFile(s.receiptPath(id.Format))
 if errors.Is(e,os.ErrNotExist){return r,nil};if e!=nil{return r,e}
 var saved uploadReply
 if e=json.Unmarshal(payload,&saved);e!=nil||saved.uploadIdentity!=id||!saved.Verified||saved.Offset!=id.Bytes||r.Offset!=id.Bytes||saved.Receipt!="lan-fixture-"+id.SHA{return r,errors.New("receiver receipt mismatch")}
 return saved,nil
}
func writeFixtureChunk(path string,offset int64,data []byte)error{
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_WRONLY,0600);if e!=nil{return e}
 defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()!=offset{return errors.New("receiver offset changed")}
 n,e:=f.WriteAt(data,offset);if e!=nil||n!=len(data){return errors.New("receiver write incomplete")}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 d,e:=os.Open(filepath.Dir(path));if e!=nil{return e};defer d.Close()
 e=d.Sync();if errors.Is(e,syscall.EINVAL){return nil};return e // macOS directory fsync may return EINVAL
}
func decodeLANRequest(w http.ResponseWriter,r *http.Request,action string)(uploadChunk,error){
 var c uploadChunk;var e error
 id:=&c.uploadIdentity
 if action=="chunk"{
  if r.Header.Get("Content-Type")!="application/octet-stream"{return c,errors.New("bad content type")}
  id.Protocol,e=strconv.Atoi(r.Header.Get("X-E1-Protocol"));if e!=nil{return c,e}
  id.Device=r.Header.Get("X-E1-Device");id.Record=r.Header.Get("X-E1-Record");id.Format=r.Header.Get("X-E1-Format");id.SHA=r.Header.Get("X-E1-SHA256")
  id.Bytes,e=strconv.ParseInt(r.Header.Get("X-E1-Size"),10,64);if e!=nil{return c,e}
  c.Offset,e=strconv.ParseInt(r.Header.Get("X-E1-Offset"),10,64);if e!=nil{return c,e}
  c.ChunkSHA=r.Header.Get("X-E1-Chunk-SHA256")
  c.Data,e=io.ReadAll(http.MaxBytesReader(w,r.Body,chunkSize));return c,e
 }
 if action!="status"&&action!="commit"{return c,errors.New("unknown request")}
 if r.Header.Get("Content-Type")!="application/json"{return c,errors.New("bad content type")}
 dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384));dec.DisallowUnknownFields()
 if e=dec.Decode(id);e!=nil{return c,e}
 var extra any;if dec.Decode(&extra)!=io.EOF{return c,errors.New("extra request data")}
 return c,nil
}
func (s *lanReceiver) ServeHTTP(w http.ResponseWriter,r *http.Request){
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 if e!=nil||peer!=s.config.PeerIP||r.Method!=http.MethodPost||subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")),[]byte("Bearer "+s.config.Token))!=1{http.Error(w,"unauthorized fixture peer",401);return}
 if !strings.HasPrefix(r.URL.Path,"/v1/uploads/"){http.NotFound(w,r);return}
 action:=strings.TrimPrefix(r.URL.Path,"/v1/uploads/")
 c,e:=decodeLANRequest(w,r,action)
 id:=c.uploadIdentity
 if e!=nil||(id.Format!="mp3"&&id.Format!="wav")||id!=lanID(s.config.Device,id.Format){http.Error(w,"only exact synthetic assets accepted",400);return}
 s.mu.Lock();defer s.mu.Unlock()
 reply,e:=s.diskStatus(id);if e!=nil{http.Error(w,"fixture receiver storage invalid",500);return}
 if id.Format=="wav"{
  m,er:=s.diskStatus(lanID(s.config.Device,"mp3"));if er!=nil||!m.Verified{http.Error(w,"MP3 not committed",409);return}
 }
 switch action{
 case "chunk":
  data:=lanBytes(id.Format)
  n:=int64(len(c.Data))
  if reply.Verified||c.Offset!=reply.Offset||c.Offset<0||n<=0||n>chunkSize||c.Offset+n>id.Bytes||digest(c.Data)!=c.ChunkSHA||!bytes.Equal(c.Data,data[c.Offset:c.Offset+n]){http.Error(w,"invalid fixture chunk",409);return}
  if e=writeFixtureChunk(s.dataPath(id.Format),c.Offset,c.Data);e!=nil{http.Error(w,"fixture write failed",500);return}
  reply.Offset+=n
  // Simulated lost acknowledgement after actual durable bytes on Mac.
  if id.Format=="mp3"&&c.Offset==chunkSize{
   if e=atomicJSON(filepath.Join(s.dir,"lost-ack.json"),map[string]int64{"accepted_offset":reply.Offset});e!=nil{http.Error(w,"fixture marker failed",500);return}
   http.Error(w,"simulated lost acknowledgement",503);return
  }
 case "commit":
  if reply.Offset!=id.Bytes{http.Error(w,"incomplete fixture",409);return}
  // Recompute complete digest from actual disk bytes before commit.
  raw,er:=os.ReadFile(s.dataPath(id.Format))
  if er!=nil||int64(len(raw))!=id.Bytes||digest(raw)!=id.SHA{http.Error(w,"whole digest mismatch",409);return}
  reply.Verified=true;reply.Receipt="lan-fixture-"+id.SHA
  if e=atomicJSON(s.receiptPath(id.Format),reply);e!=nil{http.Error(w,"fixture receipt persistence failed",500);return}
 case "status":
 default:http.NotFound(w,r);return
 }
 w.Header().Set("Content-Type","application/json")
 _=json.NewEncoder(w).Encode(reply)
}
func runLANServer(dir,listen,peer string,out io.Writer)error{
 if !privateIPv4(listen)||!privateIPv4(peer)||listen==peer{return errors.New("two distinct private IPv4 addresses required")}
 st,e:=os.Stat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return errors.New("private fixture directory required")}
 store:=filepath.Join(dir,"received");if e=os.Mkdir(store,0700);e!=nil{return e}
 token,e:=randomHex(32);if e!=nil{return e};dev,e:=randomHex(16);if e!=nil{return e}
 cert,ca,e:=makeLANTLS(listen);if e!=nil{return e}
 ln,e:=net.Listen("tcp4",net.JoinHostPort(listen,"0"));if e!=nil{return e};defer ln.Close()
 cfg:=lanConfig{"https://"+ln.Addr().String(),peer,ca,token,dev}
 if !validLANConfig(cfg){return errors.New("generated invalid test config")}
 srv:=&http.Server{Handler:&lanReceiver{config:cfg,dir:store},TLSConfig:&tls.Config{MinVersion:tls.VersionTLS12,Certificates:[]tls.Certificate{cert}},ReadHeaderTimeout:5*time.Second,ReadTimeout:20*time.Second,WriteTimeout:20*time.Second,IdleTimeout:10*time.Second,MaxHeaderBytes:8192}
 done:=make(chan error,1);go func(){done<-srv.Serve(tls.NewListener(ln,srv.TLSConfig))}()
 defer srv.Close()
 if e=atomicJSON(filepath.Join(dir,"lan-config.json"),cfg);e!=nil{return e}
 fmt.Fprintln(out,"LAN_RECEIVER_READY; private interface, random test token, synthetic assets only")
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 timer:=time.NewTimer(180*time.Second);defer timer.Stop()
 select{
 case e=<-done:if e!=nil&&!errors.Is(e,http.ErrServerClosed){return e}
 case <-timer.C:return errors.New("LAN fixture timed out")
 case <-ctx.Done():
 }
 return nil
}
func verifyLAN(dir string,out io.Writer)error{
 cfg,e:=readLANConfig(filepath.Join(dir,"lan-config.json"));if e!=nil{return e}
 s:=&lanReceiver{config:cfg,dir:filepath.Join(dir,"received")}
 for _,f:=range []string{"mp3","wav"}{
  id:=lanID(cfg.Device,f)
  r,e:=s.diskStatus(id);if e!=nil||!r.Verified{return fmt.Errorf("Mac receiver %s incomplete",f)}
  fmt.Fprintf(out,"PASS: Mac %s disk content SHA256 and durable receipt; bytes=%d\n",f,id.Bytes)
 }
 var loss map[string]int64
 b,e:=os.ReadFile(filepath.Join(s.dir,"lost-ack.json"));if e!=nil||json.Unmarshal(b,&loss)!=nil||loss["accepted_offset"]!=2*chunkSize{return errors.New("lost acknowledgement not demonstrated on Mac")}
 fmt.Fprintln(out,"PASS: MAC_LAN_FILES_VERIFIED; correct bytes; durable resume marker")
 return nil
}
func runLANClient(config string,out io.Writer)error{
 cfg,e:=readLANConfig(config);if e!=nil{return e}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM([]byte(cfg.CA)){return errors.New("fixture CA invalid")}
 c,e:=newUploadClient(cfg.Origin,cfg.Token,roots);if e!=nil{return e};defer c.close()
 // Explicitly bind socket to E1 Wi-Fi IPv4. Mac also verifies this peer IP.
 tr,ok:=c.client.Transport.(*http.Transport);if !ok{return errors.New("unexpected transport")}
 dial:=&net.Dialer{Timeout:8*time.Second,LocalAddr:&net.TCPAddr{IP:net.ParseIP(cfg.PeerIP).To4()}}
 tr.DialContext=dial.DialContext
 tmp,e:=os.MkdirTemp("","e1-lan-synthetic-");if e!=nil{return e};defer os.RemoveAll(tmp)
 tmp,e=filepath.EvalSymlinks(tmp);if e!=nil{return e}
 root:=filepath.Join(tmp,"fixture");q:=filepath.Join(tmp,"queue")
 for _,p:=range []string{root,q}{if e=os.Mkdir(p,0700);e!=nil{return e}}
 rr:=lanRow(root)
 if e=os.WriteFile(rr.Playback,lanBytes("mp3"),0600);e!=nil{return e}
 if e=os.WriteFile(rr.Wave,lanBytes("wav"),0600);e!=nil{return e}
 s:=&state{Schema:schema,DeviceID:cfg.Device,Records:map[string]*record{}}
 observe:=func(){now:=time.Now();obs:=map[string]observation{};for i:=0;i<3;i++{reconcile(s,[]row{rr},root,now.Add(time.Duration(i)*3*time.Second),obs,map[string]bool{},true,6*time.Second)}}
 observe()
 save:=func(v *state)error{return atomicJSON(filepath.Join(q,"queue.json"),snapshot(v,v))}
 if e=save(s);e!=nil{return e}
 // Only inspect /proc descriptors and volume identity, not original audio bytes.
 oemRoot,e:=filepath.EvalSymlinks("/mnt/sdcard");if e!=nil{return e}
 fi,e:=os.Stat(oemRoot);if e!=nil{return e}
 guard:=recordingGuard("/proc",oemRoot,fi)
 if !guard(){return errors.New("E1 is recording or writer check unavailable; leave test in standby")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 step:=func()error{return transferOne(ctx,c,s,root,guard,save)}
 recID:=identity(s.DeviceID,rr);rec:=func()*record{return s.Records[recID]}
 if e=step();e!=nil{return fmt.Errorf("LAN first chunk: %w",e)}
 if rec().MP3.ConfirmedOffset!=chunkSize||verified(rec().MP3){return errors.New("LAN initial offset incorrect")}
 fmt.Fprintln(out,"PASS: real LAN TLS and first 256 KiB acknowledged")
 e=step();var hf requestFailure
 if !errors.As(e,&hf)||hf.status!=503||rec().MP3.ConfirmedOffset!=chunkSize{return errors.New("expected intentionally lost LAN acknowledgement")}
 s,e=loadState(q);if e!=nil{return e};observe()
 if rec().MP3.ConfirmedOffset!=chunkSize{return errors.New("LAN queue reload lost offset")}
 if e=step();e!=nil{return e}
 if rec().MP3.ConfirmedOffset!=int64(len(lanBytes("mp3")))||verified(rec().MP3){return errors.New("LAN server offset reconciliation failed")}
 fmt.Fprintln(out,"PASS: LAN resumed from Mac durable offset after simulated lost reply; queue reloaded")
 if e=step();e!=nil{return e};if !verified(rec().MP3)||len(plan(s))!=1||plan(s)[0].Format!="wav"{return errors.New("LAN MP3 commit or WAV gating failed")}
 for i:=0;i<8&&len(plan(s))>0;i++{if e=step();e!=nil{return e}}
 if !verified(rec().WAV)||len(plan(s))!=0{return errors.New("LAN WAV completion failed")}
 restored,e:=loadState(q);if e!=nil||!verified(restored.Records[recID].MP3)||!verified(restored.Records[recID].WAV){return errors.New("LAN durable queue verification failed")}
 for f,p:=range map[string]string{"mp3":rr.Playback,"wav":rr.Wave}{raw,er:=os.ReadFile(p);if er!=nil||!bytes.Equal(raw,lanBytes(f)){return errors.New("synthetic source changed")}}
 fmt.Fprintln(out,"PASS: LAN MP3 committed before WAV; both receipts persisted; synthetic sources unchanged")
 fmt.Fprintln(out,"PASS: E1_LAN_CLIENT_COMPLETE; synthetic Wi-Fi HTTPS only")
 return nil
}
