package main

import (
 "context"
 "encoding/hex"
 "errors"
 "fmt"
 "net/http"
 "net/url"
 "io"
 "os"
 "strings"
 "time"
)

// Only static configured private S3 credentials are used here. Expiring
// DogeCloud STS credentials keep the existing scoped application route.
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
// The asynchronous API accepts up to 5 MB of binary audio inline. Keep
// short NAS recordings independent of public inbound connectivity, while
// preserving the existing URL delivery for larger recordings.
func(b *stageB) tencentTaskPayload(ctx context.Context,id uploadIdentity)(map[string]any,error){
 payload:=map[string]any{"EngineModelType":"16k_zh","ChannelNum":1,"ResTextFormat":3,"SpeakerDiarization":1}
 if id.Bytes>0&&id.Bytes<=5_000_000{
  file,cleanup,e:=b.audioForAI(ctx,id);if e!=nil{return nil,e};defer cleanup()
  f,e:=os.Open(file);if e!=nil{return nil,e};defer f.Close()
  data,e:=io.ReadAll(io.LimitReader(f,id.Bytes+1))
  if e!=nil||int64(len(data))!=id.Bytes||hashHex(data)!=id.SHA{return nil,&providerError{"remote_audio_checksum_or_download_failed",false}}
  // encoding/json encodes []byte as base64, as required by Tencent.
  payload["SourceType"]=1;payload["Data"]=data;payload["DataLen"]=id.Bytes
  return payload,nil
 }
 link,e:=b.asrDeliveryURL(ctx,id);if e!=nil{return nil,e}
 payload["SourceType"]=0;payload["Url"]=link;return payload,nil
}

func(b *stageB) asrDeliveryURL(ctx context.Context,id uploadIdentity)(string,error){
 if dual,ok:=b.remote.(*dualStore);ok{
  active,standby,_,e:=dual.roles();if e!=nil{return "",e}
  // A verified configured S3 replica can serve ASR directly even if NAS
  // is the active store. Never sign an unverified or unrelated object.
  for _,dest:=range []storageDestination{active,standby}{
   d,ok:=dest.remote.(*dogeStore);if !ok{continue}
   verified,e:=dual.receipt(dest.target,id);if e!=nil{return "",e}
   if verified{if u,e:=d.asrDirectURL(ctx,id);e==nil{return u,nil}}
  }
 }
 if d,ok:=b.remote.(*dogeStore);ok{
  // Bypass reverse proxy and the application's provider timeout for long
  // objects only when the private object's signed range probe succeeds.
  if id.Bytes>=10_000_000{if u,e:=d.asrDirectURL(ctx,id);e==nil{return u,nil}}
 }
 return b.tencentAudioURL(id)
}
