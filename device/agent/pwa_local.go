package main
import(
 "context"
 "encoding/json"
 "errors"
 "net"
 "net/http"
 "sync"
 "time"
 qrcode "github.com/skip2/go-qrcode"
)
type localPairView struct{
 mu sync.Mutex
 state string
 png []byte
 expires int64
}
func(v *localPairView)set(state string){v.mu.Lock();defer v.mu.Unlock();v.state=state;if state!="ready"{v.png=nil}}
func(v *localPairView)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 if e!=nil||peer!="127.0.0.1"||r.Host!="127.0.0.1:18862"||r.Method!="GET"||r.Header.Get("Origin")!=""{http.Error(w,"local UI only",403);return}
 v.mu.Lock();defer v.mu.Unlock()
 switch r.URL.Path{
 case "/pair/status":
  w.Header().Set("Content-Type","application/json");_ =json.NewEncoder(w).Encode(map[string]any{"state":v.state,"expires":v.expires})
 case "/pair/qr":
  if v.state!="ready"||len(v.png)==0||time.Now().Unix()>=v.expires{http.NotFound(w,r);return}
  w.Header().Set("Content-Type","image/png");_,_=w.Write(v.png)
 default:http.NotFound(w,r)
 }
}
func startLocalPairView(ch *pairChallenge)(*localPairView,func(),error){
 text,e:=compactDescriptor(ch.descriptor);if e!=nil{return nil,nil,e}
 // Integral QR modules + quiet zone. No scaled, blurred rendering.
 png,e:=qrcode.Encode(text,qrcode.Medium,224);if e!=nil{return nil,nil,e}
 ln,e:=net.Listen("tcp4","127.0.0.1:18862");if e!=nil{return nil,nil,errors.New("local pairing UI port already occupied")}
 v:=&localPairView{state:"ready",png:png,expires:ch.expires.Unix()}
 srv:=&http.Server{Handler:v,ReadHeaderTimeout:3*time.Second,ReadTimeout:4*time.Second,WriteTimeout:4*time.Second,MaxHeaderBytes:4096}
 go srv.Serve(ln)
 return v,func(){ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel();_ =srv.Shutdown(ctx);_ =srv.Close()},nil
}
