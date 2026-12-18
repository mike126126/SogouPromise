package main

import (
 "bytes"
 "context"
 "crypto/x509"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "mime"
 "net"
 "net/http"
 "net/url"
 "os"
 "os/signal"
 "path/filepath"
 "sync"
 "syscall"
 "time"
 qrcode "github.com/skip2/go-qrcode"
)

type managedStatus struct {
 Device string `json:"device_id"`
 Origin string `json:"server_origin"`
 State string `json:"state"`
 Message string `json:"message"`
 Bound bool `json:"bound"`
 Pending bool `json:"pending"`
 Online bool `json:"online"`
 Expires int64 `json:"expires"`
 QRID string `json:"qr_id"`
}
type managedService struct {
 mu sync.Mutex
 migrationGate sync.Mutex
 migrationBlocked bool
 migrationResult string
 migrationUntil time.Time
 root string
 disk managedDisk
 ctx context.Context
 cancel context.CancelFunc
 op uint64
 active bool
 phase,message,qrID string
 expires int64
 png []byte
 online bool
 // factory is injected only by unit tests; live preview uses its own CA.
 dial func(string,string)(*uploadClient,error)
 live *liveControl
 preview livePreviewState
 previewRoot,previewProc string
}
func newManagedService(ctx context.Context,dir string)(*managedService,error){
 s,e:=readManaged(dir);if e!=nil{return nil,e}
 if e=ensureManagedQueue(dir,s.Device);e!=nil{return nil,e}
 m:=&managedService{root:dir,disk:s,ctx:ctx}
 m.dial=m.previewClient
 m.idleLocked("")
 return m,nil
}
func(m *managedService)previewClient(origin,token string)(*uploadClient,error){
 u,e:=url.Parse(origin);if e!=nil||u.Scheme!="https"{return nil,errors.New("HTTPS server required")}
 // Keep the accepted private-IP preview CA behavior; public HTTPS uses system trust plus embedded Mozilla roots.
 if !privateIPv4(u.Hostname()){return newUploadClient(origin,token,publicRootPool())}
 st,e:=os.Lstat(filepath.Join(m.root,"ca.pem"));if e!=nil||!st.Mode().IsRegular()||st.Size()>8192||st.Mode().Perm()&0077!=0{return nil,errors.New("preview CA missing")}
 raw,e:=os.ReadFile(filepath.Join(m.root,"ca.pem"));if e!=nil{return nil,e}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(raw){return nil,errors.New("invalid preview CA")}
 return newUploadClient(origin,token,roots)
}
func(m *managedService)statusLocked()managedStatus{
 msg:=m.message
 if m.migrationResult!=""&&time.Now().Before(m.migrationUntil)&&m.phase!="migrating"{msg=m.migrationResult}
 return managedStatus{m.disk.Device,m.disk.Origin,m.phase,msg,m.disk.Token!="",m.disk.Pending!=nil,m.online,m.expires,m.qrID}
}
func(m *managedService)idleLocked(msg string){
 m.active=false;m.cancel=nil;m.png=nil;m.expires=0;m.qrID="";m.message=msg
 switch{
 case m.disk.Pending!=nil:m.phase="recovering"
 case m.disk.Token!="":m.phase="bound"
 case m.disk.Origin=="":m.phase="unconfigured"
 default:m.phase="unbound"
 }
}
func(m *managedService)stopLocked(){
 if m.cancel!=nil{m.cancel()}
 m.op++;m.active=false;m.cancel=nil;m.png=nil;m.expires=0;m.qrID=""
}
func(m *managedService)commitLocked(next managedDisk)error{
 if e:=saveManaged(m.root,next);e!=nil{return e}
 m.disk=next
 return nil
}
func(m *managedService)beginLocked(timeout time.Duration)(uint64,context.Context){
 m.stopLocked();m.active=true
 ctx,cancel:=context.WithTimeout(m.ctx,timeout);m.cancel=cancel
 return m.op,ctx
}
func(m *managedService)finish(id uint64,msg string){
 m.mu.Lock();defer m.mu.Unlock()
 if m.op!=id{return}
 if m.cancel!=nil{m.cancel()}
 if m.phase=="migrating"{m.migrationResult=msg;m.migrationUntil=time.Now().Add(2*time.Minute)}
 m.idleLocked(msg)
}
func(m *managedService)startPairLocked()error{
 if m.disk.Origin==""{return errors.New("请先设置服务器地址")}
 if m.disk.Token!=""||m.disk.Pending!=nil{return errors.New("已绑定或正在恢复绑定，请先解除绑定")}
 if m.active&&m.phase!="starting"&&m.phase!="ready"{return errors.New("设备正忙，请稍后")}
 id,ctx:=m.beginLocked(5*time.Minute);s:=m.disk
 m.phase="starting";m.message="正在连接服务器";m.online=false
 go m.pairWorker(ctx,id,s)
 return nil
}
func(m *managedService)pairWorker(ctx context.Context,id uint64,s managedDisk){
 msg:="配对未完成，请检查服务器并重试"
 defer func(){m.finish(id,msg)}()
 ch,e:=createChallenge(s.Device,"",time.Now());if e!=nil{return}
 poll,e:=randomHex(32);if e!=nil{return}
 c,e:=m.dial(s.Origin,poll);if e!=nil{msg="HTTPS 服务器不可用，请检查地址及证书";return};defer c.close()
 d:=ch.descriptor;q:=pairPoll{d.Nonce,poll}
 registered,pending:=false,false
 defer func(){
  if registered&&!pending{
   clean,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
   var v map[string]bool;_ =pairPost(clean,c,"/v2/pair/cancel",q,&v)
  }
 }()
 var start struct{Expires int64 `json:"expires"`}
 if e=pairPost(ctx,c,"/v2/pair/start",pairStart{d.Device,d.Nonce,d.Public,digest([]byte(d.Secret)),digest([]byte(poll))},&start);e!=nil{msg=pairStartMessage(e);return}
 registered=true
 if start.Expires<=time.Now().Unix()||start.Expires>time.Now().Add(6*time.Minute).Unix(){return}
 if t:=time.Unix(start.Expires,0);t.Before(ch.expires){ch.expires=t}
 txt,e:=compactDescriptor(d);if e!=nil{return}
 png,e:=qrcode.Encode(txt,qrcode.Medium,224);if e!=nil{return}
 m.mu.Lock()
 if m.op!=id{m.mu.Unlock();return}
 m.phase="ready";m.message="请使用手机 App 扫码";m.online=true;m.png=png;m.expires=ch.expires.Unix();m.qrID=d.Nonce
 m.mu.Unlock()
 for time.Now().Before(ch.expires){
  var reply pairPollReply
  if e=pairPost(ctx,c,"/v2/pair/poll",q,&reply);e!=nil{
   if ctx.Err()!=nil{return}
   // A transient connection failure while waiting does not create a new QR.
   select{case <-ctx.Done():return;case <-time.After(3*time.Second):continue}
  }
  if reply.State=="approved"&&reply.Envelope!=nil{
   p,e:=ch.open(*reply.Envelope,time.Now());if e!=nil||p.Origin!=s.Origin||p.Device!=s.Device{return}
   token,e:=randomHex(32);if e!=nil{return}
   m.mu.Lock()
   if m.op!=id||m.disk.Generation!=s.Generation{m.mu.Unlock();return}
   next:=m.disk;next.Pending=&pendingPair{p,token}
   if e=m.commitLocked(next);e!=nil{m.mu.Unlock();msg="绑定信息无法保存";return}
   pending=true;m.phase="binding";m.message="正在完成注册";m.png=nil;m.expires=0;m.qrID=""
   m.mu.Unlock()
   msg=m.recoverPending(ctx,id,next)
   return
  }
  if reply.State!="waiting"||reply.Envelope!=nil{return}
  select{case <-ctx.Done():return;case <-time.After(2*time.Second):}
 }
 msg="二维码已过期，请刷新"
}
// Authenticate using the candidate token before retrying the grant. This
// recovers a committed enrollment even if power was lost and the grant expired.
type deviceReply struct { Device string `json:"device_id"`; Bound bool `json:"bound"`; Revoked bool `json:"revoked"` }
func devicePost(ctx context.Context,c *uploadClient,path,device string)(int,deviceReply,error){
 var out deviceReply
 b,_:=json.Marshal(map[string]string{"device_id":device})
 req,e:=http.NewRequestWithContext(ctx,"POST",c.base+path,bytes.NewReader(b));if e!=nil{return 0,out,e}
 req.Header.Set("Content-Type","application/json");req.Header.Set("Authorization","Bearer "+c.token)
 resp,e:=c.client.Do(req);if e!=nil{return 0,out,e};defer resp.Body.Close()
 raw,e:=io.ReadAll(io.LimitReader(resp.Body,8193));if e!=nil||len(raw)>8192{return resp.StatusCode,out,errors.New("invalid device reply")}
 if resp.StatusCode==200{e=json.Unmarshal(raw,&out)}
 return resp.StatusCode,out,e
}
func(m *managedService)recoverPending(ctx context.Context,id uint64,s managedDisk)string{
 p:=s.Pending;if p==nil{return "没有待恢复绑定"}
 c,e:=m.dial(s.Origin,p.Token);if e!=nil{return "无法验证待恢复的绑定"};defer c.close()
 status,r,e:=devicePost(ctx,c,"/v2/device/status",s.Device)
 if e!=nil{return "网络不可用，绑定信息已保存，稍后恢复"}
 if status==401&&time.Now().Unix()<p.Payload.Expires{
  if e=sendEnrollment(ctx,c,*p);e!=nil{return "注册未确认，稍后自动恢复"}
  status,r,e=devicePost(ctx,c,"/v2/device/status",s.Device)
 }
 if e!=nil{return "注册状态未确认，稍后自动恢复"}
 m.mu.Lock();defer m.mu.Unlock()
 if m.op!=id||m.disk.Generation!=s.Generation{return "设置已变更"}
 next:=m.disk
 if status==200&&r.Bound&&r.Device==s.Device{
  next.Token=p.Token;next.Pending=nil
  if e=m.commitLocked(next);e!=nil{return "绑定已提交，等待本地保存重试"}
  m.online=true
  return "绑定成功"
 }
 if status==401&&time.Now().Unix()>=p.Payload.Expires{
  next.Pending=nil
  if e=m.commitLocked(next);e!=nil{return "待恢复状态无法保存"}
  m.online=true
  return "绑定授权已过期，请重新扫码"
 }
 return "服务器暂未确认绑定，稍后重试"
}
func(m *managedService)monitor(){
 tick:=time.NewTicker(8*time.Second);defer tick.Stop()
 for{
  m.mu.Lock()
  if !m.migrationBlocked&&!m.active&&(m.disk.Pending!=nil||m.disk.Token!=""){
   id,ctx:=m.beginLocked(20*time.Second);s:=m.disk
   if s.Pending!=nil{
    m.phase="recovering";m.message="正在恢复绑定"
    m.mu.Unlock()
    msg:=m.recoverPending(ctx,id,s);m.finish(id,msg)
   }else{
    m.mu.Unlock();m.verifyBinding(ctx,id,s)
   }
  }else{m.mu.Unlock()}
  select{case <-m.ctx.Done():return;case <-tick.C:}
 }
}
func(m *managedService)verifyBinding(ctx context.Context,id uint64,s managedDisk){
 msg:="网络不可用，已保留本机绑定"
 c,e:=m.dial(s.Origin,s.Token)
 if e==nil{
  code,r,err:=devicePost(ctx,c,"/v2/device/status",s.Device);c.close()
  m.mu.Lock()
  if m.op==id&&m.disk.Generation==s.Generation{
   m.online=err==nil&&code==200&&r.Bound&&r.Device==s.Device
   if m.online{msg="服务器连接正常"}else if err==nil&&(code==401||code==403){
    // The server still enforces revocation. A transient gateway 401/403
    // cannot prove revocation, so only explicit unbind/forget clears state.
    msg=fmt.Sprintf("服务器认证未确认（HTTP %d），保留本机绑定",code)
   }
  }
  m.mu.Unlock()
 }else{m.mu.Lock();if m.op==id{m.online=false};m.mu.Unlock()}
 m.finish(id,msg)
}
func(m *managedService)unbindLocked()error{
 if m.disk.Token==""{return errors.New("当前没有已绑定设备")}
 if m.active&&m.phase=="binding"{return errors.New("正在完成绑定，请稍后")}
 id,ctx:=m.beginLocked(20*time.Second);s:=m.disk;m.phase="unbinding";m.message="正在解除绑定"
 go func(){
  msg:="未能联系服务器，仍保留绑定；可选择仅解除本机"
  defer func(){m.finish(id,msg)}()
  c,e:=m.dial(s.Origin,s.Token);if e!=nil{return};defer c.close()
  code,r,e:=devicePost(ctx,c,"/v2/device/unbind",s.Device)
  if e!=nil||!(code==401||(code==200&&r.Revoked)){return}
  m.mu.Lock();defer m.mu.Unlock()
  if m.op!=id||m.disk.Generation!=s.Generation{return}
  next,e:=forgetManaged(m.disk);if e==nil{e=m.commitLocked(next)}
  if e!=nil{msg="服务器已解绑，等待本地保存"}else{m.online=true;msg="已解除绑定，录音文件保留"}
 }()
 return nil
}
func localJSON(w http.ResponseWriter,status int,v any){
 w.Header().Set("Content-Type","application/json");w.WriteHeader(status);_ =json.NewEncoder(w).Encode(v)
}
func(m *managedService)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff")
 ip,_,e:=net.SplitHostPort(r.RemoteAddr)
 if e!=nil||ip!="127.0.0.1"||r.Host!="127.0.0.1:18862"||r.Header.Get("Origin")!=""{http.Error(w,"local UI only",403);return}
 if r.URL.Path=="/control/live-preview"&&r.Method=="POST"&&r.Header.Get("X-E1-Local-Control")=="1"&&func()bool{media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));return err==nil&&media=="application/json"}(){m.previewASR(w,r);return}
 m.mu.Lock();defer m.mu.Unlock()
 if r.Method=="GET"{
  switch r.URL.Path{
  case "/pair/status","/control/status":localJSON(w,200,m.statusLocked())
  case "/control/library":if m.live==nil{http.NotFound(w,r);return};localJSON(w,200,m.live.libraryStatus())
  case "/control/clock":localJSON(w,200,map[string]bool{"enabled":m.disk.AutoClock==nil||*m.disk.AutoClock})
  case "/control/sync/status":if m.live==nil{http.NotFound(w,r);return};localJSON(w,200,m.live.status())
  case "/pair/qr":
   if m.phase!="ready"||len(m.png)==0||m.expires<=time.Now().Unix(){http.NotFound(w,r);return}
   w.Header().Set("Content-Type","image/png");_,_=w.Write(m.png)
  default:http.NotFound(w,r)
  };return
 }
 // No CORS, no cookie auth, no simple cross-site form writes or DNS rebinding.
 media,_,mediaErr:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if r.Method!="POST"||mediaErr!=nil||media!="application/json"||r.Header.Get("X-E1-Local-Control")!="1"{http.Error(w,"local control request rejected",403);return}
 if r.URL.Path=="/control/sync/recorder"{
  if m.live==nil{http.NotFound(w,r);return}
  var h recordHeartbeat
  dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,512));dec.DisallowUnknownFields()
  var extra any
  if dec.Decode(&h)!=nil||dec.Decode(&extra)!=io.EOF||m.live.update(h,time.Now())!=nil{http.Error(w,"invalid recorder heartbeat",400);return}
  localJSON(w,200,map[string]bool{"ok":true});return
 }
 if m.phase=="migrating"||m.migrationBlocked{localJSON(w,409,map[string]string{"error":"服务器迁移中或等待恢复，请稍后"});return}
 if r.URL.Path=="/control/clock"{
  var v struct{Enabled *bool `json:"enabled"`}
  dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,512));dec.DisallowUnknownFields()
  var extra any;if dec.Decode(&v)!=nil||v.Enabled==nil||dec.Decode(&extra)!=io.EOF{http.Error(w,"invalid clock setting",400);return}
  next:=m.disk;next.AutoClock=v.Enabled
  if e=m.commitLocked(next);e!=nil{http.Error(w,"cannot save clock setting",500);return}
  localJSON(w,200,map[string]bool{"enabled":*v.Enabled});return
 }
 if r.URL.Path=="/control/library/consume-delete"{
  if m.live==nil{http.NotFound(w,r);return}
  m.live.consumeDelete();localJSON(w,200,map[string]bool{"accepted":true});return
 }
 if r.URL.Path=="/control/library/action"{
  var v struct{ID string `json:"id"`;Action string `json:"action"`;Confirm bool `json:"confirm"`}
  dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,2048));dec.DisallowUnknownFields();var extra any
  if dec.Decode(&v)!=nil||dec.Decode(&extra)!=io.EOF||!validHex(v.ID,32)||!v.Confirm||(v.Action!="sync"&&v.Action!="delete_cloud"&&v.Action!="delete_both"&&v.Action!="local_deleted")||m.live==nil||m.disk.Token==""{http.Error(w,"invalid file action or unbound",400);return}
  if e=m.live.requestFile(m.disk.Generation,v.ID,v.Action);e!=nil{localJSON(w,409,map[string]string{"error":e.Error()});return}
  localJSON(w,200,map[string]bool{"accepted":true});return
 }
 var v struct{Origin string `json:"origin"`;Confirm bool `json:"confirm"`}
 dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,2048));dec.DisallowUnknownFields()
 if e=dec.Decode(&v);e!=nil{http.Error(w,"invalid control request",400);return}
 var extra any;if dec.Decode(&extra)!=io.EOF{http.Error(w,"invalid control request",400);return}
 var err error
 switch r.URL.Path{
 case "/control/pair/start":err=m.startPairLocked()
 case "/control/pair/cancel":
  if m.disk.Pending!=nil||m.disk.Token!=""{err=errors.New("绑定已提交，不能取消")}else{m.stopLocked();m.idleLocked("配对已取消")}
 case "/control/migrate":
  if !v.Confirm{err=errors.New("请确认服务器迁移");break}
  err=m.startMigrationLocked(v.Origin)
 case "/control/config":
  m.migrationResult=""
  if !v.Confirm{err=errors.New("请确认服务器地址变更");break}
  if m.phase=="binding"||m.phase=="unbinding"{err=errors.New("正在完成绑定操作，请稍后");break}
  next,e:=changeManagedOrigin(m.disk,v.Origin);err=e
  if err==nil&&next.Generation!=m.disk.Generation{
   // Persist first, then cancel paired workers. No old token is retained
   // for the new server; user is told old server may remain bound.
   if err=m.commitLocked(next);err==nil{m.stopLocked();m.online=false;m.idleLocked("服务器地址已保存，请重新绑定")}
  }
 case "/control/unbind":
  m.migrationResult=""
  if !v.Confirm{err=errors.New("请确认解绑")}else{err=m.unbindLocked()}
 case "/control/sync/retry":
  if m.live==nil||m.disk.Token==""||m.disk.Pending!=nil||m.phase=="unbinding"{err=errors.New("请先完成绑定");break}
  if !m.live.requestRetry(m.disk.Generation,time.Now()){err=errors.New("请稍后再重试")}
 case "/control/sync/history":
  if m.live==nil||!v.Confirm||m.disk.Token==""||m.disk.Pending!=nil{err=errors.New("请先完成绑定并确认历史录音上传");break}
  m.live.requestHistory(m.disk.Generation)
 case "/control/forget":
  m.migrationResult=""
  if !v.Confirm{err=errors.New("请确认仅解除本机绑定");break}
  if m.phase=="binding"||m.phase=="unbinding"{err=errors.New("正在完成操作，请稍后");break}
  next,e:=forgetManaged(m.disk);err=e
  if err==nil{err=m.commitLocked(next)}
  if err==nil{m.stopLocked();m.online=false;m.idleLocked("本机已解绑；旧服务器如仍可访问请在 PWA 中解绑")}
 default:http.NotFound(w,r);return
 }
 if err!=nil{localJSON(w,409,map[string]string{"error":err.Error()});return}
 localJSON(w,200,m.statusLocked())
}
func runManagedService(dir string,out io.Writer,live bool,db,sqlite,root,proc string)error{
 if e:=privateDir(dir);e!=nil{return e}
 path:=filepath.Join(dir,"managed.lock")
 if st,e:=os.Lstat(path);e==nil&&!st.Mode().IsRegular(){return errors.New("unsafe manager lock")}
 lock,e:=os.OpenFile(path,os.O_CREATE|os.O_RDWR,0600);if e!=nil{return e};defer lock.Close()
 if e=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return errors.New("another manager is running")}
 if e=migrationRecover(dir);e!=nil{return errors.New("server migration recovery failed")}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 m,e:=newManagedService(ctx,dir);if e!=nil{return e}
 ln,e:=net.Listen("tcp4","127.0.0.1:18862");if e!=nil{return e};defer ln.Close()
 if live{m.live=newLiveControl()}
 srv:=&http.Server{Handler:m,ReadHeaderTimeout:3*time.Second,ReadTimeout:5*time.Second,WriteTimeout:5*time.Second,MaxHeaderBytes:4096}
 done:=make(chan error,1);go func(){done<-srv.Serve(ln)}()
 go m.monitor()
 if live{m.previewRoot=root;m.previewProc=proc;go m.liveWorker(db,sqlite,root,proc,out);fmt.Fprintln(out,"E1_RUNTIME_READY; new recordings only until explicit history consent")}else{fmt.Fprintln(out,"E1_MANAGED_READY; isolated config and queue; no real audio or upload")}
 select{case <-ctx.Done():case e=<-done:if !errors.Is(e,http.ErrServerClosed){return e}}
 m.mu.Lock();m.stopLocked();m.mu.Unlock()
 shutdown,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 _=srv.Shutdown(shutdown);return srv.Close()
}
