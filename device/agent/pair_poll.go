package main

import (
 "bytes"
 "context"
 "crypto/x509"
 "net"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "os/signal"
 "path/filepath"
 "syscall"
 "time"
)

type pairStart struct {
 Device string `json:"device_id"`
 Nonce string `json:"nonce"`
 Public string `json:"public_key"`
 SecretHash string `json:"secret_hash"`
 PollHash string `json:"poll_hash"`
}
type pairPoll struct {
 Nonce string `json:"nonce"`
 Token string `json:"poll_token"`
}
type pairPollReply struct {
 State string `json:"state"`
 Envelope *pairEnvelope `json:"envelope,omitempty"`
}
type pairHTTPError struct{status int}
func(e *pairHTTPError)Error()string{return fmt.Sprintf("pairing endpoint returned HTTP %d",e.status)}
func pairStartMessage(e error)string{
 var status *pairHTTPError;var unknown x509.UnknownAuthorityError;var invalid x509.CertificateInvalidError;var host x509.HostnameError;var dns *net.DNSError
 switch{
 case errors.As(e,&status):
  if status.status==503{return "服务器未就绪（503），请检查存储配置"};return fmt.Sprintf("配对接口异常（HTTP %d）",status.status)
 case errors.As(e,&unknown):return "服务器证书不受信任"
 case errors.As(e,&invalid):return "服务器证书过期或设备时间异常"
 case errors.As(e,&host):return "服务器证书域名不匹配"
 case errors.As(e,&dns):return "域名解析失败，请检查 Wi-Fi 和服务器地址"
 default:return "无法连接 HTTPS 服务器，请检查网络和设备时间"
 }
}
func pairPost(ctx context.Context,c *uploadClient,path string,v,out any)error{
 raw,e:=json.Marshal(v);if e!=nil{return e}
 req,e:=http.NewRequestWithContext(ctx,"POST",c.base+path,bytes.NewReader(raw));if e!=nil{return e}
 req.Header.Set("Content-Type","application/json")
 res,e:=c.client.Do(req);if e!=nil{return fmt.Errorf("pairing HTTPS request failed: %w",e)}
 defer res.Body.Close()
 if res.StatusCode!=200{return &pairHTTPError{res.StatusCode}}
 data,e:=io.ReadAll(io.LimitReader(res.Body,16385));if e!=nil||len(data)>16384{return errors.New("invalid pairing reply")}
 return json.Unmarshal(data,out)
}
// Registration and polling never open a LAN port. The only listener is the
// existing loopback UI PNG/status endpoint used by UI09.
func runServerPairPreview(dir,ip string,out io.Writer)error{
 cfg,e:=loadServerConfig(dir);if e!=nil{return e}
 for _,name:=range []string{"binding.json","pending.json","descriptor.json"}{if _,e:=os.Lstat(filepath.Join(dir,name));!errors.Is(e,os.ErrNotExist){return errors.New("fresh preview directory required")}}
 cleanupPID,e:=registerPreviewPID(dir);if e!=nil{return e};defer cleanupPID()
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 ctx,cancel:=context.WithTimeout(ctx,5*time.Minute);defer cancel()
 dev,e:=randomHex(16);if e!=nil{return e}
 ch,e:=createChallenge(dev,"",time.Now());if e!=nil{return e}
 poll,e:=randomHex(32);if e!=nil{return e}
 c,e:=newPreviewClient(dir,ip,cfg.Origin,poll);if e!=nil{return e};defer c.close()
 d:=ch.descriptor
 var started struct{Expires int64 `json:"expires"`}
 start:=pairStart{d.Device,d.Nonce,d.Public,digest([]byte(d.Secret)),digest([]byte(poll))}
 if e=pairPost(ctx,c,"/v2/pair/start",start,&started);e!=nil{return e}
 if started.Expires<=time.Now().Unix()||started.Expires>time.Now().Add(6*time.Minute).Unix(){return errors.New("pairing server returned invalid expiry")}
 if t:=time.Unix(started.Expires,0);t.Before(ch.expires){ch.expires=t}
 view,closeView,e:=startLocalPairView(ch);if e!=nil{return e};defer closeView()
 // Readiness marker contains only a non-secret state, not the QR/secret.
 if e=atomicJSON(filepath.Join(dir,"descriptor.json"),map[string]string{"state":"ready"});e!=nil{return e}
 fmt.Fprintln(out,"E1_PWA_QR_READY; HTTPS session registered; no LAN listener")
 var payload pairPayload
 for {
  if now,e:=loadServerConfig(dir);e!=nil||now!=cfg{return errors.New("server config changed during pairing")}
  if !time.Now().Before(ch.expires){return errors.New("pairing QR expired")}
  var reply pairPollReply
  if e=pairPost(ctx,c,"/v2/pair/poll",pairPoll{d.Nonce,poll},&reply);e!=nil{return e}
  switch reply.State{
  case "waiting":if reply.Envelope!=nil{return errors.New("unexpected envelope")}
  case "approved":
   if reply.Envelope==nil{return errors.New("missing authorized envelope")}
   payload,e=ch.open(*reply.Envelope,time.Now());if e!=nil{return e}
   if payload.Origin!=cfg.Origin{return errors.New("pairing origin does not match configured server")}
  default:return errors.New("unknown pairing state")
  }
  if reply.State=="approved"{break}
  select{case <-ctx.Done():return errors.New("preview pairing timed out");case <-time.After(2*time.Second):}
 }
 view.set("binding")
 token,e:=randomHex(32);if e!=nil{return e}
 pending:=pendingPair{payload,token}
 pendingPath:=filepath.Join(dir,"pending.json")
 if e=atomicJSON(pendingPath,pending);e!=nil{return e}
 if now,e:=loadServerConfig(dir);e!=nil||now!=cfg{return errors.New("server config changed before enrollment")}
 if e=sendEnrollment(ctx,c,pending);e!=nil{return e}
 pending=pendingPair{};if e=readPrivate(pendingPath,&pending);e!=nil{return e}
 if e=sendEnrollment(ctx,c,pending);e!=nil{return e}
 if now,e:=loadServerConfig(dir);e!=nil||now!=cfg{return errors.New("server config changed before binding commit")}
 b:=savedBinding{Device:pending.Payload.Device,Origin:cfg.Origin,Token:pending.Token,Generation:cfg.Generation}
 if e=atomicJSON(filepath.Join(dir,"binding.json"),b);e!=nil{return e}
 if e=os.Remove(pendingPath);e!=nil{return e}
 if e=os.Remove(filepath.Join(dir,"descriptor.json"));e!=nil{return e}
 fmt.Fprintln(out,"PASS: E1 obtained encrypted grant via configured HTTPS origin; token generated locally; binding persisted")
 fmt.Fprintln(out,"PASS: E1_PAIR_PREVIEW_BOUND")
 view.set("bound");select{case <-ctx.Done():case <-time.After(5*time.Second):}
 return nil
}
