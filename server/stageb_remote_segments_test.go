package main

import (
 "bytes"
 "context"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func syntheticMP3Frame(independent bool)[]byte{
 // MPEG-1 Layer III, 128 kbps, 44.1 kHz; synthetic headers and payload,
 // not actual speech and not a test of the provider's decoder.
 b:=make([]byte,417);copy(b,[]byte{0xff,0xfb,0x90,0})
 if !independent{b[4]=1}
 return b
}
func TestMP3FramePlanning(t *testing.T){
 path:=t.TempDir()+"/sample.mp3"
 frames:=[][]byte{syntheticMP3Frame(true),syntheticMP3Frame(false),syntheticMP3Frame(true),syntheticMP3Frame(false),syntheticMP3Frame(true),syntheticMP3Frame(false)}
 raw:=bytes.Join(frames,nil)
 if e:=os.WriteFile(path,raw,0600);e!=nil{t.Fatal(e)}
 parts,e:=planMP3(context.Background(),path,3*417,60000)
 if e!=nil||len(parts)!=3{t.Fatalf("plan: %+v %v",parts,e)}
 for i,p:=range parts{
  if p.Start!=int64(i*834)||p.End!=int64((i+1)*834)||p.StartMS>=p.EndMS{t.Fatalf("incorrect range: %+v",p)}
  if i>0&&parts[i-1].EndMS!=p.StartMS{t.Fatal("timing gap")}
 }
 parts,e=planMP3(context.Background(),path,10000,60)
 if e!=nil||len(parts)!=3{t.Fatalf("duration cap not used: %+v %v",parts,e)}
 // ID3 + Xing metadata must not be counted as speech or forwarded with stale
 // full-stream length metadata when splitting.
 meta:=syntheticMP3Frame(true);copy(meta[36:],"Xing")
 id3:=[]byte{'I','D','3',3,0,0,0,0,0,0}
 tagged:=append(append(append([]byte{},id3...),meta...),raw...)
 if e=os.WriteFile(path,tagged,0600);e!=nil{t.Fatal(e)}
 parts,e=planMP3(context.Background(),path,3*417,60000)
 if e!=nil||len(parts)!=3||parts[0].Start!=427||parts[2].End!=int64(len(tagged)){t.Fatalf("tag plan: %+v %v",parts,e)}
 unsafe:=append(syntheticMP3Frame(true),bytes.Repeat(syntheticMP3Frame(false),5)...)
 if e=os.WriteFile(path,unsafe,0600);e!=nil{t.Fatal(e)}
 if _,e=planMP3(context.Background(),path,3*417,60000);e==nil{t.Fatal("unsafe reservoir cut accepted")}
 if e=os.WriteFile(path,raw[:len(raw)-1],0600);e!=nil{t.Fatal(e)}
 if _,e=planMP3(context.Background(),path,3*417,60000);e==nil{t.Fatal("truncated frame accepted")}
 // MPEG-2.5 at 8 kHz; reject free bitrate and reserved version.
 header:=[]byte{0xff,0xe3,0x88,0xc0,0,0,0,0}
 frame,e:=parseMP3Frame(header)
 if e!=nil||frame.rate!=8000||frame.samples!=576||!frame.independent{t.Fatalf("MPEG 2.5: %+v %v",frame,e)}
}

type memoryStageBRemote struct{
 data map[uploadIdentity][]byte
 failRead bool
}
func(m *memoryStageBRemote) persist(_ context.Context,id uploadIdentity,path string)error{
 raw,e:=os.ReadFile(path)
 if e!=nil{return e}
 if hashHex(raw)!=id.SHA||int64(len(raw))!=id.Bytes{return errors.New("bad test payload")}
 m.data[id]=raw;return nil
}
func(m *memoryStageBRemote) remove(_ context.Context,id uploadIdentity)error{delete(m.data,id);return nil}
func(m *memoryStageBRemote) openRange(_ context.Context,id uploadIdentity,start,end int64)(io.ReadCloser,error){
 raw:=m.data[id]
 if m.failRead||start<0||end>=int64(len(raw))||end<start{return nil,errors.New("test_remote_read_failed")}
 return io.NopCloser(bytes.NewReader(raw[start:end+1])),nil
}
type testSegmentAI struct{calls int; failAt int; sizes []int64}
func(f *testSegmentAI) segmentLimits()(int64,int64){return 3*417,60000}
func(f *testSegmentAI) transcribe(_ context.Context,path string,n int64)(string,error){
 f.calls++;f.sizes=append(f.sizes,n)
 raw,e:=os.ReadFile(path)
 if e!=nil||int64(len(raw))!=n||n>3*417||n%417!=0||len(raw)<8{return "",errors.New("bad segment file")}
 h,e:=parseMP3Frame(raw[:8])
 if e!=nil||!h.independent{return "",errors.New("segment begins in reservoir")}
 if f.calls==f.failAt{return "",&providerError{"ai_insufficient_balance",true}}
 return fmt.Sprintf("piece-%d",f.calls),nil
}
func(f *testSegmentAI) chat(_ context.Context,kind,template,source string)(string,error){return "summary",nil}
func TestStageBRemotePlaybackEvictionAndSegmentResume(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)}
 defer func(){if s!=nil{s.close()}}()
 p:=openProductionTest(t,s);p.login(testPass)
 d,r:=strings.Repeat("3",32),strings.Repeat("e",64)
 token:=p.pair(d);otherToken:=p.pair(strings.Repeat("4",32))
 p.request("POST","/v3/sync/record",liveMetadata{d,r,7,"2026-12-07 11:00"},token,false,nil,200)
 raw:=bytes.Repeat(syntheticMP3Frame(true),6)
 id:=uploadIdentity{1,d,r,"mp3",int64(len(raw)),hashHex(raw)}
 remote:=&memoryStageBRemote{data:map[uploadIdentity][]byte{}}
 ai:=&testSegmentAI{failAt:2}
 b:=&stageB{s:s,remote:remote,ai:ai,asrModel:"test-asr",chatModel:"test-chat"};s.phaseB=b
 p.upload(id,token,raw)
 _,res:=p.request("POST","/v1/uploads/status",id,token,false,nil,200)
 receipt:=decodeStageA[uploadReply](t,res).Receipt
 audio:="/v1/admin/records/audio?device_id="+d+"&record_id="+r+"&format=mp3"
 deviceAudio:="/v3/device/library/audio?device_id="+d+"&record_id="+r+"&format=mp3"
 if p.record(d,r).CloudState!="uploading"{t.Fatal("local receipt treated as remote verification")}
 p.request("GET",audio,nil,"",true,nil,409)
 ok,e:=b.storageStep(context.Background());if !ok||e!=nil{t.Fatalf("storage: %v %v",ok,e)}
 v:=p.record(d,r)
 if v.CloudState!="complete"||!v.Assets[0].RemoteVerified||v.LocalDeleteAllowed{t.Fatal("incorrect verification or local delete safety")}
 ok,e=b.aiStep(context.Background());if !ok||e!=nil{t.Fatalf("ASR: %v %v",ok,e)}
 if ai.calls!=2{t.Fatalf("first ASR attempt calls %d",ai.calls)}
 var count int
 if e=s.db.QueryRow("SELECT count(*) FROM ai_segments WHERE done=1").Scan(&count);e!=nil||count!=1{t.Fatalf("segment checkpoint %d %v",count,e)}
 if e=b.evictVerified();e!=nil{t.Fatal(e)}
 if _,e=os.Stat(s.objectPath(id));!os.IsNotExist(e){t.Fatalf("verified audio cache not removed: %v",e)}
 // Remote-verified asset remains readable and retains its original E1 receipt.
 _,res=p.request("POST","/v1/uploads/status",id,token,false,nil,200)
 if got:=decodeStageA[uploadReply](t,res);got.Receipt!=receipt||!got.Verified{t.Fatal("receipt lost on eviction")}
 _,res=p.request("POST","/v1/uploads/commit",id,token,false,nil,200)
 if decodeStageA[uploadReply](t,res).Receipt!=receipt{t.Fatal("duplicate commit changed receipt")}
 p.request("GET",audio,nil,"",false,nil,401)
 p.request("GET",deviceAudio,nil,otherToken,false,nil,401)
 h,got:=p.request("GET",audio,nil,"",true,map[string]string{"Range":"bytes=4-19"},206)
 if !bytes.Equal(got,raw[4:20])||h.Header.Get("Content-Range")!=fmt.Sprintf("bytes 4-19/%d",len(raw))||h.Header.Get("X-Content-SHA256")!=id.SHA{t.Fatal("remote range incorrect")}
 h,got=p.request("GET",audio,nil,"",true,map[string]string{"Range":"bytes=-10"},206)
 if !bytes.Equal(got,raw[len(raw)-10:]){t.Fatal("suffix range incorrect")}
 p.request("GET",audio,nil,"",true,map[string]string{"Range":"bytes=999999-"},416)
 p.request("GET",audio,nil,"",true,map[string]string{"If-None-Match":fmt.Sprintf("%q",id.SHA)},304)
 h,got=p.request("HEAD",audio,nil,"",true,nil,200)
 if len(got)!=0||h.ContentLength!=id.Bytes{t.Fatal("HEAD metadata incorrect")}
 h,got=p.request("GET",deviceAudio,nil,token,false,nil,200)
 if !bytes.Equal(got,raw){t.Fatal("device download incorrect")}
 remote.failRead=true;p.request("GET",audio,nil,"",true,nil,503);remote.failRead=false
 // Restart the store, preserving remote objects and segment checkpoints.
 p.ts.Close();s.close();s=nil
 s,e=openStore(dir);if e!=nil{t.Fatal(e)}
 b=&stageB{s:s,remote:remote,ai:ai,asrModel:"test-asr",chatModel:"test-chat"};s.phaseB=b
 p=openProductionTest(t,s);p.login(testPass)
 processing:="/v1/admin/records/processing"
 p.request("POST",processing,processingRequest{d,r,"retry","asr",""},"",true,nil,200)
 ok,e=b.aiStep(context.Background());if !ok||e!=nil{t.Fatalf("resume: %v %v",ok,e)}
 if ai.calls!=4{t.Fatalf("previous segment was repeated or remaining segments missing: %d calls",ai.calls)}
 var transcript,state string
 if e=s.db.QueryRow("SELECT result,state FROM ai_jobs WHERE kind='asr'").Scan(&transcript,&state);e!=nil||state!="done"||transcript!="piece-1\n\npiece-3\n\npiece-4"{t.Fatalf("merged transcript %q %s %v",transcript,state,e)}
 if e=s.db.QueryRow("SELECT count(*) FROM ai_segments WHERE done=1").Scan(&count);e!=nil||count!=3{t.Fatalf("segment count: %d %v",count,e)}
 entries,e:=os.ReadDir(dir+"/objects");if e!=nil{t.Fatal(e)}
 for _,ent:=range entries{if strings.HasPrefix(ent.Name(),".stageb-work-"){t.Fatal("temporary audio leaked")}}
 v=p.record(d,r)
 p.request("POST","/v1/admin/records/action",libraryAction{Device:d,Record:r,Request:strings.Repeat("c",32),Action:"delete_cloud",Revision:v.Revision},"",true,nil,200)
 ok,e=b.storageStep(context.Background());if !ok||e!=nil{t.Fatalf("remote deletion: %v %v",ok,e)}
 if len(remote.data)!=0||p.record(d,r).CleanupPending{t.Fatal("remote deletion incomplete")}
 if e=s.db.QueryRow("SELECT count(*) FROM ai_segments").Scan(&count);e!=nil||count!=0{t.Fatal("deleted segment data retained")}
 p.request("GET",audio,nil,"",true,nil,410)
}

