package main

import (
 "bytes"
 "context"
 "crypto/hmac"
 "crypto/sha1"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "encoding/xml"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net"
 "net/url"
 "os"
 "regexp"
 "strings"
 "sync"
 "time"
)

// Only server-side temporary credentials. Never expose an S3 URL or credential to PWA/E1.
type dogeStore struct {
 access, secret, bucket, prefix string
 client *http.Client
 creds dogeCredentials
 endpoint, physical string
 // Static S3 credentials use the supplied HTTPS endpoint/region. DogeCloud keeps its STS flow.
 region string
 pathStyle bool
 expiry int64
 mu sync.Mutex
 naming *originalNaming
}
type dogeCredentials struct {
 Access string `json:"accessKeyId"`
 Secret string `json:"secretAccessKey"`
 Token string `json:"sessionToken"`
}
var dogeLabel = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")
func providerClient() *http.Client {
 return &http.Client{Timeout: 10*time.Minute, CheckRedirect:func(_ *http.Request,_ []*http.Request)error{return http.ErrUseLastResponse}}
}
func newDogeStore() (*dogeStore,error) {
 a,b,n,p:=os.Getenv("SOGOU_DOGE_ACCESS_KEY"),os.Getenv("SOGOU_DOGE_SECRET_KEY"),os.Getenv("SOGOU_DOGE_BUCKET"),os.Getenv("SOGOU_DOGE_PREFIX")
 if a==""&&b==""&&n==""&&p==""{return nil,nil}
 if a==""||b==""||!dogeLabel.MatchString(n)||!dogeLabel.MatchString(p){return nil,errors.New("DogeCloud requires access key, secret key, bucket and unique lowercase prefix")}
 return &dogeStore{access:a,secret:b,bucket:n,prefix:p,client:providerClient()},nil
}
func mac256(key []byte,v string)[]byte{h:=hmac.New(sha256.New,key);h.Write([]byte(v));return h.Sum(nil)}
func (d *dogeStore) renew(ctx context.Context) error {
 if d.expiry>time.Now().Add(15*time.Minute).Unix(){return nil}
 const path="/auth/tmp_token.json"
 raw,_:=json.Marshal(map[string]any{"channel":"OSS_FULL","scopes":[]string{d.bucket}})
 h:=hmac.New(sha1.New,[]byte(d.secret));h.Write([]byte(path+"\n"));h.Write(raw)
 req,e:=http.NewRequestWithContext(ctx,"POST","https://api.dogecloud.com"+path,bytes.NewReader(raw));if e!=nil{return e}
 req.Header.Set("Authorization","TOKEN "+d.access+":"+hex.EncodeToString(h.Sum(nil)))
 req.Header.Set("Content-Type","application/json")
 res,e:=d.client.Do(req);if e!=nil{return dogeNetworkError("doge_token",e)}
 defer res.Body.Close()
 if res.StatusCode!=200{return fmt.Errorf("doge_token_http_%d",res.StatusCode)}
 var out struct{
  Code int
  ErrorCode string `json:"err_code"`
  Data struct{
   Credentials dogeCredentials
   ExpiredAt int64
   Buckets []struct{Name string; S3Bucket string; S3Endpoint string}
  }
 }
 if e=json.NewDecoder(io.LimitReader(res.Body,1<<20)).Decode(&out);e!=nil{return errors.New("doge_token_invalid_response")}
 if out.Code!=200{
  code:=fmt.Sprintf("doge_token_rejected_api_%d",out.Code)
  switch out.ErrorCode{
  case "ERROR_UNAUTHORIZED","ERROR_AUTHORIZATION_FAILED","ERROR_PARAMETER_MISSING","ERROR_PARAMETER_INVALID","ERROR_FORMAT_NOT_SUPPORTED","ERROR_INTERNAL_SERVER_ERROR","ERROR_TOO_FREQUENTLY","ERROR_API_NOT_FOUND","ERROR_PERMISSION_DENIED","ERROR_EXT_NOT_SUPPORTED","ERROR_NOT_FOUND","ERROR_TOO_MANY_DATA":
   code+=" ("+out.ErrorCode+")"
  }
  return errors.New(code)
 }
 c:=out.Data.Credentials
 if c.Access==""||c.Secret==""||c.Token==""||out.Data.ExpiredAt<=time.Now().Add(15*time.Minute).Unix(){return errors.New("doge_token_invalid")}
 for _,b:=range out.Data.Buckets{
  if b.Name!=d.bucket{continue}
  u,e:=url.Parse(b.S3Endpoint)
  if e!=nil||u.Scheme!="https"||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||(u.Path!=""&&u.Path!="/")||u.Port()!=""||!dogeLabel.MatchString(b.S3Bucket){return errors.New("doge_endpoint_invalid")}
  // Only known underlying storage hosts; fail closed on unrecognized providers.
  host:=u.Hostname()
  if !(strings.HasPrefix(host,"cos.")&&strings.HasSuffix(host,".myqcloud.com")||strings.HasPrefix(host,"oss-")&&strings.HasSuffix(host,".aliyuncs.com")){return errors.New("doge_endpoint_unsupported")}
  if d.physical!=""&&(d.physical!=b.S3Bucket||d.endpoint!=host){return errors.New("doge_bucket_changed")}
  d.creds=c;d.expiry=out.Data.ExpiredAt;d.endpoint=host;d.physical=b.S3Bucket
  return nil
 }
 return errors.New("doge_bucket_not_found")
}
func (d *dogeStore) objectKey(id uploadIdentity) string{
 return "sogoupromise/"+d.prefix+"/"+id.Device+"/"+id.Record+"/"+id.Format+"-"+id.SHA
}
func(d *dogeStore) namedKey(id uploadIdentity,rel string)string{
 if rel==""{return d.objectKey(id)}
 return "sogoupromise/"+d.prefix+"/audio/"+rel
}
// AWS SigV4 requires URI encoding every byte other than unreserved and slash.
func s3PathEscape(p string)string{
 const hex="0123456789ABCDEF"
 var out strings.Builder
 for i:=0;i<len(p);i++{c:=p[i];if c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||strings.ContainsRune("-._~/",rune(c)){out.WriteByte(c)}else{out.WriteByte('%');out.WriteByte(hex[c>>4]);out.WriteByte(hex[c&15])}}
 return out.String()
}
func(d *dogeStore) resolvedKey(id uploadIdentity)(string,error){
 if d.naming==nil{return d.objectKey(id),nil}
 rel,e:=d.naming.relative(id,true);return d.namedKey(id,rel),e
}
func (d *dogeStore) request(ctx context.Context,method,key,digest string, body io.Reader,n int64, signed bool)(*http.Response,error){
 return d.requestRange(ctx,method,key,digest,body,n,signed,"")
}
func(d *dogeStore) requestRange(ctx context.Context,method,key,digest string,body io.Reader,n int64,signed bool,rangeHeader string, conditional ...bool)(*http.Response,error){
 d.mu.Lock()
 region:=d.region
 if region==""{if e:=d.renew(ctx);e!=nil{d.mu.Unlock();return nil,e};region="automatic"}
 host:=d.physical+"."+d.endpoint
 path:="/"+key
 if d.pathStyle{host=d.endpoint;path="/"+d.physical+path}
 creds:=d.creds;d.mu.Unlock()
 u:=url.URL{Scheme:"https",Host:host,Path:path,RawPath:s3PathEscape(path)}
 req,e:=http.NewRequestWithContext(ctx,method,u.String(),body);if e!=nil{return nil,e}
 req.ContentLength=n
 req.Header.Set("Accept-Encoding","identity")
 if rangeHeader!=""{req.Header.Set("Range",rangeHeader)}
 protect:=len(conditional)>0&&conditional[0];if protect{req.Header.Set("If-None-Match","*")}
 if signed{
  now:=time.Now().UTC()
  date,stamp:=now.Format("20060102"),now.Format("20060102T150405Z")
  req.Header.Set("X-Amz-Date",stamp);req.Header.Set("X-Amz-Content-Sha256",digest)
  names:="host;x-amz-content-sha256;x-amz-date"
  headers:="host:"+host+"\n"+"x-amz-content-sha256:"+digest+"\n"+"x-amz-date:"+stamp+"\n"
  if creds.Token!=""{req.Header.Set("X-Amz-Security-Token",creds.Token);names+=";x-amz-security-token";headers+="x-amz-security-token:"+creds.Token+"\n"}
  if rangeHeader!=""{names=strings.Replace(names,"host;","host;range;",1);headers="host:"+host+"\nrange:"+rangeHeader+"\n"+strings.TrimPrefix(headers,"host:"+host+"\n")}
  if protect{names=strings.Replace(names,"host;","host;if-none-match;",1);headers="host:"+host+"\nif-none-match:*\n"+strings.TrimPrefix(headers,"host:"+host+"\n")}
  canon:=method+"\n"+req.URL.EscapedPath()+"\n\n"+headers+"\n"+names+"\n"+digest
  scope:=date+"/"+region+"/s3/aws4_request"
  signing:=mac256(mac256(mac256(mac256([]byte("AWS4"+creds.Secret),date),region),"s3"),"aws4_request")
  sig:=hex.EncodeToString(mac256(signing,"AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+hashHex([]byte(canon))))
  req.Header.Set("Authorization","AWS4-HMAC-SHA256 Credential="+creds.Access+"/"+scope+", SignedHeaders="+names+", Signature="+sig)
 }
 res,e:=d.client.Do(req)
 if e!=nil{return nil,dogeNetworkError("doge_object",e)}
 return res,nil
}
// Only include bounded, recognized error codes. Never expose raw upstream
// XML/JSON, URLs, signatures, credentials or transport error strings.
func dogeNetworkError(stage string,e error)error{
 var dns *net.DNSError
 var ne net.Error
 switch{
 case errors.Is(e,context.Canceled):return errors.New(stage+"_canceled")
 case errors.Is(e,context.DeadlineExceeded):return errors.New(stage+"_timeout")
 case errors.As(e,&dns):return errors.New(stage+"_dns")
 case errors.As(e,&ne)&&ne.Timeout():return errors.New(stage+"_timeout")
 default:return errors.New(stage+"_network")
 }
}
func dogeHTTPError(stage string,res *http.Response)error{
 code:=fmt.Sprintf("doge_%s_http_%d",stage,res.StatusCode)
 var v struct{Code string}
 if xml.NewDecoder(io.LimitReader(res.Body,8192)).Decode(&v)==nil{
  switch v.Code{
  case "AccessDenied","SignatureDoesNotMatch","InvalidAccessKeyId","InvalidToken","ExpiredToken","RequestTimeTooSkewed","AuthorizationHeaderMalformed","InvalidArgument","InvalidRequest","NoSuchBucket","NoSuchKey","MethodNotAllowed","RequestTimeout","SlowDown","InternalError","ServiceUnavailable","EntityTooLarge","MissingContentLength","InvalidDigest","BadDigest","InvalidRange":
   code+=" ("+v.Code+")"
  }
 }
 return errors.New(code)
}
func closeDoge(res *http.Response){res.Body.Close()}
func (d *dogeStore) deleteKey(ctx context.Context,key string)error{
 res,e:=d.request(ctx,"DELETE",key,hashHex(nil),nil,0,true);if e!=nil{return e};defer closeDoge(res)
 if res.StatusCode!=204&&res.StatusCode!=200&&res.StatusCode!=404{return dogeHTTPError("delete",res)}
 return nil
}
func (d *dogeStore) checkPrivate(ctx context.Context) error{
 rnd,e:=randomHex(16);if e!=nil{return e}
 key:="sogoupromise/"+d.prefix+"/privacy-probe-"+rnd
 // Use harmless synthetic content, not an actual user's recording.
 data:=[]byte("SogouPromise private storage probe")
 res,e:=d.request(ctx,"PUT",key,hashHex(data),bytes.NewReader(data),int64(len(data)),true);if e!=nil{return e}
 code:=res.StatusCode;closeDoge(res)
 if code!=200&&code!=201{return fmt.Errorf("doge_probe_put_http_%d",code)}
 res,e=d.request(ctx,"GET",key,hashHex(nil),nil,0,false)
 if e!=nil{_ = d.deleteKey(ctx,key);return e}
 code=res.StatusCode;closeDoge(res)
 if e=d.deleteKey(ctx,key);e!=nil{return e}
 if code!=403&&code!=401{return errors.New("doge_bucket_not_verified_private")}
 return nil
}
func(d *dogeStore) persist(ctx context.Context,id uploadIdentity,path string)error{
 if d.naming!=nil{return d.naming.persist(ctx,d,id,path)}
 return d.persistKey(ctx,id,path,d.objectKey(id),false)
}
func(d *dogeStore) persistKey(ctx context.Context,id uploadIdentity,path,key string,protect bool)error{
 if !verifyObject(path,id.Bytes,id.SHA){return errors.New("local_audio_checksum_failed")}
 if e:=d.checkPrivate(ctx);e!=nil{return e}
 f,e:=os.Open(path);if e!=nil{return errors.New("local_audio_unavailable")};defer f.Close()
 res,e:=d.requestRange(ctx,"PUT",key,id.SHA,f,id.Bytes,true,"",protect);if e!=nil{return e}
 code:=res.StatusCode;closeDoge(res)
 if code!=200&&code!=201&&!(protect&&code==412){return fmt.Errorf("doge_upload_http_%d",code)}
 res,e=d.request(ctx,"GET",key,hashHex(nil),nil,0,true);if e!=nil{return e};defer closeDoge(res)
 if res.StatusCode!=200{return fmt.Errorf("doge_verify_http_%d",res.StatusCode)}
 h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(res.Body,id.Bytes+1))
 if e!=nil||n!=id.Bytes||hex.EncodeToString(h.Sum(nil))!=id.SHA{return errors.New("doge_remote_checksum_failed")}
 return nil
}
func(d *dogeStore) remove(ctx context.Context,id uploadIdentity)error{if d.naming!=nil{return d.naming.remove(ctx,d,id)};return d.deleteKey(ctx,d.objectKey(id))}
func(d *dogeStore) removeNamedVerified(ctx context.Context,id uploadIdentity,key string)error{
 res,e:=d.request(ctx,"GET",key,hashHex(nil),nil,0,true);if e!=nil{return e}
 if res.StatusCode==404{res.Body.Close();return nil}
 if res.StatusCode!=200||res.ContentLength!=id.Bytes{res.Body.Close();return errors.New("named object verification unavailable")}
 if e=verifyNamedReader(ctx,res.Body,id);e!=nil{return e};return d.deleteKey(ctx,key)
}

func(d *dogeStore) openRange(ctx context.Context,id uploadIdentity,start,end int64)(io.ReadCloser,error){
 if d.naming!=nil{return d.naming.rangeRead(ctx,d,id,start,end)}
 return d.openRangeKey(ctx,id,start,end,d.objectKey(id))
}
func(d *dogeStore) openRangeKey(ctx context.Context,id uploadIdentity,start,end int64,key string)(io.ReadCloser,error){
 if start<0||end<start||end>=id.Bytes{return nil,errors.New("invalid_remote_range")}
 full:=start==0&&end==id.Bytes-1
 rangeHeader:=""
 if !full{rangeHeader=fmt.Sprintf("bytes=%d-%d",start,end)}
 res,e:=d.requestRange(ctx,"GET",key,hashHex(nil),nil,0,true,rangeHeader)
 if e!=nil{return nil,e}
 valid:=res.Header.Get("Content-Encoding")==""||res.Header.Get("Content-Encoding")=="identity"
 if full{valid=valid&&res.StatusCode==200&&res.ContentLength==id.Bytes}else{
  valid=valid&&res.StatusCode==206&&res.ContentLength==end-start+1&&res.Header.Get("Content-Range")==fmt.Sprintf("bytes %d-%d/%d",start,end,id.Bytes)
 }
 if !valid{res.Body.Close();return nil,fmt.Errorf("doge_read_invalid_response_http_%d",res.StatusCode)}
 return res.Body,nil
}

