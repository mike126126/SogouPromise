package main

// v0.19.3 queue foundation. The v0.19.2 single-record spool is deliberately
// left intact. Automatic admission is a separate opt-in bound to one identity.
import (
 "errors"
 "net"
 "os"
 "path/filepath"
 "strings"
)

const autoQueueMaxPending = 8
const autoQueueMaxBytes int64 = 256 << 20
const autoQueueMaxRecords = 128

type autoPolicy struct {
 Schema int `json:"schema"`
 Enabled bool `json:"enabled"`
 Binding string `json:"binding_fingerprint"`
}

type autoQueue struct { dir, root string }

func openAutoQueue(dir string) (*autoQueue,error) {
 if e:=privateDir(dir);e!=nil{return nil,e}
 root:=filepath.Join(dir,"sync-spool-v193")
 if e:=os.Mkdir(root,0700);e!=nil&&!os.IsExist(e){return nil,e}
 if e:=privateDir(root);e!=nil{return nil,e}
 // Caller must own the exclusive Agent process lock before opening this queue.
 files,e:=os.ReadDir(root);if e!=nil{return nil,e}
 for _,f:=range files{
  if f.IsDir()&&strings.HasPrefix(f.Name(),".incoming-"){
   if e=os.RemoveAll(filepath.Join(root,f.Name()));e!=nil{return nil,e}
  }
 }
 return &autoQueue{dir:dir,root:root},nil
}
func(q *autoQueue) policyPath()string{return filepath.Join(q.dir,"sync-auto-v193.json")}
func(q *autoQueue) binding()(string,error){
 var b cloudDisk
 if e:=readPrivate(filepath.Join(q.dir,"cloud-binding.json"),&b);e!=nil||!cloudValid(b)||b.Token==""||b.Pending!=nil{return "",errors.New("confirmed binding required")}
 return digest([]byte(b.Device+"\n"+b.Origin+"\n"+b.Token)),nil
}
func(q *autoQueue) policy()(autoPolicy,error){
 var p autoPolicy
 e:=readPrivate(q.policyPath(),&p)
 if os.IsNotExist(e){return autoPolicy{Schema:1},nil}
 if e!=nil||p.Schema!=1||!validHex(p.Binding,32){return p,errors.New("invalid automatic sync settings")}
 return p,nil
}
// Authorization is root-only. Disabling preserves all staged audio and receipts.
// Changing the binding never silently reauthorizes an old recording.
func(q *autoQueue) setEnabled(uid uint32,on bool)error{
 if uid!=0{return errors.New("explicit root authorization required")}
 p,e:=q.policy();if e!=nil{return e}
 if on{
  binding,e:=q.binding();if e!=nil{return e}
  if p.Binding!=""&&p.Binding!=binding{return errors.New("binding changed; explicit queue review required")}
  p.Binding=binding
 }else if p.Binding==""{return nil}
 p.Enabled=on
 return atomicJSON(q.policyPath(),p)
}
func(q *autoQueue) enabled()bool{
 p,e:=q.policy();if e!=nil||!p.Enabled{return false};binding,e:=q.binding();return e==nil&&binding==p.Binding
}
func(q *autoQueue) authorized(m spoolManifest)error{
 p,e:=q.policy();if e!=nil||!p.Enabled||p.Binding!=m.Binding{return errors.New("automatic sync not authorized for binding")}
 current,e:=q.binding();if e!=nil||current!=p.Binding{return errors.New("automatic sync binding changed")}
 if m.Offer.Engine!="local"{return errors.New("automatic queue requires confirmed local transcript")}
 return nil
}
func(q *autoQueue) recordDir(id string)string{return filepath.Join(q.root,"ready-"+id)}
func(q *autoQueue) progressPath(id string)string{return filepath.Join(q.recordDir(id),"progress.json")}
func(q *autoQueue) manifest(id string)(spoolManifest,error){
 var m spoolManifest
 if !validHex(id,32){return m,errors.New("invalid recording identity")}
 if e:=privateDir(q.recordDir(id));e!=nil{return m,e}
 if e:=readPrivate(filepath.Join(q.recordDir(id),"manifest.json"),&m);e!=nil{return m,e}
 if m.Schema!=1||m.Record!=id||!spoolValid(m.Offer)||m.Offer.Engine!="local"||!validHex(m.Binding,32){return m,errors.New("invalid queued manifest")}
 return m,nil
}
func(q *autoQueue) progress(id string)(syncProgress,error){
 p:=syncProgress{Schema:1,Record:id,Phase:"armed"}
 if _,e:=q.manifest(id);e!=nil{return p,e}
 e:=readPrivate(q.progressPath(id),&p)
 if os.IsNotExist(e){return syncProgress{Schema:1,Record:id,Phase:"armed"},nil}
 if e!=nil||p.Schema!=1||p.Record!=id||p.Attempts<0||p.Attempts>12||p.NextAttempt<0||(p.Phase!="armed"&&p.Phase!="retry"&&p.Phase!="done")||(p.Phase=="done"&&!validHex(p.Receipt,32)){return p,errors.New("invalid queued progress")}
 return p,nil
}
func(q *autoQueue) completed(id string)bool{p,e:=q.progress(id);return e==nil&&p.Phase=="done"}
func(q *autoQueue) saveProgress(p syncProgress)error{
 if _,e:=q.manifest(p.Record);e!=nil{return e}
 if p.Schema!=1||p.Attempts<0||p.Attempts>12||p.NextAttempt<0||(p.Phase!="armed"&&p.Phase!="retry"&&p.Phase!="done")||(p.Phase=="done"&&!validHex(p.Receipt,32)){return errors.New("invalid queue progress")}
 old,e:=q.progress(p.Record);if e!=nil{return e}
 if old.Phase=="done"{
  if p!=old{return errors.New("completed receipt immutable")}
  return nil
 }
 return atomicJSON(q.progressPath(p.Record),p)
}
// Only project-owned staging copies may be removed, and only after a durable
// completion receipt. The OEM recording and transcript source are untouched.
func(q *autoQueue) reclaim(id string)error{
 if !q.completed(id){return errors.New("verified receipt required")}
 root:=q.recordDir(id)
 m,e:=q.manifest(id);if e!=nil{return e}
 for _,name:=range []string{m.Offer.audioName(),"transcript.txt","segments.json"}{
  p:=filepath.Join(root,name)
  st,e:=os.Lstat(p);if os.IsNotExist(e){continue};if e!=nil{return e}
  if !st.Mode().IsRegular()||st.Mode().Perm()!=0600{return errors.New("unexpected staging file")}
  if e=os.Remove(p);e!=nil&&!os.IsNotExist(e){return e}
 }
 d,e:=os.Open(root);if e!=nil{return e};defer d.Close();return d.Sync()
}
// Admission counts durable pending records and actual staging budgets.
// Serial receiver only; upload completion may reclaim files concurrently.
func(q *autoQueue) admit(offer spoolOffer)error{
 files,e:=os.ReadDir(q.root);if e!=nil{return e}
 var bytes int64
 pending,total:=0,0
 for _,f:=range files{
  if !strings.HasPrefix(f.Name(),"ready-"){continue}
  id:=strings.TrimPrefix(f.Name(),"ready-")
  m,e:=q.manifest(id);if e!=nil{return e}
  total++
  p,e:=q.progress(id);if e!=nil{return e}
  if p.Phase=="done"{if e=q.reclaim(id);e!=nil{return e};continue}
  pending++;bytes+=m.Offer.Size+m.Offer.TextSize+m.Offer.SegmentsSize
 }
 if total>=autoQueueMaxRecords||pending>=autoQueueMaxPending||bytes+offer.Size+offer.TextSize+offer.SegmentsSize>autoQueueMaxBytes{return errors.New("automatic queue quota reached")}
 return nil
}
func(q *autoQueue) status(id string)(syncProgress,error){
 p:=syncProgress{Schema:1,Record:id,Phase:"not_staged"}
 if !validHex(id,32){return p,errors.New("invalid recording identity")}
 if !q.enabled(){return syncProgress{Schema:1,Phase:"disabled"},nil}
 if _,e:=os.Lstat(q.recordDir(id));os.IsNotExist(e){return p,nil}else if e!=nil{return p,e}
 if _,e:=q.ready(id);e!=nil{return p,e};return q.progress(id)
}
func(q *autoQueue) ready(id string)(spoolManifest,error){
 m,e:=q.manifest(id);if e!=nil{return m,e}
 if e=q.authorized(m);e!=nil{return m,e}
 fresh,e:=spoolIdentity(q.dir,m.Offer);if e!=nil||fresh!=m{return m,errors.New("queued recording identity changed")}
 return m,nil
}

const autoSpoolSocket="@org.sogoupromise.agent.spool.v193"
func(q *autoQueue) start()(*net.UnixListener,error){
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:autoSpoolSocket,Net:"unix"});if e!=nil{return nil,e}
 go func(){for{
  c,e:=l.AcceptUnix();if e!=nil{return}
  func(){defer c.Close();uid,e:=peer(c);if e!=nil||uid!=1000{return};receiveSpoolMode(c,q.dir,q.root,q)}()
 }}()
 return l,nil
}
