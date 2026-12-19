package main

import (
 "bufio"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net"
 "os"
 "path/filepath"
 "strings"
 "syscall"
 "time"
)

const spoolSocket="@org.sogoupromise.agent.spool.v19"
const spoolLimit=64<<20
const spoolTextLimit=4<<20
const spoolReserve=128<<20
type spoolOffer struct{
 ID string `json:"id"`
 Fingerprint string `json:"fingerprint"`
 Engine string `json:"engine"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
 TextSize int64 `json:"text_size"`
 TextSHA string `json:"text_sha256"`
 Format string `json:"format,omitempty"`
 SegmentsSize int64 `json:"segments_size,omitempty"`
 SegmentsSHA string `json:"segments_sha256,omitempty"`
}
type spoolManifest struct{
 Schema int `json:"schema"`
 Offer spoolOffer `json:"offer"`
 Device string `json:"device_id"`
 Binding string `json:"binding_fingerprint"`
 Record string `json:"record_id"`
}
type spoolAck struct{
 OK bool `json:"ok"`
 Phase string `json:"phase,omitempty"`
 Record string `json:"record_id,omitempty"`
 Error string `json:"error,omitempty"`
}
// Empty format is the on-disk v0.19.3 legacy WAV offer; never rewrite it.
func(v spoolOffer) audioFormat()string{if v.Format==""{return "wav"};return v.Format}
func(v spoolOffer) audioName()string{return "audio."+v.audioFormat()}
func spoolValid(v spoolOffer)bool{
 return (v.audioFormat()=="wav"||v.audioFormat()=="mp3")&&validRecordingID(v.ID)&&validFingerprint(v.Fingerprint)&&v.Size>44&&v.Size<=spoolLimit&&validHex(v.SHA,32)&&v.TextSize>=0&&v.TextSize<=spoolTextLimit&&validHex(v.TextSHA,32)&&
 (v.Engine=="local"||v.Engine=="cloud"&&v.TextSize==0)&&v.validSegments()
}
// Old manifests omit both fields; never change their identity or receipt.
func(v spoolOffer) validSegments()bool{
 if v.SegmentsSize==0{return v.SegmentsSHA==""}
 return v.Engine=="local"&&v.SegmentsSize>0&&v.SegmentsSize<=spoolTextLimit&&validHex(v.SegmentsSHA,32)
}
func(v spoolOffer) segmentsVerified(dir string)bool{return v.SegmentsSize==0||verifySpoolFile(filepath.Join(dir,"segments.json"),v.SegmentsSize,v.SegmentsSHA)}
func spoolIdentity(dir string,v spoolOffer)(spoolManifest,error){
 var b cloudDisk
 if e:=readPrivate(filepath.Join(dir,"cloud-binding.json"),&b);e!=nil||!cloudValid(b)||b.Token==""||b.Pending!=nil{return spoolManifest{},errors.New("confirmed binding required")}
 s,e:=load(dir);if e!=nil{return spoolManifest{},errors.New("recording ledger unavailable")}
 for _,t:=range s.Recordings{
  if t.ID==v.ID&&t.Fingerprint==v.Fingerprint&&t.Engine==v.Engine&&((t.Engine=="local"&&t.State=="local_done")||(t.Engine=="cloud"&&t.State=="waiting_cloud")){
   return spoolManifest{1,v,b.Device,digest([]byte(b.Device+"\n"+b.Origin+"\n"+b.Token)),digest([]byte("android-record-v1\n"+v.ID+"\n"+v.Fingerprint))},nil
  }
 }
 return spoolManifest{},errors.New("no matching durable recording task")
}
func spoolRead(c *net.UnixConn,r *bufio.Reader,path string,size int64,sha string)error{
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{return e};defer f.Close()
 h:=sha256.New();w:=io.MultiWriter(f,h);buf:=make([]byte,64<<10)
 for left:=size;left>0;{
  n:=int64(len(buf));if left<n{n=left}
  if e=c.SetReadDeadline(time.Now().Add(5*time.Second));e!=nil{return e}
  if _,e=io.ReadFull(r,buf[:n]);e!=nil{return e}
  if _,e=w.Write(buf[:n]);e!=nil{return e};left-=n
 }
 if hex.EncodeToString(h.Sum(nil))!=sha{return errors.New("content digest mismatch")}
 if e=f.Sync();e!=nil{return e};return f.Close()
}
func verifySpoolFile(path string,size int64,sha string)bool{
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=0600||st.Size()!=size{return false}
 f,e:=os.Open(path);if e!=nil{return false};defer f.Close()
 h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,size+1));return e==nil&&n==size&&hex.EncodeToString(h.Sum(nil))==sha
}
func spoolConnection(c *net.UnixConn,dir,root string){
 defer c.Close()
 uid,e:=peer(c);if e!=nil||uid!=1000{return}
 receiveSpool(c,dir,root)
}
func receiveSpool(c *net.UnixConn,dir,root string){
 receiveSpoolMode(c,dir,root,nil)
}
// A separate automatic queue never overwrites the accepted v0.19.2 test slot.
func receiveSpoolMode(c *net.UnixConn,dir,root string,q *autoQueue){
 c.SetDeadline(time.Now().Add(5*time.Second))
 respond:=func(v spoolAck){_ =c.SetWriteDeadline(time.Now().Add(3*time.Second));_ =json.NewEncoder(c).Encode(v)}
 fail:=func(msg string){respond(spoolAck{Error:msg})}
 if !androidMigrationRead(){fail("server migration busy");return};defer androidMigrationGate.RUnlock()
 r:=bufio.NewReaderSize(c,maxFrame)
 var v spoolOffer
 line,e:=r.ReadSlice('\n');if e!=nil{fail("invalid offer");return}
 dec:=json.NewDecoder(strings.NewReader(string(line)));dec.DisallowUnknownFields()
 if e=dec.Decode(&v);e!=nil||dec.Decode(new(any))!=io.EOF||!spoolValid(v){fail("invalid offer");return}
 if q==nil&&(v.audioFormat()!="wav"||v.SegmentsSize!=0){fail("legacy spool requires WAV");return}
 manifest,e:=spoolIdentity(dir,v);if e!=nil{fail(e.Error());return}
 dest:=filepath.Join(root,"ready")
 if q!=nil{if e=q.authorized(manifest);e!=nil{fail(e.Error());return};dest=q.recordDir(manifest.Record)}
 if _,e=os.Lstat(dest);e==nil{
  var old spoolManifest
  if q!=nil&&readPrivate(filepath.Join(dest,"manifest.json"),&old)==nil&&old==manifest&&q.completed(manifest.Record){respond(spoolAck{OK:true,Phase:"done",Record:manifest.Record});return}
  if readPrivate(filepath.Join(dest,"manifest.json"),&old)==nil&&old==manifest&&verifySpoolFile(filepath.Join(dest,v.audioName()),v.Size,v.SHA)&&verifySpoolFile(filepath.Join(dest,"transcript.txt"),v.TextSize,v.TextSHA)&&v.segmentsVerified(dest){respond(spoolAck{OK:true,Phase:"staged",Record:manifest.Record});return}
  fail("single test spool occupied");return
 }else if !os.IsNotExist(e){fail("spool unavailable");return}
 // Only one serial client per listener. A failed transfer is never published.
 if q!=nil{if e=q.admit(v);e!=nil{fail(e.Error());return}}
 var space syscall.Statfs_t
 if e=syscall.Statfs(root,&space);e!=nil||uint64(space.Bavail)*uint64(space.Bsize)<uint64(v.Size+v.TextSize+v.SegmentsSize+spoolReserve){fail("insufficient recording storage reserve");return}
 stage,e:=os.MkdirTemp(root,".incoming-");if e!=nil{fail("spool unavailable");return};defer os.RemoveAll(stage)
 respond(spoolAck{OK:true,Phase:"send",Record:manifest.Record})
 if e=spoolRead(c,r,filepath.Join(stage,v.audioName()),v.Size,v.SHA);e!=nil{fail("audio transfer incomplete");return}
 if e=spoolRead(c,r,filepath.Join(stage,"transcript.txt"),v.TextSize,v.TextSHA);e!=nil{fail("transcript transfer incomplete");return}
 if v.SegmentsSize>0{
  if e=spoolRead(c,r,filepath.Join(stage,"segments.json"),v.SegmentsSize,v.SegmentsSHA);e!=nil{fail("segment transfer incomplete");return}
  if _,e=readSpoolSegments(stage,v);e!=nil{fail("invalid transcript segments");return}
 }
 // Bridge checks source identity and recording guard again before sending this byte.
 c.SetReadDeadline(time.Now().Add(5*time.Second))
 if b,e:=r.ReadByte();e!=nil||b!=1{fail("publication not confirmed");return}
 fresh,e:=spoolIdentity(dir,v);if e!=nil||fresh!=manifest{fail("binding or task changed");return}
 if q!=nil{if e=q.authorized(manifest);e!=nil{fail(e.Error());return}}
 if e=atomicJSON(filepath.Join(stage,"manifest.json"),manifest);e!=nil{fail("manifest persistence failed");return}
 if e=os.Rename(stage,dest);e!=nil{fail("publication failed");return}
 d,e:=os.Open(root);if e!=nil{fail("publication not confirmed");return};e=d.Sync();d.Close();if e!=nil{fail("publication not confirmed");return}
 respond(spoolAck{OK:true,Phase:"staged",Record:manifest.Record})
}
func startSpool(dir string)(*net.UnixListener,error){
 root:=filepath.Join(dir,"sync-spool-v19")
 if e:=os.Mkdir(root,0700);e!=nil&&!os.IsExist(e){return nil,e}
 if e:=privateDir(root);e!=nil{return nil,e}
 // No previous process is alive: the main agent socket was acquired first.
 // Discard only abandoned unpublished directories under our private root.
 files,e:=os.ReadDir(root);if e!=nil{return nil,e}
 for _,f:=range files{if f.IsDir()&&strings.HasPrefix(f.Name(),".incoming-"){if e=os.RemoveAll(filepath.Join(root,f.Name()));e!=nil{return nil,e}}}
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:spoolSocket,Net:"unix"});if e!=nil{return nil,e}
 go func(){for{c,e:=l.AcceptUnix();if e!=nil{return};spoolConnection(c,dir,root)}}()
 return l,nil
}
