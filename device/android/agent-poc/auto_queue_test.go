package main

import (
 "bufio"
 "encoding/json"
 "net"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestAutoQueueAuthorizationDurabilityAndIsolation(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 audio:=[]byte(strings.Repeat("wave",100));txt:=[]byte("本地文字")
 offer:=func(id string)spoolOffer{return spoolOffer{id,strings.Repeat("a",64),"local",int64(len(audio)),digest(audio),int64(len(txt)),digest(txt),"",0,""}}
 a,b:=offer("100"),offer("101")
 s:=state{Config:config{Schema:1,Revision:1,Engine:"local"},Recordings:[]recordingTask{{a.ID,a.Fingerprint,"local","local_done"},{b.ID,b.Fingerprint,"local","local_done"}}}
 if e:=persist(dir,s);e!=nil{t.Fatal(e)}
 binding:=cloudDisk{Schema:1,Device:strings.Repeat("b",32),Origin:"https://example.com",Token:strings.Repeat("c",64)}
 if e:=atomicJSON(filepath.Join(dir,"cloud-binding.json"),binding);e!=nil{t.Fatal(e)}
 q,e:=openAutoQueue(dir);if e!=nil{t.Fatal(e)}
 legacy:=filepath.Join(dir,"sync-spool-v19","ready")
 if e=os.MkdirAll(legacy,0700);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(legacy,"audio.wav"),[]byte("legacy"),0600);e!=nil{t.Fatal(e)}
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:filepath.Join(dir,"test.sock"),Net:"unix"});if e!=nil{t.Fatal(e)};defer l.Close()
 exchange:=func(v spoolOffer,interrupt bool)spoolAck{
  t.Helper()
  done:=make(chan struct{})
  go func(){defer close(done);c,e:=l.AcceptUnix();if e==nil{defer c.Close();receiveSpoolMode(c,dir,q.root,q)}}()
  c,e:=net.DialUnix("unix",nil,l.Addr().(*net.UnixAddr));if e!=nil{t.Fatal(e)}
  defer func(){c.Close();<-done}();c.SetDeadline(time.Now().Add(10*time.Second))
  if e=json.NewEncoder(c).Encode(v);e!=nil{t.Fatal(e)}
  r:=bufio.NewReader(c);get:=func()spoolAck{var ack spoolAck;line,e:=r.ReadBytes('\n');if e!=nil{t.Fatal(e)};if e=json.Unmarshal(line,&ack);e!=nil{t.Fatal(e)};return ack}
  first:=get();if first.Phase!="send"{return first}
  if interrupt{_,_=c.Write(audio[:10]);return first}
  if _,e=c.Write(audio);e!=nil{t.Fatal(e)}
  if _,e=c.Write(txt);e!=nil{t.Fatal(e)}
  if _,e=c.Write([]byte{1});e!=nil{t.Fatal(e)}
  return get()
 }
 if ack:=exchange(a,false);ack.OK{t.Fatal("auto enabled by default")}
 if e=q.setEnabled(1000,true);e==nil{t.Fatal("non-root enabled automatic sync")}
 if e=q.setEnabled(0,true);e!=nil{t.Fatal(e)}
 aa:=exchange(a,false);if !aa.OK||aa.Phase!="staged"{t.Fatal(aa)}
 exchange(b,true)
 mb,e:=spoolIdentity(dir,b);if e!=nil{t.Fatal(e)}
 if _,e=os.Stat(q.recordDir(mb.Record));!os.IsNotExist(e){t.Fatal("partial record published")}
 bb:=exchange(b,false);if !bb.OK||bb.Phase!="staged"||bb.Record==aa.Record{t.Fatal(bb)}
 if again:=exchange(a,false);again!=aa{t.Fatal("duplicate staging",again)}
 q,e=openAutoQueue(dir);if e!=nil{t.Fatal(e)}
 for _,id:=range []string{aa.Record,bb.Record}{if _,e=q.ready(id);e!=nil{t.Fatal(e)}}
 if e=q.reclaim(aa.Record);e==nil{t.Fatal("pending audio reclaimed")}
 p,e:=q.progress(aa.Record);if e!=nil{t.Fatal(e)}
 p.Phase="done";p.Receipt=strings.Repeat("d",64)
 if e=q.saveProgress(p);e!=nil{t.Fatal(e)}
 if e=q.reclaim(aa.Record);e!=nil{t.Fatal(e)}
 if ack:=exchange(a,false);!ack.OK||ack.Phase!="done"{t.Fatal("completed recording restaged",ack)}
 if _,e=os.Stat(filepath.Join(q.recordDir(bb.Record),"audio.wav"));e!=nil{t.Fatal("other audio removed",e)}
 if raw,e:=os.ReadFile(filepath.Join(legacy,"audio.wav"));e!=nil||string(raw)!="legacy"{t.Fatal("legacy changed",e)}
 if e=q.setEnabled(0,false);e!=nil{t.Fatal(e)}
 if _,e=q.ready(bb.Record);e==nil{t.Fatal("disabled queue allowed")}
 if e=q.setEnabled(0,true);e!=nil{t.Fatal(e)}
 binding.Token=strings.Repeat("e",64);if e=atomicJSON(filepath.Join(dir,"cloud-binding.json"),binding);e!=nil{t.Fatal(e)}
 if _,e=q.ready(bb.Record);e==nil{t.Fatal("old binding reused")}
 if e=q.setEnabled(0,true);e==nil{t.Fatal("old queue reauthorized silently")}
}

func TestAutoQueueQuotaAndReclaim(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 q,e:=openAutoQueue(dir);if e!=nil{t.Fatal(e)}
 var first string
 for i,id:=range []string{"1","2","3","4"}{
  v:=spoolOffer{id,strings.Repeat("a",64),"local",spoolLimit,strings.Repeat("b",64),0,digest(nil),"",0,""}
  rec:=digest([]byte("android-record-v1\n"+v.ID+"\n"+v.Fingerprint))
  m:=spoolManifest{1,v,strings.Repeat("c",32),strings.Repeat("d",64),rec}
  if e=os.Mkdir(q.recordDir(rec),0700);e!=nil{t.Fatal(e)}
  if e=atomicJSON(filepath.Join(q.recordDir(rec),"manifest.json"),m);e!=nil{t.Fatal(e)}
  if i==0{first=rec}
 }
 next:=spoolOffer{"5",strings.Repeat("a",64),"local",100,strings.Repeat("b",64),0,digest(nil),"",0,""}
 if e=q.admit(next);e==nil{t.Fatal("queue byte limit ignored")}
 p,e:=q.progress(first);if e!=nil{t.Fatal(e)}
 p.Phase="done";p.Receipt=strings.Repeat("e",64)
 if e=q.saveProgress(p);e!=nil{t.Fatal(e)}
 if e=q.admit(next);e!=nil{t.Fatal("completed staging budget not released",e)}
}
