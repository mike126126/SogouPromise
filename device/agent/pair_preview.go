package main

import (
 "bytes"
 "context"
 "crypto/x509"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/url"
 "os"
 "os/signal"
 "path/filepath"
 "sync"
 "syscall"
 "time"
)
func validHex(v string,n int)bool{if len(v)!=n*2{return false};b,e:=hex.DecodeString(v);return e==nil&&hex.EncodeToString(b)==v}
const previewCreated="synthetic-pair-fixture-v1"
func previewRow(root string)row{return row{ID:1,Type:1,Created:previewCreated,Playback:filepath.Join(root,"synthetic.mp3"),Wave:filepath.Join(root,"synthetic.wav")}}
type pendingPair struct{
 Payload pairPayload `json:"payload"`
 Token string `json:"token"`
}
type savedBinding struct{
 Device string `json:"device_id"`
 Origin string `json:"server_origin"`
 Token string `json:"device_token"`
 Generation string `json:"config_generation,omitempty"`
}
type enrollRequest struct{
 Device string `json:"device_id"`
 Nonce string `json:"nonce"`
 Grant string `json:"grant"`
 TokenHash string `json:"token_hash"`
}
func privateDir(dir string)error{
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return errors.New("private preview directory required")};return nil
}
func readPrivate(path string,v any)error{
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>16384{return errors.New("private preview state unavailable")}
 b,e:=os.ReadFile(path);if e!=nil{return e};return json.Unmarshal(b,v)
}
func newPreviewClient(dir,ip,origin,token string)(*uploadClient,error){
 u,e:=url.Parse(origin);if e!=nil||!privateIPv4(u.Hostname())||!privateIPv4(ip)||u.Hostname()==ip||!validOrigin(origin){return nil,errors.New("only private HTTPS test origin permitted")}
 p:=filepath.Join(dir,"ca.pem");st,e:=os.Lstat(p);if e!=nil||!st.Mode().IsRegular()||st.Size()>8192||st.Mode().Perm()&0077!=0{return nil,errors.New("test CA not available")}
 b,e:=os.ReadFile(p);if e!=nil{return nil,e}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(b){return nil,errors.New("test CA invalid")}
 c,e:=newUploadClient(origin,token,roots);if e!=nil{return nil,e}
 tr:=c.client.Transport.(*http.Transport)
 dial:=&net.Dialer{Timeout:8*time.Second,LocalAddr:&net.TCPAddr{IP:net.ParseIP(ip).To4()}}
 tr.DialContext=dial.DialContext
 return c,nil
}
type envelopeReceiver struct{
 challenge *pairChallenge
 peer string
 host string
 mu sync.Mutex
 payload chan pairPayload
 browser bool
}
func(h *envelopeReceiver)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 origin:=r.Header.Get("Origin")
 if e!=nil||r.Host!=h.host||r.URL.Path!="/v1/pair/envelope"{http.Error(w,"pair endpoint rejected",403);return}
 if h.browser {
  u,err:=url.Parse(origin)
  if !privateIPv4(peer)||err!=nil||!validOrigin(origin)||!privateIPv4(u.Hostname()){http.Error(w,"preview browser origin rejected",403);return}
  w.Header().Set("Access-Control-Allow-Origin",origin);w.Header().Set("Vary","Origin")
  if r.Method=="OPTIONS"{
   if r.Header.Get("Access-Control-Request-Method")!="POST"{http.Error(w,"method rejected",403);return}
   w.Header().Set("Access-Control-Allow-Methods","POST")
   w.Header().Set("Access-Control-Allow-Headers","Content-Type")
   if r.Header.Get("Access-Control-Request-Private-Network")=="true"{w.Header().Set("Access-Control-Allow-Private-Network","true")}
   w.WriteHeader(204);return
  }
 }else if peer!=h.peer||origin!=""{http.Error(w,"pair endpoint rejected",403);return}
 if r.Method!="POST"||r.Header.Get("Content-Type")!="application/json"{http.Error(w,"pair endpoint rejected",403);return}
 var env pairEnvelope
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384));d.DisallowUnknownFields()
 if e=d.Decode(&env);e!=nil{http.Error(w,"invalid envelope",400);return}
 var extra any;if d.Decode(&extra)!=io.EOF{http.Error(w,"invalid envelope",400);return}
 h.mu.Lock();defer h.mu.Unlock()
 // Do not consume a valid challenge if the browser origin does not match
 // the authenticated server origin within the envelope.
 ch:=*h.challenge
 p,e:=ch.open(env,time.Now())
 if e!=nil||(h.browser&&p.Origin!=origin){http.Error(w,"envelope rejected",403);return}
 *h.challenge=ch
 w.WriteHeader(http.StatusAccepted)
 _,_=io.WriteString(w,"encrypted envelope accepted")
 h.payload<-p
}
func sendEnrollment(ctx context.Context,c *uploadClient,p pendingPair)error{
 if !validHex(p.Token,32)||!validHex(p.Payload.Device,16)||p.Payload.Expires<=time.Now().Unix(){return errors.New("invalid or expired pending binding")}
 q:=enrollRequest{p.Payload.Device,p.Payload.Nonce,p.Payload.Grant,digest([]byte(p.Token))}
 b,e:=json.Marshal(q);if e!=nil{return e}
 req,e:=http.NewRequestWithContext(ctx,"POST",c.base+"/v1/devices/enroll",bytes.NewReader(b));if e!=nil{return e}
 req.Header.Set("Content-Type","application/json")
 resp,e:=c.client.Do(req);if e!=nil{return errors.New("HTTPS enrollment request failed")}
 defer resp.Body.Close()
 if resp.StatusCode!=200{return fmt.Errorf("enrollment HTTP %d",resp.StatusCode)}
 var v struct{Device string `json:"device_id"`;Bound bool `json:"bound"`}
 raw,e:=io.ReadAll(io.LimitReader(resp.Body,16385));if e!=nil||len(raw)>16384{return errors.New("invalid enrollment response")}
 if e=json.Unmarshal(raw,&v);e!=nil||!v.Bound||v.Device!=p.Payload.Device{return errors.New("enrollment identity mismatch")}
 return nil
}
func registerPreviewPID(dir string)(func(),error){
 p:=filepath.Join(dir,"pid")
 if e:=os.WriteFile(p,[]byte(fmt.Sprint(os.Getpid())+"\n"),0600);e!=nil{return nil,e}
 return func(){_ = os.Remove(p)},nil
}
func runPairPreview(dir,ip,peer string,out io.Writer,browser bool)error{
 if e:=privateDir(dir);e!=nil{return e}
 if !privateIPv4(ip)||!privateIPv4(peer)||ip==peer{return errors.New("distinct private Wi-Fi IPs required")}
 for _,name:=range []string{"binding.json","pending.json","descriptor.json"}{if _,e:=os.Lstat(filepath.Join(dir,name));!errors.Is(e,os.ErrNotExist){return errors.New("fresh preview directory required")}}
 cleanupPID,e:=registerPreviewPID(dir);if e!=nil{return e};defer cleanupPID()
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 duration:=100*time.Second;if browser{duration=5*time.Minute}
 ctx,cancel:=context.WithTimeout(ctx,duration);defer cancel()
 // Test identity independent of the real Agent 01 device ID and queue.
 dev,e:=randomHex(16);if e!=nil{return e}
 ln,e:=net.Listen("tcp4",net.JoinHostPort(ip,"0"));if e!=nil{return e};defer ln.Close()
 ch,e:=createChallenge(dev,"http://"+ln.Addr().String(),time.Now());if e!=nil{return e}
 h:=&envelopeReceiver{challenge:ch,peer:peer,host:ln.Addr().String(),payload:make(chan pairPayload,1),browser:browser}
 srv:=&http.Server{Handler:h,ReadHeaderTimeout:4*time.Second,ReadTimeout:6*time.Second,WriteTimeout:6*time.Second,MaxHeaderBytes:8192}
 done:=make(chan error,1);go func(){done<-srv.Serve(ln)}()
 defer srv.Close()
 if e=atomicJSON(filepath.Join(dir,"descriptor.json"),ch.descriptor);e!=nil{return e}
 var view *localPairView
 if browser {
  var closeView func()
  view,closeView,e=startLocalPairView(ch);if e!=nil{return e};defer closeView()
  fmt.Fprintln(out,"E1_PWA_QR_READY; open Bind App on E1")
 }
 fmt.Fprintln(out,"PAIR_DESCRIPTOR_READY; ephemeral optical-scan payload")
 var p pairPayload
 select{
 case p=<-h.payload:if view!=nil{view.set("binding")}
 case e=<-done:return e
 case <-ctx.Done():return errors.New("preview pairing timed out")
 }
 // Ensure HTTP acceptance response completes before closing the ephemeral listener.
 closeCtx,closeCancel:=context.WithTimeout(context.Background(),3*time.Second)
 e=srv.Shutdown(closeCtx);closeCancel();if e!=nil{return e}
 if p.Origin==""{return errors.New("pair envelope was empty")}
 token,e:=randomHex(32);if e!=nil{return e}
 pending:=pendingPair{p,token}
 pendingPath:=filepath.Join(dir,"pending.json")
 if e=atomicJSON(pendingPath,pending);e!=nil{return e}
 c,e:=newPreviewClient(dir,ip,p.Origin,token);if e!=nil{return e};defer c.close()
 if e=sendEnrollment(ctx,c,pending);e!=nil{return e}
 // Reopen the pending credential from device disk and retry the same grant.
 // This explicitly models a lost enrollment acknowledgement.
 pending=pendingPair{};if e=readPrivate(pendingPath,&pending);e!=nil{return e}
 if e=sendEnrollment(ctx,c,pending);e!=nil{return e}
 b:=savedBinding{Device:pending.Payload.Device,Origin:pending.Payload.Origin,Token:pending.Token}
 if e=atomicJSON(filepath.Join(dir,"binding.json"),b);e!=nil{return e}
 if e=os.Remove(pendingPath);e!=nil{return e}
 if e=os.Remove(filepath.Join(dir,"descriptor.json"));e!=nil{return e}
 fmt.Fprintln(out,"PASS: E1 decrypted server origin and grant; generated token locally; idempotent enrollment; binding persisted")
 fmt.Fprintln(out,"PASS: E1_PAIR_PREVIEW_BOUND")
 if view!=nil{view.set("bound");select{case <-ctx.Done():case <-time.After(5*time.Second):}}
 return nil
}
func openPreviewBinding(dir,ip string)(savedBinding,*uploadClient,error){
 var b savedBinding
 if e:=privateDir(dir);e!=nil{return b,nil,e}
 if e:=readPrivate(filepath.Join(dir,"binding.json"),&b);e!=nil{return b,nil,e}
 if !validHex(b.Device,16)||!validHex(b.Token,32){return b,nil,errors.New("saved preview binding invalid")}
 if e:=bindingMatchesConfig(dir,b);e!=nil{return b,nil,e}
 c,e:=newPreviewClient(dir,ip,b.Origin,b.Token);return b,c,e
}
func runPairUpload(dir,ip string,out io.Writer)error{
 b,c,e:=openPreviewBinding(dir,ip);if e!=nil{return e};defer c.close()
 cleanupPID,e:=registerPreviewPID(dir);if e!=nil{return e};defer cleanupPID()
 tmp,e:=os.MkdirTemp(dir,"synthetic-");if e!=nil{return e};defer os.RemoveAll(tmp)
 tmp,e=filepath.EvalSymlinks(tmp);if e!=nil{return e}
 root,q:=filepath.Join(tmp,"audio"),filepath.Join(tmp,"queue")
 for _,p:=range []string{root,q}{if e=os.Mkdir(p,0700);e!=nil{return e}}
 rr:=previewRow(root)
 mp,wv:=lanBytes("mp3"),lanBytes("wav")
 if e=os.WriteFile(rr.Playback,mp,0600);e!=nil{return e}
 if e=os.WriteFile(rr.Wave,wv,0600);e!=nil{return e}
 s:=&state{Schema:schema,DeviceID:b.Device,Records:map[string]*record{}}
 observe:=func(){now:=time.Now();obs:=map[string]observation{};for i:=0;i<3;i++{reconcile(s,[]row{rr},root,now.Add(time.Duration(i)*3*time.Second),obs,map[string]bool{},true,6*time.Second)}}
 observe()
 save:=func(v *state)error{return atomicJSON(filepath.Join(q,"queue.json"),snapshot(v,v))}
 if e=save(s);e!=nil{return e}
 oemRoot,e:=filepath.EvalSymlinks("/mnt/sdcard");if e!=nil{return e}
 fi,e:=os.Stat(oemRoot);if e!=nil{return e}
 writerGuard:=recordingGuard("/proc",oemRoot,fi)
 guard:=func()bool{return bindingMatchesConfig(dir,b)==nil&&writerGuard()}
 if !guard(){return errors.New("E1 busy or writer check unavailable")}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 ctx,cancel:=context.WithTimeout(ctx,85*time.Second);defer cancel()
 step:=func()error{return transferOne(ctx,c,s,root,guard,save)}
 recID:=identity(s.DeviceID,rr);rec:=func()*record{return s.Records[recID]}
 if e=step();e!=nil{return e}
 if rec().MP3.ConfirmedOffset!=chunkSize||verified(rec().MP3){return errors.New("first confirmed offset wrong")}
 // Intentionally discard the second successful server acknowledgement; do not
 // modify local queue. The next process-style reload must reconcile SQLite.
 id:=uploadIdentity{1,b.Device,recID,"mp3",int64(len(mp)),digest(mp)}
 if e=guarded(ctx,guard,func(ctx context.Context)error{
  data:=mp[chunkSize:2*chunkSize]
  reply,e:=c.call(ctx,"chunk",id,uploadChunk{id,chunkSize,digest(data),data})
  if e!=nil{return e};if reply.Offset!=2*chunkSize||reply.Verified{return errors.New("second server offset wrong")};return nil
 });e!=nil{return e}
 s,e=loadState(q);if e!=nil{return e};observe()
 if rec().MP3.ConfirmedOffset!=chunkSize{return errors.New("expected prior queue offset")}
 if e=step();e!=nil{return e}
 if rec().MP3.ConfirmedOffset!=int64(len(mp))||verified(rec().MP3){return errors.New("SQLite offset reconciliation failed")}
 if e=step();e!=nil{return e}
 if !verified(rec().MP3)||len(plan(s))!=1||plan(s)[0].Format!="wav"{return errors.New("MP3 receipt gating failed")}
 for i:=0;i<8&&len(plan(s))>0;i++{if e=step();e!=nil{return e}}
 if !verified(rec().WAV)||len(plan(s))!=0{return errors.New("WAV upload incomplete")}
 restored,e:=loadState(q);if e!=nil||!verified(restored.Records[recID].MP3)||!verified(restored.Records[recID].WAV){return errors.New("persisted receipt missing")}
 fmt.Fprintln(out,"PASS: saved binding reopened in a new E1 process; HTTPS authentication; SQLite offset resume; MP3 then WAV")
 fmt.Fprintln(out,"PASS: E1_PAIRED_UPLOAD_COMPLETE; synthetic files only")
 return nil
}
func runPairRevoked(dir,ip string,out io.Writer)error{
 b,c,e:=openPreviewBinding(dir,ip);if e!=nil{return e};defer c.close()
 mp:=lanBytes("mp3")
 id:=uploadIdentity{1,b.Device,identity(b.Device,previewRow("")),"mp3",int64(len(mp)),digest(mp)}
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 _,e=c.call(ctx,"status",id,id)
 var hf requestFailure;if !errors.As(e,&hf)||hf.status!=401{return errors.New("revoked device credential was not rejected with HTTP 401")}
 fmt.Fprintln(out,"PASS: E1_REVOKED_TOKEN_REJECTED; HTTP 401")
 return nil
}
