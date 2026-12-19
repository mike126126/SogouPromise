package main

import (
 "context"
 "encoding/hex"
 "errors"
 "fmt"
 "net/http"
 "net/url"
 "strings"
 "time"
)

// Only static configured private S3 credentials are used here. DogeCloud STS
// expiry and dual-store failover keep the existing scoped application route.
func(d *dogeStore) asrDirectURL(ctx context.Context,id uploadIdentity)(string,error){
 d.mu.Lock()
 region,creds,host,physical,pathStyle:=d.region,d.creds,d.endpoint,d.physical,d.pathStyle
 d.mu.Unlock()
 if region==""||creds.Access==""||creds.Secret==""||creds.Token!=""{return "",errors.New("direct S3 delivery unavailable")}
 key,e:=d.resolvedKey(id);if e!=nil{return "",e}
 path:="/"+key
 if pathStyle{path="/"+physical+path}else{host=physical+"."+host}
 u:=url.URL{Scheme:"https",Host:host,Path:path,RawPath:s3PathEscape(path)}
 now:=time.Now().UTC()
 date,stamp:=now.Format("20060102"),now.Format("20060102T150405Z")
 scope:=date+"/"+region+"/s3/aws4_request"
 q:=url.Values{"X-Amz-Algorithm":{"AWS4-HMAC-SHA256"},"X-Amz-Credential":{creds.Access+"/"+scope},"X-Amz-Date":{stamp},"X-Amz-Expires":{"21600"},"X-Amz-SignedHeaders":{"host"}}
 u.RawQuery=strings.ReplaceAll(q.Encode(),"+","%20")
 canonical:="GET\n"+u.EscapedPath()+"\n"+u.RawQuery+"\nhost:"+host+"\n\nhost\nUNSIGNED-PAYLOAD"
 signing:=mac256(mac256(mac256(mac256([]byte("AWS4"+creds.Secret),date),region),"s3"),"aws4_request")
 sig:=hex.EncodeToString(mac256(signing,"AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+hashHex([]byte(canonical))))
 u.RawQuery+="&X-Amz-Signature="+sig
 // Prove the signed URL works using a bounded byte-range read before
 // sending a potentially billable recognition request.
 check,cancel:=context.WithTimeout(ctx,15*time.Second);defer cancel()
 req,e:=http.NewRequestWithContext(check,"GET",u.String(),nil);if e!=nil{return "",errors.New("direct URL invalid")}
 req.Header.Set("Range","bytes=0-0");req.Header.Set("Accept-Encoding","identity")
 res,e:=d.client.Do(req);if e!=nil{return "",errors.New("direct URL preflight unavailable")};defer res.Body.Close()
 if res.StatusCode!=206||res.ContentLength!=1||res.Header.Get("Content-Range")!=fmt.Sprintf("bytes 0-0/%d",id.Bytes){return "",errors.New("direct URL preflight invalid range")}
 return u.String(),nil
}
func(b *stageB) asrDeliveryURL(ctx context.Context,id uploadIdentity)(string,error){
 if d,ok:=b.remote.(*dogeStore);ok{
  // Bypass reverse proxy and the application's provider timeout for long
  // objects only when the private object's signed range probe succeeds.
  if id.Bytes>=10_000_000{if u,e:=d.asrDirectURL(ctx,id);e==nil{return u,nil}}
 }
 return b.tencentAudioURL(id)
}
