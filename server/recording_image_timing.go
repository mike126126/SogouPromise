package main

import("math";"path";"regexp";"strconv";"time")

var e2PhotoClock=regexp.MustCompile(`^([0-9]{8}_[0-9]{6})_([0-9]{3})_rec\.jpg$`)
var e2AudioClock=regexp.MustCompile(`^[0-9]{8}_[0-9]{6}_[A-Za-z0-9_-]+\.(wav|mp3)$`)
// Derive a per-record calibration, not a firmware-wide assumption. Filename
// timestamps corroborate native marks only; they never replace a missing mark.
// When clock changes/pauses or ambiguous units defeat the cross-check, return
// nil and retain original order. Millisecond positions are native estimates,
// not sample-aligned measurements.
func calibratedImageOffsets(audio string,duration int64,pages []imageDocumentPage,marks []int64)([]*int64,string){
 if !e2AudioClock.MatchString(audio)||duration<=0||duration>31_536_000_000||len(pages)==0||len(pages)!=len(marks){return nil,""}
 start,ok:=oemAudioDate(audio);if !ok{return nil,""}
 clocks:=make([]float64,len(pages))
 for i,p:=range pages{
  m:=e2PhotoClock.FindStringSubmatch(path.Base(p.Relative));if m==nil||marks[i]<0||p.Ordinal!=i{return nil,""}
  t,e:=time.Parse("20060102_150405",m[1]);if e!=nil{return nil,""}
  ms,e:=strconv.Atoi(m[2]);if e!=nil{return nil,""}
  clocks[i]=float64(t.Sub(start).Milliseconds())+float64(ms)
  if clocks[i] < -1000||clocks[i]>float64(duration)+2000{return nil,""}
 }
 var candidate []*int64;count:=0
 // Some OEM paths expose seconds, milliseconds or microseconds. A scale
 // is usable only when it is the unique match across every original page.
 for _,scale:=range []float64{1,1000,.001}{
  values:=make([]*int64,len(pages));valid:=true
  for i,mark:=range marks{
   n:=float64(mark)*scale
   if n<0||n>float64(duration)||math.Abs(n-clocks[i])>1800{valid=false;break}
   v:=int64(math.Round(n));values[i]=&v
  }
  if valid{candidate=values;count++}
 }
 if count!=1{return nil,""}
 return candidate,"native_mark_filename_crosscheck"
}
func(s *store) recordingImageOffsets(m imageDocumentManifest)([]*int64,string){
 if m.Record==""{return nil,""}
 // Original filename metadata must agree across both audio formats. Do
 // not parse the mutable title, created string, or upload time.
 rows,e:=s.db.Query("SELECT filename FROM asset_original_names WHERE device_id=? AND record_id=? ORDER BY format",m.Device,m.Record)
 if e!=nil{return nil,""}
 var name string;var start time.Time
 for rows.Next(){var f string;if rows.Scan(&f)!=nil{rows.Close();return nil,""}
  if !e2AudioClock.MatchString(f){continue}
  t,ok:=oemAudioDate(f);if !ok{continue}
  if name!=""&&!start.Equal(t){rows.Close();return nil,""}
  name=f;start=t
 }
 e=rows.Err();rows.Close();if e!=nil||name==""{return nil,""}
 var duration int64
 if e=s.db.QueryRow("SELECT COALESCE(MAX(duration_ms),0) FROM audio_metadata WHERE device_id=? AND record_id=?",m.Device,m.Record).Scan(&duration);e!=nil{return nil,""}
 return calibratedImageOffsets(name,duration,m.Pages,m.NativeMarks)
}
