package main

// Pairing only: use the E1 protocol sources staged by build-agent.sh. Never
// register a recording, upload audio, or invoke an AI endpoint in this phase.
import (
 "bytes"
 "context"
 "crypto/rand"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "sync"
 "time"

 qrcode "github.com/skip2/go-qrcode"
)

func validHex(v string,n int)bool{if len(v)!=n*2{return false};b,e:=hex.DecodeString(v);return e==nil&&hex.EncodeToString(b)==v}
func randomHex(n int)(string,error){b:=make([]byte,n);_,e:=rand.Read(b);return hex.EncodeToString(b),e}
func digest(b []byte)string{v:=sha256.Sum256(b);return hex.EncodeToString(v[:])}
func privateDir(dir string)error{st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return errors.New("private directory required")};return nil}
func readPrivate(path string,v any)error{
 st,e:=os.Lstat(path);if e!=nil{return e};if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>16384{return errors.New("invalid private state")}
 f,e:=os.Open(path);if e!=nil{return e};defer f.Close()
 d:=json.NewDecoder(io.LimitReader(f,16385));d.DisallowUnknownFields()
 if e=d.Decode(v);e!=nil{return e};if d.Decode(new(any))!=io.EOF{return errors.New("trailing private state")};return nil
}
func atomicJSON(path string,v any)error{
 dir:=filepath.Dir(path);if e:=privateDir(dir);e!=nil{return e}
 f,e:=os.CreateTemp(dir,".pair-");if e!=nil{return e};defer os.Remove(f.Name());defer f.Close()
 if e=json.NewEncoder(f).Encode(v);e!=nil{return e}
 if e=f.Sync();e!=nil{return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),path);e!=nil{return e}
 d,e:=os.Open(dir);if e!=nil{return e};defer d.Close();return d.Sync()
}
// Retain the exact E1 server-config helper dependencies; the Android manager
// uses its own single atomic binding file rather than E1's preview files.
type savedBinding struct{Device,Origin,Token,Generation string}
type pendingPair struct{Payload pairPayload `json:"payload"`;Token string `json:"token"`}
type pairStart struct{
 Device string `json:"device_id"`
 Nonce string `json:"nonce"`
 Public string `json:"public_key"`
 SecretHash string `json:"secret_hash"`
 PollHash string `json:"poll_hash"`
}
type pairPoll struct{Nonce string `json:"nonce"`;Token string `json:"poll_token"`}
type pairPollReply struct{State string `json:"state"`;Envelope *pairEnvelope `json:"envelope,omitempty"`}
type enrollRequest struct{Device string `json:"device_id"`;Nonce string `json:"nonce"`;Grant string `json:"grant"`;TokenHash string `json:"token_hash"`}
type deviceReply struct{Device string `json:"device_id"`;Bound bool `json:"bound"`;Revoked bool `json:"revoked"`}
type cloudDisk struct{
 Schema int `json:"schema"`
 Device string `json:"device_id"`
 Origin string `json:"server_origin"`
 Token string `json:"device_token,omitempty"`
 Pending *pendingPair `json:"pending,omitempty"`
}
type pairView struct{
 Device string `json:"device_id"`
 Origin string `json:"server_origin"`
 State string `json:"state"`
 Bound bool `json:"bound"`
 Online bool `json:"online"`
 Message string `json:"message"`
 Expires int64 `json:"expires,omitempty"`
 PNG []byte `json:"qr_png,omitempty"`
}
type cloudManager struct{
 mu sync.Mutex
 dir string
 disk cloudDisk
 phase,message string
 png []byte
 expires int64
 online bool
 active bool
 cancel context.CancelFunc
 epoch uint64
 client *http.Client
 encodeQR func(string,qrcode.RecoveryLevel,int)([]byte,error)
 storageFailed bool
 syncCancel context.CancelFunc
}
func cloudValid(s cloudDisk)bool{
 if s.Schema!=1||!validHex(s.Device,16){return false}
 if s.Origin!=""{o,e:=canonicalServerOrigin(s.Origin);if e!=nil||o!=s.Origin{return false}}
 if s.Token!=""&&(!validHex(s.Token,32)||s.Origin==""||s.Pending!=nil){return false}
 if p:=s.Pending;p!=nil{return s.Origin!=""&&validHex(p.Token,32)&&p.Payload.Device==s.Device&&p.Payload.Origin==s.Origin&&validHex(p.Payload.Grant,32)&&validHex(p.Payload.Nonce,16)&&p.Payload.Expires>0}
 return true
}
func cloudHTTP(roots *x509.CertPool)*http.Client{
 return &http.Client{Transport:&http.Transport{TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12,RootCAs:roots},MaxIdleConns:2,MaxIdleConnsPerHost:1,IdleConnTimeout:15*time.Second,TLSHandshakeTimeout:8*time.Second,ResponseHeaderTimeout:10*time.Second,DisableCompression:true},Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
}
func newCloud(dir string,client *http.Client)(*cloudManager,error){
 m:=&cloudManager{dir:dir,client:client,encodeQR:qrcode.Encode}
 if e:=privateDir(dir);e!=nil{return nil,e}
 if e:=readPrivate(filepath.Join(dir,"cloud-binding.json"),&m.disk);os.IsNotExist(e){
  id,e:=randomHex(16);if e!=nil{return nil,e}
  m.disk=cloudDisk{Schema:1,Device:id};if e=m.save(m.disk);e!=nil{return nil,e}
 }else if e!=nil||!cloudValid(m.disk){return nil,errors.New("invalid cloud binding state")}
 m.idle("");return m,nil
}
func(m *cloudManager)save(s cloudDisk)error{
 if !cloudValid(s){return errors.New("invalid cloud binding")}
 if e:=atomicJSON(filepath.Join(m.dir,"cloud-binding.json"),s);e!=nil{m.storageFailed=true;return errors.New("binding state not durably saved; restart to recover")};m.disk=s;return nil
}
func(m *cloudManager)idle(message string){
 m.active=false;m.cancel=nil;m.png=nil;m.expires=0;m.message=message
 switch{case m.disk.Pending!=nil:m.phase="recovering";case m.disk.Token!="":m.phase="bound";case m.disk.Origin=="":m.phase="unconfigured";default:m.phase="unbound"}
}
func(m *cloudManager)view(qr bool)pairView{
 p:=pairView{Device:m.disk.Device,Origin:m.disk.Origin,State:m.phase,Bound:m.disk.Token!="",Online:m.online,Message:m.message,Expires:m.expires}
 if qr&&m.phase=="ready"&&time.Now().Unix()<m.expires{p.PNG=m.png}
 return p
}
func(m *cloudManager)begin(d time.Duration)(context.Context,uint64){
 m.epoch++;ctx,cancel:=context.WithTimeout(context.Background(),d);m.cancel=cancel;m.active=true;return ctx,m.epoch
}
func(m *cloudManager)finish(epoch uint64,msg string){
 m.mu.Lock();defer m.mu.Unlock();if m.epoch!=epoch{return};if m.cancel!=nil{m.cancel()};m.idle(msg);m.client.CloseIdleConnections()
}
func(m *cloudManager)post(ctx context.Context,origin,path,token string,input,out any)(int,error){
 raw,e:=json.Marshal(input);if e!=nil{return 0,e}
 req,e:=http.NewRequestWithContext(ctx,"POST",origin+path,bytes.NewReader(raw));if e!=nil{return 0,e}
 req.Header.Set("Content-Type","application/json")
 if token!=""{req.Header.Set("Authorization","Bearer "+token)}
 res,e:=m.client.Do(req);if e!=nil{return 0,e};defer res.Body.Close()
 b,e:=io.ReadAll(io.LimitReader(res.Body,16385));if e!=nil||len(b)>16384{return res.StatusCode,errors.New("invalid server response")}
 if res.StatusCode!=200{return res.StatusCode,nil}
 return res.StatusCode,json.Unmarshal(b,out)
}
func(m *cloudManager)must(ctx context.Context,origin,path,token string,input,out any)error{
 code,e:=m.post(ctx,origin,path,token,input,out)
 if e!=nil{return errors.New("HTTPS connection failed; check network, DNS, time and certificate")}
 if code!=200{return fmt.Errorf("server returned HTTP %d",code)};return nil
}
func(m *cloudManager)command(r request,uid uint32)(pairView,error){
 m.mu.Lock();defer m.mu.Unlock()
 if uid!=0&&uid!=1000{return pairView{},errors.New("unauthorized")}
 if r.Op=="pair_status"{return m.view(uid==1000),nil}
 if m.storageFailed{return pairView{},errors.New("binding persistence unavailable; restart to recover")}
 if uid!=1000{return pairView{},errors.New("OEM UI only")}
 if r.Op=="pair_cancel"{
  if m.disk.Pending!=nil||m.disk.Token!=""{return m.view(false),nil}
  if m.active{m.phase="cancelling";m.png=nil;if m.cancel!=nil{m.cancel()}};return m.view(false),nil
 }
 if m.active{return pairView{},errors.New("binding operation busy")}
 switch r.Op{
 case "pair_migrate":
  if !r.Confirm{return pairView{},errors.New("请确认服务器迁移")}
  if e:=m.startMigrationLocked(r.Origin);e!=nil{return pairView{},e}
 case "pair_config":
  if m.disk.Pending!=nil||m.disk.Token!=""{return pairView{},errors.New("unbind first")}
  origin,e:=canonicalServerOrigin(r.Origin);if e!=nil{return pairView{},e}
  next:=m.disk;next.Origin=origin
  if e=m.save(next);e!=nil{return pairView{},e};m.online=false;m.idle("服务器地址已保存")
 case "pair_start":
  if m.disk.Origin==""||m.disk.Token!=""||m.disk.Pending!=nil{return pairView{},errors.New("configure server or finish existing binding first")}
  ctx,epoch:=m.begin(5*time.Minute);m.phase="starting";m.message="正在连接服务器";m.online=false
  go m.pair(ctx,epoch,m.disk)
 case "pair_verify":
  if m.disk.Pending!=nil||m.disk.Token!=""{ctx,epoch:=m.begin(35*time.Second);m.phase="checking";m.online=false;go m.verify(ctx,epoch,m.disk,false)}
 case "pair_unbind":
  if !r.Confirm||m.disk.Token==""||m.disk.Pending!=nil{return pairView{},errors.New("confirm unbind")}
  if m.syncCancel!=nil{m.syncCancel()}
  ctx,epoch:=m.begin(20*time.Second);m.phase="unbinding";m.online=false;go m.verify(ctx,epoch,m.disk,true)
 default:return pairView{},errors.New("unsupported pairing operation")
 }
 return m.view(false),nil
}
func(m *cloudManager)pair(ctx context.Context,epoch uint64,s cloudDisk){
 msg:="配对未完成，请重试";defer func(){m.finish(epoch,msg)}()
 ch,e:=createChallenge(s.Device,"",time.Now());if e!=nil{return}
 poll,e:=randomHex(32);if e!=nil{return};d:=ch.descriptor;q:=pairPoll{d.Nonce,poll}
 var started struct{Expires int64 `json:"expires"`}
 if e=m.must(ctx,s.Origin,"/v2/pair/start","",pairStart{d.Device,d.Nonce,d.Public,digest([]byte(d.Secret)),digest([]byte(poll))},&started);e!=nil{msg=e.Error();return}
 pending:=false
 defer func(){if !pending{clean,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel();var v map[string]bool;_,_=m.post(clean,s.Origin,"/v2/pair/cancel","",q,&v)}}()
 if started.Expires<=time.Now().Unix()||started.Expires>time.Now().Add(6*time.Minute).Unix(){return}
 if t:=time.Unix(started.Expires,0);t.Before(ch.expires){ch.expires=t}
 txt,e:=compactDescriptor(d);if e!=nil{return}
 png,e:=m.encodeQR(txt,qrcode.Medium,288);if e!=nil{return}
 m.mu.Lock();if m.epoch!=epoch||ctx.Err()!=nil{m.mu.Unlock();return}
 m.phase="ready";m.message="请使用搜狗之约 APP 扫码";m.png=png;m.expires=ch.expires.Unix();m.online=true;m.mu.Unlock()
 for time.Now().Before(ch.expires){
  var reply pairPollReply
  code,e:=m.post(ctx,s.Origin,"/v2/pair/poll","",q,&reply)
  if e==nil&&code==200{
   if reply.State=="approved"&&reply.Envelope!=nil{
    payload,e:=ch.open(*reply.Envelope,time.Now());if e!=nil||payload.Origin!=s.Origin||payload.Device!=s.Device{return}
    token,e:=randomHex(32);if e!=nil{return}
    m.mu.Lock();if m.epoch!=epoch||ctx.Err()!=nil{m.mu.Unlock();return}
    next:=m.disk;next.Pending=&pendingPair{Payload:payload,Token:token}
    if e=m.save(next);e!=nil{m.mu.Unlock();msg="无法保存待确认绑定";return}
    pending=true;m.phase="binding";m.png=nil;m.expires=0;m.mu.Unlock()
    msg=m.recover(ctx,epoch,next);return
   }
   if reply.State!="waiting"||reply.Envelope!=nil{return}
  }else if code==403{msg="二维码已失效";return}
  select{case <-ctx.Done():return;case <-time.After(2*time.Second):}
 }
 msg="二维码已过期"
}
// E2-specific build identity. Do not alter the E1P2 descriptor or enrollment
// payload, since existing servers reject unknown fields. Old servers remain
// usable for pairing; identity is an additive authenticated endpoint.
func(m *cloudManager)reportModel(ctx context.Context,origin,device,token string)string{
 var reply map[string]string
 code,e:=m.post(ctx,origin,"/v2/device/identity",token,map[string]string{"device_id":device,"model":"E2"},&reply)
 if code==404{return "服务器尚未支持型号识别"}
 if e!=nil||code!=200||reply["model"]!="E2"||reply["device_id"]!=device{return "设备型号尚未确认"}
 return "设备型号 E2 已确认"
}
func(m *cloudManager)recover(ctx context.Context,epoch uint64,s cloudDisk)string{
 p:=s.Pending;if p==nil{return "没有待恢复绑定"}
 req:=map[string]string{"device_id":s.Device}
 var reply deviceReply
 code,e:=m.post(ctx,s.Origin,"/v2/device/status",p.Token,req,&reply)
 if e!=nil{return "网络不可用，待确认绑定已保留"}
 if code==401&&time.Now().Unix()<p.Payload.Expires{
  var enrolled deviceReply
  e=m.must(ctx,s.Origin,"/v1/devices/enroll","",enrollRequest{s.Device,p.Payload.Nonce,p.Payload.Grant,digest([]byte(p.Token))},&enrolled)
  if e!=nil||!enrolled.Bound||enrolled.Device!=s.Device{return "注册尚未确认，请刷新状态"}
  code,e=m.post(ctx,s.Origin,"/v2/device/status",p.Token,req,&reply)
 }
 if e!=nil{return "网络不可用，待确认绑定已保留"}
 modelMessage:=""
 if code==200&&reply.Bound&&reply.Device==s.Device{modelMessage=m.reportModel(ctx,s.Origin,s.Device,p.Token)}
 m.mu.Lock();defer m.mu.Unlock();if m.epoch!=epoch{return "绑定状态已变化"}
 next:=m.disk
 if code==200&&reply.Bound&&reply.Device==s.Device{next.Token=p.Token;next.Pending=nil;if e=m.save(next);e!=nil{return "绑定已提交，等待本机保存"};m.online=true;return "绑定成功 · "+modelMessage}
 if code==401&&time.Now().Unix()>=p.Payload.Expires{next.Pending=nil;if e=m.save(next);e==nil{return "绑定授权已过期，请重新扫码"}}
 return "服务器尚未确认绑定，请刷新状态"
}
func(m *cloudManager)verify(ctx context.Context,epoch uint64,s cloudDisk,unbind bool){
 msg:="网络不可用，保留本机绑定";defer func(){m.finish(epoch,msg)}()
 if s.Pending!=nil{msg=m.recover(ctx,epoch,s);return}
 path:="/v2/device/status";if unbind{path="/v2/device/unbind"}
 var reply deviceReply;code,e:=m.post(ctx,s.Origin,path,s.Token,map[string]string{"device_id":s.Device},&reply)
 if e!=nil{return}
 modelMessage:=""
 if !unbind&&code==200&&reply.Bound&&reply.Device==s.Device{modelMessage=m.reportModel(ctx,s.Origin,s.Device,s.Token)}
 m.mu.Lock();defer m.mu.Unlock();if m.epoch!=epoch{return}
 if unbind&&(code==401||code==200&&reply.Revoked){
  next:=m.disk;next.Token="";next.Pending=nil
  if e=m.save(next);e!=nil{msg="解绑状态保存失败";return};m.online=true;msg="已解绑，录音保留";return
 }
 if !unbind&&code==200&&reply.Bound&&reply.Device==s.Device{m.online=true;msg="服务器连接正常 · "+modelMessage}else{
  m.online=false
  if !unbind&&(code==401||code==403){msg=fmt.Sprintf("服务器认证未确认（HTTP %d），保留本机绑定",code)}
 }
}
func(m *cloudManager)restore(){
 m.mu.Lock();defer m.mu.Unlock()
 if m.disk.Pending!=nil||m.disk.Token!=""{ctx,epoch:=m.begin(35*time.Second);m.phase="checking";go m.verify(ctx,epoch,m.disk,false)}
}
