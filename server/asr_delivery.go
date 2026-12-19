package main

import (
 "context"
 "encoding/hex"
 "errors"
 "fmt"
 "net/http"
 "net/url"
 "log"
 "io"
 "os"
 "strings"
 "time"
)

// Sign an exact private cloud object, never exposing storage credentials to
// the browser. Temporary credentials bound the signed URL lifetime.
func(d *dogeStore) asrDirectURL(ctx context.Context,id uploadIdentity)(string,error){
 check,cancel:=context.WithTimeout(ctx,15*time.Second);defer cancel()
 d.mu.Lock()
 region:=d.region
 if region==""{if e:=d.renew(check);e!=nil{d.mu.Unlock();return "",errors.New("direct S3 credentials unavailable")};region="automatic"}
 creds,host,physical,pathStyle,expiry:=d.creds,d.endpoint,d.physical,d.pathStyle,d.expiry
 d.mu.Unlock()
 if creds.Access==""||creds.Secret==""||host==""||physical==""{return "",errors.New("direct S3 delivery unavailable")}
 key,e:=d.resolvedKey(id);if e!=nil{return "",errors.New("direct URL object resolution failed")}
 path:="/"+key
 if pathStyle{path="/"+physical+path}else{host=physical+"."+host}
 u:=url.URL{Scheme:"https",Host:host,Path:path,RawPath:s3PathEscape(path)}
 now:=time.Now().UTC()
 date,stamp:=now.Format("20060102"),now.Format("20060102T150405Z")
 scope:=date+"/"+region+"/s3/aws4_request"
 ttl:=int64(21600)
 if creds.Token!=""{if remain:=expiry-now.Unix()-60;remain<ttl{ttl=remain};if ttl<60{return "",errors.New("direct S3 credentials expire too soon")}}
 q:=url.Values{"X-Amz-Algorithm":{"AWS4-HMAC-SHA256"},"X-Amz-Credential":{creds.Access+"/"+scope},"X-Amz-Date":{stamp},"X-Amz-Expires":{fmt.Sprint(ttl)},"X-Amz-SignedHeaders":{"host"}}
 if creds.Token!=""{q.Set("X-Amz-Security-Token",creds.Token)}
 u.RawQuery=strings.ReplaceAll(q.Encode(),"+","%20")
 canonical:="GET\n"+u.EscapedPath()+"\n"+u.RawQuery+"\nhost:"+host+"\n\nhost\nUNSIGNED-PAYLOAD"
 signing:=mac256(mac256(mac256(mac256([]byte("AWS4"+creds.Secret),date),region),"s3"),"aws4_request")
 sig:=hex.EncodeToString(mac256(signing,"AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+hashHex([]byte(canonical))))
 u.RawQuery+="&X-Amz-Signature="+sig
 // Prove the signed URL works using a bounded byte-range read before
 // sending a potentially billable recognition request.
 req,e:=http.NewRequestWithContext(check,"GET",u.String(),nil);if e!=nil{return "",errors.New("direct URL invalid")}
 req.Header.Set("Range","bytes=0-0");req.Header.Set("Accept-Encoding","identity")
 res,e:=d.client.Do(req);if e!=nil{return "",errors.New("direct URL preflight unavailable")};defer res.Body.Close()
 if res.StatusCode!=206{return "",fmt.Errorf("direct URL preflight HTTP %d",res.StatusCode)}
 if res.ContentLength!=1||res.Header.Get("Content-Range")!=fmt.Sprintf("bytes 0-0/%d",id.Bytes){return "",errors.New("direct URL preflight invalid range")}
 return u.String(),nil
}
// The asynchronous API accepts up to 5 MB of binary audio inline. Keep
// short NAS recordings independent of public inbound connectivity, while
// preserving the existing URL delivery for larger recordings.
func(b *stageB) tencentTaskPayload(ctx context.Context,id uploadIdentity)(map[string]any,error){
 payload:=map[string]any{"EngineModelType":"16k_zh","ChannelNum":1,"ResTextFormat":3,"SpeakerDiarization":1}
 cloudURL,cloud,e:=b.asrCloudURL(ctx,id);if e!=nil{return nil,e}
 if cloudURL!=""{payload["SourceType"]=0;payload["Url"]=cloudURL;return payload,nil}
 if id.Bytes>0&&id.Bytes<=5_000_000{
  file,cleanup,e:=b.audioForAI(ctx,id);if e!=nil{return nil,e};defer cleanup()
  f,e:=os.Open(file);if e!=nil{return nil,e};defer f.Close()
  data,e:=io.ReadAll(io.LimitReader(f,id.Bytes+1))
  if e!=nil||int64(len(data))!=id.Bytes||hashHex(data)!=id.SHA{return nil,&providerError{"remote_audio_checksum_or_download_failed",false}}
  // encoding/json encodes []byte as base64, as required by Tencent.
  payload["SourceType"]=1;payload["Data"]=data;payload["DataLen"]=id.Bytes
  return payload,nil
 }
 if cloud{return nil,&providerError{"tencent_cloud_audio_unavailable",false}}
 link,e:=b.tencentAudioURL(id);if e!=nil{return nil,e}
 payload["SourceType"]=0;payload["Url"]=link;return payload,nil
}

// Cloud availability is distinct from successful signing. If cloud is
// configured but not ready, do not silently route a large task through NAS.
func(b *stageB) asrCloudURL(ctx context.Context,id uploadIdentity)(string,bool,error){
 if dual,ok:=b.remote.(*dualStore);ok{
  active,standby,_,e:=dual.roles();if e!=nil{return "",false,e}
  cloud:=false
  for _,dest:=range []storageDestination{active,standby}{
   d,ok:=dest.remote.(*dogeStore);if !ok{continue};cloud=true
   verified,e:=dual.receipt(dest.target,id);if e!=nil{return "",true,e}
   if verified{if u,e:=d.asrDirectURL(ctx,id);e==nil{return u,true,nil}else{log.Printf("Tencent ASR cloud URL preflight failed: %s",e)}}
  }
  return "",cloud,nil
 }
 if d,ok:=b.remote.(*dogeStore);ok{
  // Single storage tasks are selected from verified remote_assets.
  u,e:=d.asrDirectURL(ctx,id);if e!=nil{log.Printf("Tencent ASR cloud URL preflight failed: %s",e);return "",true,nil};return u,true,nil
 }
 return "",false,nil
}

func(b *stageB) asrDeliveryURL(ctx context.Context,id uploadIdentity)(string,error){
 u,cloud,e:=b.asrCloudURL(ctx,id);if e!=nil{return "",e}
 if u!=""{return u,nil}
 if cloud{return "",&providerError{"tencent_cloud_audio_unavailable",false}}
 return b.tencentAudioURL(id)
}