type rangeRoundTripper func(*http.Request)(*http.Response,error)
func(f rangeRoundTripper) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestDogeSignedRangeResponse(t *testing.T){
 bad:=false
 d:=&dogeStore{prefix:"test",physical:"test-bucket",endpoint:"cos.ap-shanghai.myqcloud.com",expiry:time.Now().Add(time.Hour).Unix(),creds:dogeCredentials{"test-access","test-secret","test-token"}}
 d.client=&http.Client{Transport:rangeRoundTripper(func(r *http.Request)(*http.Response,error){
  if r.URL.Host!="test-bucket.cos.ap-shanghai.myqcloud.com"||r.Header.Get("Range")!="bytes=2-4"||!strings.Contains(r.Header.Get("Authorization"),"SignedHeaders=host;range;")||r.Header.Get("X-Amz-Security-Token")!="test-token"{t.Error("unsigned or wrong remote range")}
  value:="bytes 2-4/10";if bad{value="bytes 0-2/10"}
  return &http.Response{StatusCode:206,ContentLength:3,Header:http.Header{"Content-Range":[]string{value}},Body:io.NopCloser(strings.NewReader("234"))},nil
 })}
 id:=uploadIdentity{1,strings.Repeat("1",32),strings.Repeat("2",64),"mp3",10,strings.Repeat("3",64)}
 body,e:=d.openRange(context.Background(),id,2,4);if e!=nil{t.Fatal(e)}
 raw,e:=io.ReadAll(body);body.Close();if e!=nil||string(raw)!="234"{t.Fatal("range body")}
 bad=true
 if body,e=d.openRange(context.Background(),id,2,4);e==nil{body.Close();t.Fatal("incorrect Content-Range accepted")}
}

