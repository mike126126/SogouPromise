// Android system-level agent foundation. No recording or network access in v0.16.
package main

import (
 "bufio"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "net"
 "os"
 "os/exec"
 "os/signal"
 "path/filepath"
 "runtime"
 "strconv"
 "strings"
 "syscall"
 "time"
)

const version = "0.19.3-poc"
const socket = "@org.sogoupromise.agent.v16"
const stateDir = "/data/local/sogoupromise-agent-v16"
const workerBinary = "/data/local/sogoupromise-agent-v16-bin"
const workerUID = 65534
const maxFrame = 4096

type config struct {
 Schema int `json:"schema"`
 Revision uint64 `json:"revision"`
 Engine string `json:"engine"`
}
type task struct {
 ID string `json:"id"`
 State string `json:"state"`
}
type recordingTask struct {
 ID string `json:"id"`
 Fingerprint string `json:"fingerprint"`
 Engine string `json:"engine"`
 State string `json:"state"`
}
type state struct {
 Config config `json:"config"`
 Tasks []task `json:"tasks"`
 Recordings []recordingTask `json:"recordings,omitempty"`
}
type request struct {
 Op string `json:"op"`
 ID string `json:"id,omitempty"`
 Engine string `json:"engine,omitempty"`
 Revision uint64 `json:"revision,omitempty"`
 Fingerprint string `json:"fingerprint,omitempty"`
 Result string `json:"result,omitempty"`
 Origin string `json:"origin,omitempty"`
 Confirm bool `json:"confirm,omitempty"`
}
type response struct {
 OK bool `json:"ok"`
 Error string `json:"error,omitempty"`
 Version string `json:"version,omitempty"`
 PID int `json:"pid,omitempty"`
 UID int `json:"uid"`
 Config *config `json:"config,omitempty"`
 Tasks []task `json:"tasks,omitempty"`
 Recordings []recordingTask `json:"recordings,omitempty"`
 Pair *pairView `json:"pair,omitempty"`
 Sync *syncProgress `json:"sync,omitempty"`
}
func validID(s string) bool {
 if len(s)<1||len(s)>64{return false}
 for _,r:=range s {if !(r>='a'&&r<='z'||r>='A'&&r<='Z'||r>='0'&&r<='9'||r=='-'||r=='_'){return false}}
 return true
}
func validRecordingID(s string) bool {
 if len(s)<1||len(s)>20{return false}
 for _,c:=range s{if c<'0'||c>'9'{return false}}
 return s!="0"
}
func validFingerprint(s string)bool{
 if len(s)!=64{return false}
 for _,c:=range s{if !(c>='0'&&c<='9'||c>='a'&&c<='f'){return false}}
 return true
}
func validRecording(t recordingTask)bool{
 if !validRecordingID(t.ID)||!validFingerprint(t.Fingerprint){return false}
 if t.Engine=="cloud"{return t.State=="waiting_cloud"}
 if t.Engine!="local"{return false}
 return t.State=="pending_local"||t.State=="local_done"||t.State=="local_failed"||t.State=="duplicate_audio"
}
func validState(s state) bool {
 if s.Config.Schema!=1||s.Config.Revision==0||(s.Config.Engine!="local"&&s.Config.Engine!="cloud")||len(s.Tasks)>128{return false}
 seen:=map[string]bool{}
 for _,t:=range s.Tasks{if !validID(t.ID)||t.State!="test_pending"||seen[t.ID]{return false};seen[t.ID]=true}
 if len(s.Recordings)>128{return false};seen=map[string]bool{}
 for _,t:=range s.Recordings{if !validRecording(t)||seen[t.ID]{return false};seen[t.ID]=true}
 return true
}
func persist(dir string,s state) error {
 if !validState(s){return errors.New("invalid state")}
 f,e:=os.CreateTemp(dir,".state-");if e!=nil{return e}
 defer os.Remove(f.Name());defer f.Close()
 if e=json.NewEncoder(f).Encode(s);e!=nil{return e}
 if e=f.Sync();e!=nil{return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),filepath.Join(dir,"state.json"));e!=nil{return e}
 d,e:=os.Open(dir);if e!=nil{return e};defer d.Close();return d.Sync()
}
func load(dir string)(state,error){
 s:=state{Config:config{Schema:1,Revision:1,Engine:"local"},Tasks:[]task{}}
 f,e:=os.Open(filepath.Join(dir,"state.json"))
 if os.IsNotExist(e){return s,persist(dir,s)}
 if e!=nil{return s,e};defer f.Close()
 dec:=json.NewDecoder(io.LimitReader(f,65537));dec.DisallowUnknownFields()
 if e=dec.Decode(&s);e!=nil{return s,e}
 if e=dec.Decode(new(interface{}));e!=io.EOF||!validState(s){return s,errors.New("invalid persisted state")}
 return s,nil
}
func peer(c *net.UnixConn)(uint32,error){
 raw,e:=c.SyscallConn();if e!=nil{return 0,e}
 var cred *syscall.Ucred;var inner error
 e=raw.Control(func(fd uintptr){cred,inner=syscall.GetsockoptUcred(int(fd),syscall.SOL_SOCKET,syscall.SO_PEERCRED)})
 if e!=nil{return 0,e};if inner!=nil{return 0,inner};return cred.Uid,nil
}
func readFrame(r io.Reader,v interface{})error{
 b,e:=bufio.NewReaderSize(r,maxFrame).ReadSlice('\n')
 if e!=nil{return e};if len(b)>maxFrame{return errors.New("frame too large")}
 dec:=json.NewDecoder(strings.NewReader(string(b)));dec.DisallowUnknownFields()
 if e=dec.Decode(v);e!=nil{return e}
 if e=dec.Decode(new(interface{}));e!=io.EOF{return errors.New("extra JSON")}
 return nil
}
func handle(s *state,dir string,r request,uid uint32)response{
 fail:=func(m string)response{return response{Error:m,UID:os.Getuid()}}
 ok:=func()response{return response{OK:true,Version:version,PID:os.Getpid(),UID:os.Getuid(),Config:&s.Config,Tasks:s.Tasks,Recordings:s.Recordings}}
 if uid!=0&&uid!=1000{return fail("unauthorized peer")}
 switch r.Op{
 case "status":return ok()
 case "record_offer","record_result":
  if uid!=1000{return fail("OEM bridge only")}
  if !validRecordingID(r.ID)||!validFingerprint(r.Fingerprint){return fail("invalid recording identity")}
 case "test_enqueue","test_remove","test_config":
  // Only root diagnostics can mutate synthetic test data. No real ASR work.
  if uid!=0{return fail("root diagnostics only")}
 default:return fail("unsupported operation")
 }
 next:=*s;next.Tasks=append([]task{},s.Tasks...);next.Recordings=append([]recordingTask{},s.Recordings...)
 switch r.Op{
 case "record_offer":
  for _,t:=range next.Recordings{if t.ID==r.ID{
   if t.Fingerprint!=r.Fingerprint{return fail("recording identity conflict")}
   return ok()
  }}
  if len(next.Recordings)>=128{return fail("recording ledger full")}
  phase:="pending_local";if next.Config.Engine=="cloud"{phase="waiting_cloud"}
  next.Recordings=append(next.Recordings,recordingTask{ID:r.ID,Fingerprint:r.Fingerprint,Engine:next.Config.Engine,State:phase})
 case "record_result":
  found:=false
  for i,t:=range next.Recordings{if t.ID==r.ID{
   if t.Fingerprint!=r.Fingerprint{return fail("recording identity conflict")}
   if t.State==r.Result{return ok()}
   if t.State!="pending_local"||t.Engine!="local"||(r.Result!="local_done"&&r.Result!="local_failed"&&r.Result!="duplicate_audio"){return fail("invalid result transition")}
   next.Recordings[i].State=r.Result;found=true;break
  }}
  if !found{return fail("recording not offered")}
 case "test_enqueue":
  if !validID(r.ID){return fail("invalid ID")}
  for _,t:=range next.Tasks{if t.ID==r.ID{return ok()}}
  if len(next.Tasks)>=128{return fail("queue full")}
  next.Tasks=append(next.Tasks,task{ID:r.ID,State:"test_pending"})
 case "test_remove":
  for i,t:=range next.Tasks{if t.ID==r.ID{next.Tasks=append(next.Tasks[:i],next.Tasks[i+1:]...);break}}
 case "test_config":
  if r.Revision!=next.Config.Revision{return fail("revision conflict")}
  if r.Engine!="local"&&r.Engine!="cloud"{return fail("invalid engine")}
  if next.Config.Engine==r.Engine{return ok()}
  if next.Config.Revision==^uint64(0){return fail("revision exhausted")}
  next.Config.Engine=r.Engine;next.Config.Revision++
 }
 if e:=persist(dir,next);e!=nil{
  // Rename may already have succeeded; restart and reload before accepting more mutations.
  log.Fatal("durability error: ",e)
 }
 *s=next;return ok()
}
func serve()error{
 if os.Getuid()!=workerUID||os.Getgid()!=workerUID{return errors.New("worker must be unprivileged")}
 // Acquire the exclusive agent socket before recovering any interrupted migration.
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:socket,Net:"unix"});if e!=nil{return e};defer l.Close()
 if e=migrationRecover(stateDir);e!=nil{return errors.New("server migration recovery failed")}
 s,e:=load(stateDir);if e!=nil{return e}
 cloud,ce:=newCloud(stateDir,cloudHTTP(publicRootPool()));if ce!=nil{log.Print("Cloud binding unavailable; local tasks remain active")}else{cloud.restore()}
 spool,se:=startSpool(stateDir);if se!=nil{log.Print("Private sync spool unavailable; local tasks remain active")}else{defer spool.Close()}
 var runner,autoRunner *syncRunner
 if cloud!=nil{
  content,err:=startContent(cloud);if err!=nil{log.Print("Device content listener unavailable")}else{defer content.Close()}
  images,err:=startImages(cloud);if err!=nil{log.Print("Image listener unavailable")}else{defer images.Close()}
  companions,err:=startCompanions(cloud);if err!=nil{log.Print("Companion listener unavailable")}else{defer companions.Close()}
  candidate:=&syncRunner{dir:stateDir,cloud:cloud}
  listener,err:=candidate.start();if err!=nil{log.Print("Sync runner unavailable")}else{runner=candidate;defer listener.Close()}
  q,err:=openAutoQueue(stateDir);if err!=nil{log.Print("Automatic sync queue unavailable")}else{
   sl,err:=q.start();if err!=nil{log.Print("Automatic spool unavailable")}else{
    defer sl.Close();candidate:=&syncRunner{dir:stateDir,cloud:cloud,auto:q}
    al,err:=candidate.start();if err!=nil{log.Print("Automatic upload runner unavailable")}else{autoRunner=candidate;defer al.Close()}
   }
  }
 }
 sig:=make(chan os.Signal,1);signal.Notify(sig,syscall.SIGTERM,syscall.SIGINT);defer signal.Stop(sig)
 go func(){<-sig;l.Close()}()
 for{
  c,e:=l.AcceptUnix();if e!=nil{return e}
  // Deliberately serial and deadline-bounded. No goroutine per request.
  c.SetDeadline(time.Now().Add(2*time.Second))
  uid,e:=peer(c);if e==nil&&(uid==0||uid==1000){
   var r request
   if e=readFrame(c,&r);e==nil{
    if strings.HasPrefix(r.Op,"pair_"){
     reply:=response{Version:version,UID:os.Getuid(),PID:os.Getpid()}
     if cloud==nil{reply.Error="cloud binding unavailable"}else{v,err:=cloud.command(r,uid);if err!=nil{reply.Error=err.Error()}else{reply.OK=true;reply.Pair=&v}}
     _=json.NewEncoder(c).Encode(reply)
    }else if strings.HasPrefix(r.Op,"sync_"){
     reply:=response{Version:version,UID:os.Getuid(),PID:os.Getpid()}
     selected:=runner;if strings.HasPrefix(r.Op,"sync_auto_"){selected=autoRunner}
     if selected==nil{reply.Error="sync unavailable"}else{v,err:=selected.command(r,uid);if err!=nil{reply.Error=err.Error()}else{v.Name="";v.Created="";reply.OK=true;reply.Sync=&v}}
     _=json.NewEncoder(c).Encode(reply)
    }else{_ = json.NewEncoder(c).Encode(handle(&s,stateDir,r,uid))}
   }
  }
  c.Close()
 }
}
func supervise(module string)error{
 if os.Getuid()!=0{return errors.New("supervisor must be root")}
 if module!="/data/adb/modules/sogoupromise_agent_poc"{return errors.New("unexpected module location")}
 // Keep the thread that creates the worker alive for Linux Pdeathsig.
 runtime.LockOSThread()
 defer runtime.UnlockOSThread()
 parent,e:=os.Lstat("/data/local");if e!=nil||!parent.IsDir()||parent.Mode().Perm()&0022!=0{return errors.New("unsafe /data/local")}
 pstat,ok:=parent.Sys().(*syscall.Stat_t);if !ok||pstat.Uid!=0{return errors.New("unexpected /data/local owner")}
 if e:=os.Mkdir(stateDir,0700);e!=nil&&!os.IsExist(e){return e}
 st,e:=os.Lstat(stateDir);if e!=nil||!st.IsDir()||st.Mode()&os.ModeSymlink!=0{return errors.New("unsafe state path")}
 stat,ok:=st.Sys().(*syscall.Stat_t);if !ok||(stat.Uid!=0&&stat.Uid!=workerUID){return errors.New("unexpected state owner")}
 if e=os.Chown(stateDir,workerUID,workerUID);e!=nil{return e};if e=os.Chmod(stateDir,0700);e!=nil{return e}
 lock,e:=os.OpenFile(filepath.Join(module,"supervisor.lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return e};defer lock.Close()
 if e=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return errors.New("supervisor already running")}
 sig:=make(chan os.Signal,1);signal.Notify(sig,syscall.SIGTERM,syscall.SIGINT);defer signal.Stop(sig)
 delay:=time.Second;failures:=0
 // The unprivileged child cannot traverse /data/adb. Install a root-owned
 // executable under a checked, non-writable parent, then exec after dropping UID.
 src,e:=os.Open(filepath.Join(module,"bin/sogoupromise-agent"));if e!=nil{return e};defer src.Close()
 tmp,e:=os.CreateTemp("/data/local",".sogoupromise-agent-bin-");if e!=nil{return e}
 defer os.Remove(tmp.Name());defer tmp.Close()
 if _,e=io.Copy(tmp,src);e!=nil{return e};if e=tmp.Chmod(0755);e!=nil{return e}
 if e=tmp.Sync();e!=nil{return e};if e=tmp.Close();e!=nil{return e}
 if e=os.Rename(tmp.Name(),workerBinary);e!=nil{return e}
 exe:=workerBinary
 for {
  for _,name:=range []string{"disable","remove"}{if _,e=os.Stat(filepath.Join(module,name));e==nil{return nil}else if !os.IsNotExist(e){return e}}
  start:=time.Now()
  cmd:=exec.Command(exe,"serve")
  cmd.SysProcAttr=&syscall.SysProcAttr{Credential:&syscall.Credential{Uid:workerUID,Gid:workerUID,Groups:[]uint32{3003}},Pdeathsig:syscall.SIGTERM}
  // Inherit lower CPU scheduling priority from Magisk service.sh.
  cmd.Stdout=os.Stdout;cmd.Stderr=os.Stderr
  if e=cmd.Start();e!=nil{return e}
  done:=make(chan error,1);go func(){done<-cmd.Wait()}()
  select{
  case <-sig:
   _=cmd.Process.Signal(syscall.SIGTERM)
   select{case <-done:case <-time.After(3*time.Second):_=cmd.Process.Kill();<-done};return nil
  case err:=<-done:log.Printf("worker exited: %v",err)
  }
  if time.Since(start)>=60*time.Second{delay=time.Second;failures=0}else{failures++}
  if failures>=8{return errors.New("crash-loop limit reached; inspect and reboot")}
  select{case <-sig:return nil;case <-time.After(delay):}
  if delay<30*time.Second{delay*=2;if delay>30*time.Second{delay=30*time.Second}}
 }
}
func client(r request)error{
 c,e:=net.DialTimeout("unix",socket,2*time.Second);if e!=nil{return e};defer c.Close()
 c.SetDeadline(time.Now().Add(3*time.Second))
 uid,e:=peer(c.(*net.UnixConn));if e!=nil||uid!=workerUID{return errors.New("unexpected agent peer")}
 if e=json.NewEncoder(c).Encode(r);e!=nil{return e}
 b,e:=io.ReadAll(io.LimitReader(c,65537));if e!=nil{return e}
 if len(b)>65536{return errors.New("response too large")}
 var v response;if e=json.Unmarshal(b,&v);e!=nil{return e}
 fmt.Println(string(b));if !v.OK{return errors.New(v.Error)};return nil
}
func main(){
 if len(os.Args)<2{log.Fatal("usage: serve|supervise|status|test_enqueue|test_remove|test_config")}
 var e error
 switch os.Args[1]{
 case "serve":e=serve()
 case "supervise":if len(os.Args)!=3{log.Fatal("module path required")};e=supervise(os.Args[2])
 case "status","pair_status","sync_status","sync_auto_status","sync_auto_enable","sync_auto_disable":e=client(request{Op:os.Args[1]})
 case "sync_auto_record":if len(os.Args)!=3{log.Fatal("record ID required")};e=client(request{Op:os.Args[1],ID:os.Args[2]})
 case "sync_arm":if len(os.Args)!=3{log.Fatal("record ID required")};e=client(request{Op:"sync_arm",ID:os.Args[2]})
 case "test_enqueue","test_remove":
  if len(os.Args)!=3{log.Fatal("test ID required")};e=client(request{Op:os.Args[1],ID:os.Args[2]})
 case "test_config":
  if len(os.Args)!=4{log.Fatal("engine and revision required")};rev,err:=strconv.ParseUint(os.Args[3],10,64);if err!=nil{log.Fatal(err)};e=client(request{Op:"test_config",Engine:os.Args[2],Revision:rev})
 default:e=errors.New("unknown command")
 }
 if e!=nil{log.Fatal(e)}
}
