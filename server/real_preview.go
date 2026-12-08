package main
import(
 "bytes"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "strings"
)
type realAllow struct{
 MP3 uploadIdentity `json:"mp3"`
 WAV uploadIdentity `json:"wav"`
}
func readRealAllow(path string)(realAllow,error){
 var v realAllow
 if e:=readPrivateJSON(path,&v);e!=nil{return v,e}
 if !validUpload(v.MP3)||!validUpload(v.WAV)||v.MP3.Format!="mp3"||v.WAV.Format!="wav"||v.MP3.Device!=v.WAV.Device||v.MP3.Record!=v.WAV.Record{return v,errors.New("invalid one-sample admission")}
 return v,nil
}
type realGate struct{base http.Handler;api *api;peer string;allow realAllow}
func(g *realGate)ServeHTTP(w http.ResponseWriter,r *http.Request){
 if !strings.HasPrefix(r.URL.Path,"/v1/uploads/"){g.base.ServeHTTP(w,r);return}
 peer,_,e:=net.SplitHostPort(r.RemoteAddr)
 if r.TLS==nil||peer!=g.peer||e!=nil||r.Method!="POST"{http.Error(w,"preview peer rejected",403);return}
 action:=strings.TrimPrefix(r.URL.Path,"/v1/uploads/")
 limit:=int64(16384);if action=="chunk"{limit=chunkSize}
 b,e:=io.ReadAll(io.LimitReader(r.Body,limit+1));if e!=nil||int64(len(b))>limit{http.Error(w,"preview body too large",400);return}
 r.Body=io.NopCloser(bytes.NewReader(b))
 c,e:=decodeUploadRequest(w,r,action)
 if e!=nil||(c.uploadIdentity!=g.allow.MP3&&c.uploadIdentity!=g.allow.WAV){http.Error(w,"only explicitly admitted new sample accepted",403);return}
 r.Body=io.NopCloser(bytes.NewReader(b))
 g.api.ServeHTTP(w,r)
}
func verifyReal(dir,path string,out io.Writer)error{
 a,e:=readRealAllow(path);if e!=nil{return e}
 st,e:=os.Lstat(filepath.Join(dir,"db","app.sqlite"));if e!=nil||!st.Mode().IsRegular(){return errors.New("existing SQLite required")}
 s,e:=openStore(filepath.Join(dir,"db"));if e!=nil{return e};defer s.close()
 if e=s.assertWAL();e!=nil{return e}
 for _,id:=range []uploadIdentity{a.MP3,a.WAV}{
  v,e:=s.uploadStatus(id);if e!=nil||!v.Verified||v.Offset!=id.Bytes||!validHex(v.Receipt,32)||!verifyObject(s.objectPath(id),id.Bytes,id.SHA){return errors.New("verified sample not durable")}
  fmt.Fprintf(out,"PASS: %s %d bytes SHA256=%s; SQLite receipt and disk verified\n",id.Format,id.Bytes,id.SHA)
 }
 fmt.Fprintln(out,"PASS: REAL_SAMPLE_SERVER_VERIFIED")
 return nil
}