// Optional development-only decoder check on runners with FFmpeg. FFmpeg is
// NOT used by production, and no fixture from a real user/device is distributed.
func TestMP3SegmentsDecodeWithFFmpeg(t *testing.T){
 ff,e:=exec.LookPath("ffmpeg");if e!=nil{t.Skip("optional development ffmpeg unavailable")}
 dir:=t.TempDir();src:=filepath.Join(dir,"synthetic.mp3")
 out,e:=exec.Command(ff,"-v","error","-f","lavfi","-i","sine=frequency=440:sample_rate=16000:duration=3","-c:a","libmp3lame","-b:a","32k","-reservoir","0","-y",src).CombinedOutput()
 if e!=nil{t.Skipf("optional fixture encoder unavailable: %s",out)}
 parts,e:=planMP3(context.Background(),src,45_000_000,1000)
 if e!=nil||len(parts)<3{t.Fatalf("real synthetic MP3 plan: %+v %v",parts,e)}
 raw,e:=os.ReadFile(src);if e!=nil{t.Fatal(e)}
 for i,p:=range parts{
  dst:=filepath.Join(dir,fmt.Sprintf("segment-%d.mp3",i))
  if e=os.WriteFile(dst,raw[p.Start:p.End],0600);e!=nil{t.Fatal(e)}
  out,e=exec.Command(ff,"-v","error","-xerror","-f","mp3","-i",dst,"-f","null","-").CombinedOutput()
  if e!=nil{t.Fatalf("segment %d cannot decode: %s %v",i,out,e)}
 }
}
