package main

import (
 "context"
 "crypto/x509"
 "errors"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestLANCertificateIPAndTrust(t *testing.T){
 cert,ca,e:=makeLANTLS("192.168.10.15");if e!=nil{t.Fatal(e)}
 leaf,e:=x509.ParseCertificate(cert.Certificate[0]);if e!=nil{t.Fatal(e)}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM([]byte(ca)){t.Fatal("CA parse")}
 if _,e=leaf.Verify(x509.VerifyOptions{Roots:roots,DNSName:"192.168.10.15"});e!=nil{t.Fatal(e)}
 if _,e=leaf.Verify(x509.VerifyOptions{Roots:roots,DNSName:"192.168.10.16"});e==nil{t.Fatal("wrong address accepted")}
 for _,s:=range []string{"127.0.0.1","8.8.8.8","::1","0.0.0.0","192.168.1.999"}{if privateIPv4(s){t.Fatalf("non-private accepted: %s",s)}}
 for _,s:=range []string{"192.168.1.3","10.1.2.3","172.16.2.3"}{if !privateIPv4(s){t.Fatalf("valid private refused: %s",s)}}
}
func TestLANReceiverDurableAndRestricted(t *testing.T){
 cfg:=lanConfig{PeerIP:"127.0.0.1",Token:strings.Repeat("a",64),Device:strings.Repeat("b",32)}
 dir:=t.TempDir()
 s:=&lanReceiver{config:cfg,dir:dir}
 ts:=httptest.NewTLSServer(s);defer ts.Close()
 roots:=x509.NewCertPool();roots.AddCert(ts.Certificate())
 c,e:=newUploadClient(ts.URL,cfg.Token,roots);if e!=nil{t.Fatal(e)};defer c.close()
 ctx:=context.Background()
 mp,wv:=lanID(cfg.Device,"mp3"),lanID(cfg.Device,"wav")
 if _,e=c.call(ctx,"status",wv,wv);e==nil{t.Fatal("WAV unlocked before MP3")}
 bad:=mp;bad.Record=strings.Repeat("f",64)
 if _,e=c.call(ctx,"status",bad,bad);e==nil{t.Fatal("unknown recording accepted")}
 auth,e:=newUploadClient(ts.URL,strings.Repeat("c",64),roots);if e!=nil{t.Fatal(e)};defer auth.close()
 if _,e=auth.call(ctx,"status",mp,mp);e==nil{t.Fatal("wrong token accepted")}
 data:=lanBytes("mp3")
 wrong:=append([]byte(nil),data[:chunkSize]...);wrong[0]^=1
 if _,e=c.call(ctx,"chunk",mp,uploadChunk{mp,0,digest(wrong),wrong});e==nil{t.Fatal("nonfixture bytes accepted")}
 reply,e:=c.call(ctx,"chunk",mp,uploadChunk{mp,0,digest(data[:chunkSize]),data[:chunkSize]})
 if e!=nil||reply.Offset!=chunkSize{t.Fatalf("first disk chunk: %v",e)}
 reply,e=c.call(ctx,"chunk",mp,uploadChunk{mp,chunkSize,digest(data[chunkSize:2*chunkSize]),data[chunkSize:2*chunkSize]})
 var hf requestFailure;if !errors.As(e,&hf)||hf.status!=503{t.Fatalf("lost reply: %v",e)}
 reopened:=&lanReceiver{config:cfg,dir:dir}
 reply,e=reopened.diskStatus(mp);if e!=nil||reply.Offset!=2*chunkSize||reply.Verified{t.Fatal("reopened disk offset incorrect")}
 reply,e=c.call(ctx,"chunk",mp,uploadChunk{mp,2*chunkSize,digest(data[2*chunkSize:]),data[2*chunkSize:]})
 if e!=nil||reply.Offset!=mp.Bytes{t.Fatalf("tail disk chunk: %v",e)}
 reply,e=c.call(ctx,"commit",mp,mp);if e!=nil||!reply.Verified{t.Fatalf("MP3 commit: %v",e)}
 reply,e=reopened.diskStatus(mp);if e!=nil||!reply.Verified{t.Fatal("reopened receipt lost")}
 data=lanBytes("wav")
 for off:=0;off<len(data);{
  end:=off+chunkSize;if end>len(data){end=len(data)}
  reply,e=c.call(ctx,"chunk",wv,uploadChunk{wv,int64(off),digest(data[off:end]),data[off:end]})
  if e!=nil||reply.Offset!=int64(end){t.Fatalf("WAV chunk: %v",e)};off=end
 }
 reply,e=c.call(ctx,"commit",wv,wv);if e!=nil||!reply.Verified{t.Fatalf("WAV commit: %v",e)}
 // Corrupt committed data on disk: never return an old receipt.
 p:=filepath.Join(dir,"wav.bin");if e=os.WriteFile(p,[]byte("corruption"),0600);e!=nil{t.Fatal(e)}
 if _,e=reopened.diskStatus(wv);e==nil{t.Fatal("corrupt receiver data still verified")}
}
