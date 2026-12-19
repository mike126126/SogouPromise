package main

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "math"
 "net/http"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "time"
)

// Legacy tables require a device FK. This reserved, permanently revoked
// storage namespace is never returned as a paired device and has no token.
const importNamespace = "00000000000000000000000000000000"
const importLimit int64 = 1_000_000_000
const importDuration int64 = 3*60*60*1000
const importSchema = `CREATE TABLE IF NOT EXISTS manual_imports (
 record_id TEXT PRIMARY KEY, original_filename TEXT NOT NULL, sha256 TEXT NOT NULL,
 format TEXT NOT NULL, size INTEGER NOT NULL, duration_ms INTEGER NOT NULL);`

func allowedImportFormat(f string)bool{
 switch f{case "mp3","wav","m4a","aac","flac":return true};return false
}
func recordingContentType(f string)string{
 switch f{case "wav":return "audio/wav";case "m4a":return "audio/mp4";case "aac":return "audio/aac";case "flac":return "audio/flac";default:return "audio/mpeg"}
}

// ffprobe validates actual container/codec and duration. ffmpeg subsequently
// decodes the whole audio to a null sink, rejecting corrupt/truncated inputs.
// No network protocols, no input filenames supplied by the browser in commands.
func probeImport(ctx context.Context,path,format string)(int64,error){
 if _,e:=exec.LookPath("ffprobe");e!=nil{return 0,errors.New("服务器需要安装 ffprobe 和 ffmpeg")}
 if _,e:=exec.LookPath("ffmpeg");e!=nil{return 0,errors.New("服务器需要安装 ffprobe 和 ffmpeg")}
 if !allowedImportFormat(format){return 0,errors.New("不支持的音频格式")}
 demuxer:=format;if format=="m4a"{demuxer="mov"}
 ctx,cancel:=context.WithTimeout(ctx,15*time.Minute);defer cancel()
 raw,e:=exec.CommandContext(ctx,"ffprobe","-v","error","-protocol_whitelist","file","-f",demuxer,"-show_entries","format=format_name,duration:stream=codec_type,codec_name","-of","json",path).Output()
 if e!=nil||len(raw)>65536{return 0,errors.New("无法识别音频格式")}
 var p struct{Format struct{Name string `json:"format_name"`;Duration string `json:"duration"`};Streams []struct{Type string `json:"codec_type"`;Codec string `json:"codec_name"`}}
 if json.Unmarshal(raw,&p)!=nil{return 0,errors.New("音频元数据无效")}
 expected:=format;if format=="m4a"{expected="m4a"}
 found:=false
 for _,f:=range strings.Split(p.Format.Name,","){if f==expected{found=true}}
 if !found||len(p.Streams)!=1||p.Streams[0].Type!="audio"{return 0,errors.New("文件实际格式与所选音频类型不一致，或包含多个流")}
 sec,e:=strconv.ParseFloat(p.Format.Duration,64)
 if e!=nil||math.IsNaN(sec)||math.IsInf(sec,0)||sec<=0||sec>float64(importDuration)/1000{return 0,errors.New("无法确认时长或录音超过3小时")}
 cmd:=exec.CommandContext(ctx,"ffmpeg","-nostdin","-v","error","-xerror","-protocol_whitelist","file","-f",demuxer,"-i",path,"-map","0:a:0","-f","null","-")
 if e=cmd.Run();e!=nil{return 0,errors.New("音频完整性验证失败")}
 return int64(math.Ceil(sec*1000)),nil
}
var importSlots=make(chan struct{},2)
func(a *api) importAudio(w http.ResponseWriter,r *http.Request){
 s:=a.s
 if r.Method!="POST"||r.Header.Get("Origin")!=a.origin||r.Header.Get("Content-Type")!="application/octet-stream"{http.Error(w,"invalid import request",400);return}
 s.mu.Lock()
 ok:=a.adminOK(r,true);ready:=s.phaseB!=nil&&s.phaseB.remote!=nil
 s.mu.Unlock()
 if !ok{http.Error(w,"administrator required",403);return};if !ready{http.Error(w,"请先配置主存储",409);return}
 id:=r.Header.Get("X-Import-ID")
 name,e:=url.PathUnescape(r.Header.Get("X-Import-Name"))
 format:=strings.ToLower(strings.TrimPrefix(filepath.Ext(name),"."))
 if e!=nil||!validHex(id,32)||!validLabel(name,256,false)||strings.ContainsAny(name,"/\\")||!allowedImportFormat(format)||r.ContentLength<=0||r.ContentLength>importLimit{http.Error(w,"无效文件，单文件上限1GB",400);return}
 select{case importSlots<-struct{}{}:defer func(){<-importSlots}();default:http.Error(w,"导入繁忙，请重试",429);return}
 rnd,e:=randomHex(16);if e!=nil{http.Error(w,"server unavailable",503);return}
 path:=filepath.Join(s.root,"objects",".stageb-work-"+rnd)
 release,e:=s.reserveWork(path,r.ContentLength);if e!=nil{storageUploadError(w,e);return};defer release()
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{storageUploadError(w,e);return}
 defer os.Remove(path)
 h:=sha256.New()
 ctl:=http.NewResponseController(w)
 _=ctl.SetReadDeadline(time.Now().Add(30*time.Minute))
 _=ctl.SetWriteDeadline(time.Now().Add(45*time.Minute))
 n,e:=io.Copy(io.MultiWriter(f,h),http.MaxBytesReader(w,r.Body,importLimit))
 syncErr:=f.Sync();closeErr:=f.Close()
 if e!=nil||syncErr!=nil||closeErr!=nil||n!=r.ContentLength{http.Error(w,"上传不完整，请重试",400);return}
 sha:=hex.EncodeToString(h.Sum(nil))
 // Validate before publishing any library record. Retrying the same request is
 // idempotent, and never overwrites an existing recording or deleted record.
 dur,e:=probeImport(r.Context(),path,format);if e!=nil{http.Error(w,e.Error(),400);return}
 s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,true){http.Error(w,"会话已失效",403);return}
 var old string
 e=s.db.QueryRow("SELECT sha256 FROM manual_imports WHERE record_id=?",id).Scan(&old)
 if e==nil{if old!=sha{http.Error(w,"导入编号冲突",409);return};var deleted int64;if s.db.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?",importNamespace,id).Scan(&deleted)!=nil||deleted!=0{http.Error(w,"录音已删除",410);return};writeJSON(w,map[string]string{"record_id":id,"state":"received"});return}
 if !errors.Is(e,sql.ErrNoRows){http.Error(w,"database unavailable",503);return}
 var namespaceToken string
 e=s.db.QueryRow("SELECT token_hash FROM devices WHERE id=?",importNamespace).Scan(&namespaceToken)
 if e==nil&&namespaceToken!=hashHex([]byte("manual-import-storage-no-device-token"))||e!=nil&&!errors.Is(e,sql.ErrNoRows){http.Error(w,"import namespace unavailable",409);return}
 if e=s.dbWriteBudget();e!=nil{storageUploadError(w,e);return}
 identity:=uploadIdentity{1,importNamespace,id,format,n,sha}
 dst:=s.objectPath(identity)
 createdObject:=false;committed:=false
 if e=os.Link(path,dst);e!=nil{if !errors.Is(e,os.ErrExist)||!verifyObject(dst,n,sha){http.Error(w,"音频保存失败",503);return}}else{createdObject=true}
 defer func(){if createdObject&&!committed{_ = os.Remove(dst)}}()
 // fsync directory before durable receipt. A crash can leave an inert object,
 // but never an acknowledged record pointing at missing bytes.
 dir,e:=os.Open(filepath.Dir(dst));if e!=nil{http.Error(w,"音频保存失败",503);return};e=dir.Sync();_ =dir.Close();if e!=nil{http.Error(w,"音频保存失败",503);return}
 tx,e:=s.db.Begin();if e!=nil{http.Error(w,"database unavailable",503);return};defer tx.Rollback()
 now:=time.Now();receipt,e:=randomHex(16);if e!=nil{http.Error(w,"server unavailable",503);return}
 created:=now.Format("2006-01-02 15:04:05");title:=strings.TrimSuffix(name,filepath.Ext(name));if title==""{title=created}
 statements:=[]struct{q string;args []any}{
  {"INSERT OR IGNORE INTO devices(id,token_hash,created,revoked) VALUES(?,?,?,?)",[]any{importNamespace,hashHex([]byte("manual-import-storage-no-device-token")),now.Unix(),now.Unix()}},
  {"INSERT INTO live_records(device_id,record_id,record_type,created) VALUES(?,?,0,?)",[]any{importNamespace,id,created}},
  {"INSERT INTO record_library(device_id,record_id,name,local_state) VALUES(?,?,?,'absent')",[]any{importNamespace,id,title}},
  {"INSERT INTO manual_imports VALUES(?,?,?,?,?,?)",[]any{id,name,sha,format,n,dur}},
  {"INSERT INTO record_primary VALUES(?,?,?)",[]any{importNamespace,id,format}},
  {"INSERT INTO uploads(device_id,record_id,format,sha256,size,offset,receipt) VALUES(?,?,?,?,?,?,?)",[]any{importNamespace,id,format,sha,n,n,receipt}},
  {"INSERT INTO audio_metadata VALUES(?,?,?,?,?)",[]any{importNamespace,id,format,sha,dur}},
 }
 for _,v:=range statements{if _,e=tx.Exec(v.q,v.args...);e!=nil{http.Error(w,"导入保存失败",503);return}}
 if validOriginalFilename(name,format){if e=rememberOriginalName(tx,uploadIdentity{1,importNamespace,id,format,n,sha},name);e!=nil{http.Error(w,"原始文件名保存失败",503);return}}
 if e=tx.Commit();e!=nil{http.Error(w,"导入保存失败",503);return}
 committed=true
 writeJSON(w,map[string]string{"record_id":id,"state":"received"})
}

