package main

import (
 "bufio"
 "context"
 "database/sql"
 "encoding/binary"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
)

type mp3Part struct{ Start, End, StartMS, EndMS int64 } // End is exclusive.
type mp3Frame struct{ size, rate, samples, sideStart, sideLen int; independent bool }
func parseMP3Frame(b []byte)(mp3Frame,error){
 var f mp3Frame
 if len(b)<8{return f,errors.New("short MP3 header")}
 h:=binary.BigEndian.Uint32(b[:4])
 version,layer,bitrate,sr:=int(h>>19&3),int(h>>17&3),int(h>>12&15),int(h>>10&3)
 if h>>21!=0x7ff||version==1||layer!=1||bitrate==0||bitrate==15||sr==3{return f,errors.New("unsupported MP3 frame")}
 rates:=[3]int{44100,48000,32000}
 f.rate=rates[sr]
 mpeg1:=[16]int{0,32,40,48,56,64,80,96,112,128,160,192,224,256,320,0}
 mpeg2:=[16]int{0,8,16,24,32,40,48,56,64,80,96,112,128,144,160,0}
 f.sideStart=4;if h>>16&1==0{f.sideStart+=2}
 mono:=h>>6&3==3
 if version==3{
  f.samples=1152;f.size=144000*mpeg1[bitrate]/f.rate+int(h>>9&1)
  f.sideLen=32;if mono{f.sideLen=17}
  f.independent=b[f.sideStart]==0&&b[f.sideStart+1]&0x80==0
 }else{
  f.samples=576
  f.rate/=2;if version==0{f.rate/=2}
  f.size=72000*mpeg2[bitrate]/f.rate+int(h>>9&1)
  f.sideLen=17;if mono{f.sideLen=9}
  f.independent=b[f.sideStart]==0
 }
 if f.size<f.sideStart+f.sideLen{return f,errors.New("invalid MP3 frame size")}
 return f,nil
}

const maxASRPartBytes int64=45_000_000
const maxASRPartMS int64=45*60*1000
// Split only at frames that do not reference the previous bit reservoir.
// We deliberately fail closed rather than drop or duplicate speech when a
// long stream has no independently decodable boundary. The original file
// is never modified, and no decoder/ffmpeg runtime is required.
func planMP3(ctx context.Context,path string,maxBytes,maxMS int64)([]mp3Part,error){
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 st,e:=f.Stat();if e!=nil{return nil,e}
 size:=st.Size()
 rd:=bufio.NewReaderSize(f,8192)
 pos:=int64(0)
 if h,er:=rd.Peek(10);er==nil&&string(h[:3])=="ID3"{
  if h[3]<2||h[3]>4||h[6]&0x80!=0||h[7]&0x80!=0||h[8]&0x80!=0||h[9]&0x80!=0{return nil,errors.New("invalid ID3 header")}
  n:=int64(h[6])<<21|int64(h[7])<<14|int64(h[8])<<7|int64(h[9])
  pos=10+n;if h[3]==4&&h[5]&0x10!=0{pos+=10}
  if pos>=size{return nil,errors.New("invalid ID3 size")}
  if _,e=f.Seek(pos,io.SeekStart);e!=nil{return nil,e};rd.Reset(f)
 }
 parts:=[]mp3Part{}
 start,startSamples,totalSamples:=pos,int64(0),int64(0)
 lastSafe,lastSafeSamples:=int64(-1),int64(0)
 rate:=int64(0)
 frameCount:=0
 ms:=func(samples int64)int64{return samples*1000/rate}
 within:=func(bytes,samples int64)bool{return bytes<=maxBytes&&samples*1000<=maxMS*rate}
 appendPart:=func(end,samples int64){parts=append(parts,mp3Part{start,end,ms(startSamples),ms(samples)});start=end;startSamples=samples}
 for pos<size{
  if e=ctx.Err();e!=nil{return nil,e}
  if size-pos==128{
   h,er:=rd.Peek(3);if er==nil&&string(h)=="TAG"{break}
  }
  h,er:=rd.Peek(8);if er!=nil{return nil,errors.New("truncated MP3 header")}
  frame,er:=parseMP3Frame(h);if er!=nil{return nil,er}
  if int64(frame.size)>size-pos{return nil,errors.New("truncated MP3 frame")}
  if rate==0{rate=int64(frame.rate)}else if rate!=int64(frame.rate){return nil,errors.New("MP3 sample rate changed")}
  if frameCount==0{
   if !frame.independent{return nil,errors.New("first MP3 frame references missing reservoir")}
   // Xing/Info and VBRI metadata can advertise the length of the whole
   // original stream, which is wrong for a segment. Omit only the recognized
   // metadata frame; require the next audio frame to be independent.
   raw,er:=rd.Peek(frame.size);if er!=nil{return nil,er}
   at:=frame.sideStart+frame.sideLen
   xing:=at+4<=len(raw)&&(string(raw[at:at+4])=="Xing"||string(raw[at:at+4])=="Info")
   vbri:=len(raw)>=40&&string(raw[36:40])=="VBRI"
   if xing||vbri{
    if _,e=rd.Discard(frame.size);e!=nil{return nil,e};pos+=int64(frame.size);start=pos
    // Treat following frame as first audio frame, but never skip another metadata tag.
    frameCount=-1;continue
   }
  }
  if frameCount==-1&&!frame.independent{return nil,errors.New("MP3 audio after metadata requires missing reservoir")}
  if frame.independent&&pos>start{
   // Prefer a safe boundary around half of the provider cap, leaving
   // headroom for encoders that only occasionally reset their reservoir.
   if pos-start>=maxBytes/2||(totalSamples-startSamples)*1000>=maxMS*rate/2{
    if within(pos-start,totalSamples-startSamples){appendPart(pos,totalSamples);lastSafe=-1}
   }
   if pos>start&&within(pos-start,totalSamples-startSamples){lastSafe=pos;lastSafeSamples=totalSamples}
  }
  nextPos,nextSamples:=pos+int64(frame.size),totalSamples+int64(frame.samples)
  if !within(nextPos-start,nextSamples-startSamples){
   if lastSafe<=start{return nil,errors.New("MP3 has no independent split boundary within provider limit")}
   appendPart(lastSafe,lastSafeSamples);lastSafe=-1
   if !within(nextPos-start,nextSamples-startSamples){return nil,errors.New("MP3 split interval exceeds provider limit")}
  }
  if _,e=rd.Discard(frame.size);e!=nil{return nil,e}
  pos,totalSamples=nextPos,nextSamples
  if frameCount<0{frameCount=1}else{frameCount++}
  if len(parts)>10000{return nil,errors.New("too many MP3 segments")}
 }
 if totalSamples==0||start>=pos{return nil,errors.New("no MP3 audio frames")}
 appendPart(pos,totalSamples)
 return parts,nil
}

