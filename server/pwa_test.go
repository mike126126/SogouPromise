package main
import(
 "bytes"
 "crypto/tls"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"
 qrcodegen "github.com/skip2/go-qrcode"
)
func TestPWARealQRDecodeAndIsolation(t *testing.T){
 ch,e:=createChallenge(strings.Repeat("a",32),"http://192.168.1.11:18888",time.Now());if e!=nil{t.Fatal(e)}
 txt,e:=compactDescriptor(ch.descriptor);if e!=nil||len(txt)!=141{t.Fatal("bad compact code")}
 png,e:=qrcodegen.Encode(txt,qrcodegen.Medium,224);if e!=nil{t.Fatal(e)}
 got,e:=decodeQRImage(png);if e!=nil||got!=txt{t.Fatalf("QR decode round trip failed: %v",e)}
 if _,e=decodeQRImage([]byte("not image"));e==nil{t.Fatal("accepted invalid image")}
 d,e:=expandDescriptor(got);if e!=nil||d!=ch.descriptor{t.Fatal("bad descriptor")}
 root:=t.TempDir();if e=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(root);if e!=nil{t.Fatal(e)};defer s.close()
 a,e:=newAPI(s,"https://192.168.1.10:1234");if e!=nil{t.Fatal(e)}
 p,e:=newPWA(a,"192.168.1.10","192.168.1.11");if e!=nil{t.Fatal(e)}
 test:=func(method,path,peer,origin string,want int){
  t.Helper();r:=httptest.NewRequest(method,a.origin+path,bytes.NewReader([]byte("{}")));r.RemoteAddr=peer+":1234";r.TLS=&tls.ConnectionState{}
  if origin!=""{r.Header.Set("Origin",origin)};w:=httptest.NewRecorder();p.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s %s: %d expected %d",method,path,w.Code,want)}
 }
 test("GET","/","192.168.1.12","",200)
 test("GET","/v1/admin/devices","192.168.1.12","",401)
 test("POST","/v1/admin/pair/decode","192.168.1.12",a.origin,403)
 test("POST","/v1/admin/login","192.168.1.12","https://other.example",403)
 test("GET","/","8.8.8.8","",403)
 test("GET","/","192.168.1.11","",403)
}