func (b *stageB) transcribeImported(ctx context.Context,w aiWork,source string)(string,error){
 // Original storage and identity are unchanged. Convert to an ephemeral
 // deterministic mono MP3 for the legacy SiliconFlow multipart/split path.
 rnd,e:=randomHex(16);if e!=nil{return "",e}
 target:=filepath.Join(b.s.root,"objects",".stageb-work-"+rnd)
 release,e:=b.s.reserveWork(target,100<<20);if e!=nil{return "",&providerError{"ai_temporary_storage_pressure",false}}
 defer release();defer os.Remove(target)
 c,cancel:=context.WithTimeout(ctx,15*time.Minute);defer cancel()
 cmd:=exec.CommandContext(c,"ffmpeg","-nostdin","-v","error","-xerror","-protocol_whitelist","file","-i",source,"-map","0:a:0","-map_metadata","-1","-ac","1","-ar","16000","-b:a","64k","-reservoir","0","-f","mp3","-n",target)
 if e=cmd.Run();e!=nil{return "",&providerError{"ai_import_audio_conversion_failed",true}}
 fi,e:=os.Stat(target);if e!=nil||fi.Size()<=0||fi.Size()>100<<20{return "",&providerError{"ai_import_audio_conversion_failed",true}}
 w.id.Bytes=fi.Size()
 return b.transcribeRecording(ctx,w,target)
}