// Existing mock AI remains API-compatible; only models that explicitly opt in
// use MP3 planning. Production SiliconFlow always opts in.
type segmentedRecordingAI interface{recordingAI; segmentLimits()(int64,int64)}
func(c *siliconClient) segmentLimits()(int64,int64){return maxASRPartBytes,maxASRPartMS}

const segmentSchema = `
CREATE TABLE IF NOT EXISTS ai_segments (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, ordinal INTEGER NOT NULL,
 start_byte INTEGER NOT NULL, end_byte INTEGER NOT NULL, start_ms INTEGER NOT NULL, end_ms INTEGER NOT NULL,
 model TEXT NOT NULL, done INTEGER NOT NULL DEFAULT 0, result TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(device_id,record_id,ordinal),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
CREATE TABLE IF NOT EXISTS local_evictions (
 device_id TEXT NOT NULL,record_id TEXT NOT NULL,format TEXT NOT NULL,sha256 TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,format,sha256),
 FOREIGN KEY(device_id,record_id,format,sha256) REFERENCES uploads(device_id,record_id,format,sha256)
);
`

func(b *stageB) prepareSegments(w aiWork,parts []mp3Part)error{
 s:=b.s;s.mu.Lock();defer s.mu.Unlock()
 tx,e:=s.db.Begin();if e!=nil{return e};defer tx.Rollback()
 var deleted int64
 if e=tx.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?",w.device,w.record).Scan(&deleted);e!=nil{return e}
 if deleted!=0{return &providerError{"recording_deleted",true}}
 var count int
 if e=tx.QueryRow("SELECT count(*) FROM ai_segments WHERE device_id=? AND record_id=?",w.device,w.record).Scan(&count);e!=nil{return e}
 if count!=0&&count!=len(parts){return &providerError{"ai_segment_plan_changed",true}}
 for i,p:=range parts{
  if count==0{
   if _,e=tx.Exec("INSERT INTO ai_segments(device_id,record_id,ordinal,start_byte,end_byte,start_ms,end_ms,model) VALUES(?,?,?,?,?,?,?,?)",w.device,w.record,i,p.Start,p.End,p.StartMS,p.EndMS,b.asrModel);e!=nil{return e}
  }else{
   var old mp3Part;var model string
   if e=tx.QueryRow("SELECT start_byte,end_byte,start_ms,end_ms,model FROM ai_segments WHERE device_id=? AND record_id=? AND ordinal=?",w.device,w.record,i).Scan(&old.Start,&old.End,&old.StartMS,&old.EndMS,&model);e!=nil{return e}
   if old!=p||model!=b.asrModel{return &providerError{"ai_segment_plan_or_model_changed",true}}
  }
 }
 return tx.Commit()
}
func(b *stageB) transcribeRecording(ctx context.Context,w aiWork,path string)(string,error){
 ai,ok:=b.ai.(segmentedRecordingAI)
 if !ok{return b.ai.transcribe(ctx,path,w.id.Bytes)}
 maxBytes,maxMS:=ai.segmentLimits()
 // For ordinary verified OEM files, let the provider decode the source.
 // Only the provider's explicit input-limit rejection triggers split planning.
 var existingSegments int
 if e:=b.s.db.QueryRow("SELECT count(*) FROM ai_segments WHERE device_id=? AND record_id=?",w.device,w.record).Scan(&existingSegments);e!=nil{return "",e}
 if _,ok:=b.ai.(*siliconClient);ok&&w.id.Bytes<=maxBytes&&existingSegments==0{
  result,e:=ai.transcribe(ctx,path,w.id.Bytes)
  var pe *providerError
  if !errors.As(e,&pe)||pe.code!="ai_input_rejected_check_model_or_audio_limits"{return result,e}
 }
 parts,e:=planMP3(ctx,path,maxBytes,maxMS)
 if e!=nil{
  if ctx.Err()!=nil{return "",ctx.Err()}
  return "",&providerError{"ai_mp3_invalid_or_no_safe_split_boundary",true}
 }
 if e=b.prepareSegments(w,parts);e!=nil{return "",e}
 f,e:=os.Open(path);if e!=nil{return "",e};defer f.Close()
 text:=make([]string,0,len(parts))
 total:=0
 for i,p:=range parts{
  if e=ctx.Err();e!=nil{return "",e}
  var done int;var result string
  b.s.mu.Lock()
  var deleted int64
  e=b.s.db.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?",w.device,w.record).Scan(&deleted)
  if e==nil&&deleted==0{e=b.s.db.QueryRow("SELECT done,result FROM ai_segments WHERE device_id=? AND record_id=? AND ordinal=?",w.device,w.record,i).Scan(&done,&result)}
  b.s.mu.Unlock()
  if e!=nil||deleted!=0{return "",&providerError{"recording_deleted_or_segment_missing",true}}
  if done==0{
   n:=p.End-p.Start
   temp,e:=os.CreateTemp(filepath.Join(b.s.root,"objects"),".stageb-work-segment-")
   if e!=nil{if isDiskPressure(e){return "",&providerError{"ai_temporary_storage_pressure",false}};return "",&providerError{"ai_temporary_storage_unavailable",false}}
   segmentPath:=temp.Name()
   release,er:=b.s.reserveWork(segmentPath,n)
   if er!=nil{temp.Close();os.Remove(segmentPath);if errors.Is(er,errStoragePressure){return "",&providerError{"ai_temporary_storage_pressure",false}};return "",er}
   copied,copyErr:=io.Copy(temp,io.NewSectionReader(f,p.Start,n))
   closeErr:=temp.Close()
   if copyErr!=nil||closeErr!=nil||copied!=n{os.Remove(segmentPath);release();if isDiskPressure(copyErr)||isDiskPressure(closeErr){return "",&providerError{"ai_temporary_storage_pressure",false}};return "",&providerError{"ai_segment_write_failed",false}}
   result,e=ai.transcribe(ctx,segmentPath,n)
   _=os.Remove(segmentPath);release()
   if e!=nil{var pe *providerError;if !errors.As(e,&pe)||pe.code!="ai_empty_transcript"{return "",e};result=""}
   b.s.mu.Lock()
   res,err:=b.s.db.Exec(`UPDATE ai_segments SET done=1,result=? WHERE device_id=? AND record_id=? AND ordinal=? AND EXISTS(
    SELECT 1 FROM record_library l WHERE l.device_id=ai_segments.device_id AND l.record_id=ai_segments.record_id AND l.cloud_deleted=0)`,result,w.device,w.record,i)
   if err==nil{var n int64;n,err=res.RowsAffected();if err==nil&&n!=1{err=sql.ErrNoRows}}
   b.s.mu.Unlock()
   if err!=nil{return "",err}
  }
  total+=len(result)+2
  if total>16<<20{return "",&providerError{"ai_transcript_exceeds_storage_limit",true}}
  text=append(text,result)
 }
 result:=strings.TrimSpace(strings.Join(text,"\n\n"));if result==""{return "",&providerError{"ai_empty_transcript",true}};return result,nil
}
