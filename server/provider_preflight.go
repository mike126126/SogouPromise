package main

import (
 "bytes"
 "context"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
 "time"
)

// An explicit operator-only preflight, independent of the live store, workers
// and device identities. No secrets, transcript, model output or signed URL
// are written to stdout. No automatic charge or retry.
func providerPreflight(audio string, allowAI bool, out io.Writer) error {
 if (audio!="")!=allowAI{return errors.New("provide --probe-audio and --allow-ai-probe together; use only a non-private test recording")}
 d,e:=newDogeStore();if e!=nil{return e};if d==nil{return errors.New("doge_not_configured")}
 c,e:=newSiliconClient();if e!=nil{return e}
 if allowAI&&c==nil{return errors.New("ai_not_configured")}
 var temp string
 var size int64
 if allowAI{
  // Snapshot the explicitly selected fixture, never traverse the live data
  // directory. Validate limits before making any network requests.
  info,e:=os.Lstat(audio);if e!=nil||!info.Mode().IsRegular()||info.Size()<1||info.Size()>2<<20||strings.ToLower(filepath.Ext(audio))!=".mp3"{return errors.New("probe_requires_regular_mp3_under_2mib")}
  f,e:=os.Open(audio);if e!=nil{return errors.New("probe_audio_unreadable")}
  defer f.Close()
  actual,e:=f.Stat();if e!=nil||!os.SameFile(info,actual){return errors.New("probe_audio_changed")}
  tmp,e:=os.CreateTemp("","sogou-c5-probe-*.mp3");if e!=nil{return errors.New("probe_temp_failed")}
  temp=tmp.Name();defer os.Remove(temp)
  size,e=io.Copy(tmp,io.LimitReader(f,(2<<20)+1));ce:=tmp.Close()
  if e!=nil||ce!=nil||size!=info.Size(){return errors.New("probe_audio_changed")}
  ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second)
  parts,e:=planMP3(ctx,temp,2<<20,60_000);cancel()
  if e!=nil||len(parts)==0||parts[len(parts)-1].EndMS>60_000{return errors.New("probe_requires_valid_mp3_at_most_60_seconds")}
 }
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Minute);defer cancel()
 if e=checkDogeProbe(ctx,d,out);e!=nil{return e}
 if !allowAI{fmt.Fprintln(out,"SKIP siliconflow: no billable test requested");return nil}
 aiCtx,stop:=context.WithTimeout(context.Background(),4*time.Minute);defer stop()
 raw,e:=c.transcribe(aiCtx,temp,size);if e!=nil{return e}
 if len(raw)>textChunkBytes{return errors.New("probe_transcript_too_large")}
 fmt.Fprintln(out,"PASS siliconflow_asr")
 proof,e:=c.chatInstruction(aiCtx,proofreadPrompt,raw);if e!=nil{return e}
 if len(proof)>textChunkBytes{return errors.New("probe_proofread_too_large")}
 fmt.Fprintln(out,"PASS siliconflow_proofread")
 summary,e:=c.chatInstruction(aiCtx,finalPrompt+summaryTemplates["general"],proof);if e!=nil{return e}
 if strings.TrimSpace(summary)==""{return errors.New("probe_summary_empty")}
 fmt.Fprintln(out,"PASS siliconflow_summary")
 fmt.Fprintln(out,"PASS provider_preflight; verify actual recording workflow and model quality separately")
 return nil
}

func checkDogeProbe(ctx context.Context,d *dogeStore,out io.Writer)(err error){
 rnd,e:=randomHex(16);if e!=nil{fmt.Fprintln(out,"FAIL doge_probe_random");return errors.New("doge_probe_random")}
 key:="sogoupromise/"+d.prefix+"/c5-probe-"+rnd
 data:=[]byte("SogouPromise C5 synthetic private storage probe. No user content.")
 stage:="temporary_credentials"
 attemptedPUT:=false
 // Preserve the original failure even when the cleanup also fails. Only
 // attempt cleanup once a PUT may actually have been sent.
 defer func(){
  if err!=nil{fmt.Fprintf(out,"FAIL doge_%s: %v\n",stage,err)}
  if !attemptedPUT{return}
  cleanup,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
  if e:=d.deleteKey(cleanup,key);e!=nil{
   fmt.Fprintf(out,"FAIL doge_cleanup: %v; check probe object: %s\n",e,key)
   err=errors.Join(err,errors.New("doge_probe_cleanup_failed"));return
  }
  res,e:=d.request(cleanup,"GET",key,hashHex(nil),nil,0,true)
  if e!=nil{fmt.Fprintf(out,"FAIL doge_delete_verification: %v; check probe object: %s\n",e,key);err=errors.Join(err,errors.New("doge_probe_delete_unconfirmed"));return}
  defer res.Body.Close()
  if res.StatusCode!=404{fmt.Fprintf(out,"FAIL doge_delete_verification: %v; check probe object: %s\n",dogeHTTPError("delete_verify",res),key);err=errors.Join(err,errors.New("doge_probe_delete_unconfirmed"));return}
  fmt.Fprintln(out,"PASS doge_delete_and_authenticated_404")
 }()
 if d.region==""{d.mu.Lock();e=d.renew(ctx);d.mu.Unlock();if e!=nil{return e}}
 fmt.Fprintln(out,"PASS doge_temporary_credentials")
 stage="put"
 attemptedPUT=true
 res,e:=d.request(ctx,"PUT",key,hashHex(data),bytes.NewReader(data),int64(len(data)),true);if e!=nil{return e}
 code:=res.StatusCode
 if code!=200&&code!=201{e=dogeHTTPError("probe_put",res);res.Body.Close();return e};res.Body.Close()
 fmt.Fprintln(out,"PASS doge_temporary_credentials_and_put")
 stage="anonymous_get"
 res,e=d.request(ctx,"GET",key,hashHex(nil),nil,0,false);if e!=nil{return e}
 code=res.StatusCode;res.Body.Close()
 if code!=401&&code!=403{return fmt.Errorf("doge_bucket_not_verified_private_http_%d",code)}
 fmt.Fprintln(out,"PASS doge_anonymous_get_denied")
 stage="full_read"
 res,e=d.request(ctx,"GET",key,hashHex(nil),nil,0,true);if e!=nil{return e}
 if res.StatusCode!=200{e=dogeHTTPError("probe_read",res);res.Body.Close();return e}
 got,e:=io.ReadAll(io.LimitReader(res.Body,int64(len(data)+1)));res.Body.Close()
 if e!=nil||!bytes.Equal(got,data){return errors.New("doge_probe_checksum_failed")}
 fmt.Fprintln(out,"PASS doge_authenticated_full_read_sha256")
 stage="range_read"
 const start,end=3,12
 res,e=d.requestRange(ctx,"GET",key,hashHex(nil),nil,0,true,fmt.Sprintf("bytes=%d-%d",start,end));if e!=nil{return e}
 if res.StatusCode!=206{e=dogeHTTPError("probe_range",res);res.Body.Close();return e}
 got,e=io.ReadAll(io.LimitReader(res.Body,end-start+2))
 valid:=res.ContentLength==end-start+1&&res.Header.Get("Content-Range")==fmt.Sprintf("bytes %d-%d/%d",start,end,len(data))&&(res.Header.Get("Content-Encoding")==""||res.Header.Get("Content-Encoding")=="identity")
 res.Body.Close()
 if e!=nil||!valid||!bytes.Equal(got,data[start:end+1]){return errors.New("doge_probe_range_failed")}
 fmt.Fprintln(out,"PASS doge_authenticated_range_read")
 return nil
}
