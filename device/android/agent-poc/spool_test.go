package main
import(
 "bufio"
 "encoding/json"
 "net"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)
func TestPrivateSpoolInterruptedAndVerified(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 root:=filepath.Join(dir,"spool");if e:=os.Mkdir(root,0700);e!=nil{t.Fatal(e)}
 audio:=[]byte(strings.Repeat("wave",100000));text:=[]byte("本地测试")
 offer:=spoolOffer{"1797309392",strings.Repeat("a",64),"local",int64(len(audio)),digest(audio),int64(len(text)),digest(text),"",0,""}
 s:=state{Config:config{Schema:1,Revision:1,Engine:"local"},Recordings:[]recordingTask{{offer.ID,offer.Fingerprint,"local","local_done"}}}
 if e:=persist(dir,s);e!=nil{t.Fatal(e)}
 b:=cloudDisk{Schema:1,Device:strings.Repeat("b",32),Origin:"https://example.com",Token:strings.Repeat("c",64)}
 if e:=atomicJSON(filepath.Join(dir,"cloud-binding.json"),b);e!=nil{t.Fatal(e)}
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:filepath.Join(dir,"s"),Net:"unix"});if e!=nil{t.Fatal(e)};defer l.Close()
 exchange:=func(v spoolOffer,mode string)spoolAck{
  t.Helper();done:=make(chan struct{})
  go func(){defer close(done);c,e:=l.AcceptUnix();if e==nil{defer c.Close();receiveSpool(c,dir,root)}}()
  c,e:=net.DialUnix("unix",nil,l.Addr().(*net.UnixAddr));if e!=nil{t.Fatal(e)}
  defer func(){c.Close();<-done}();c.SetDeadline(time.Now().Add(10*time.Second))
  if e=json.NewEncoder(c).Encode(v);e!=nil{t.Fatal(e)}
  r:=bufio.NewReader(c);get:=func()spoolAck{var a spoolAck;line,e:=r.ReadBytes('\n');if e!=nil{t.Fatal(e)};if e=json.Unmarshal(line,&a);e!=nil{t.Fatal(e)};return a}
  first:=get();if first.Phase!="send"{return first}
  if mode=="interrupt"{_,_=c.Write(audio[:100]);return first}
  data:=audio;if mode=="corrupt"{data=append([]byte(nil),audio...);data[0]^=1}
  if _,e=c.Write(data);e!=nil{t.Fatal(e)}
  if mode=="corrupt"{return get()}
  if _,e=c.Write(text);e!=nil{t.Fatal(e)}
  if _,e=c.Write([]byte{1});e!=nil{t.Fatal(e)}
  return get()
 }
 bad:=offer;bad.Fingerprint=strings.Repeat("e",64)
 if a:=exchange(bad,"");a.OK{t.Fatal("invalid task accepted")}
 exchange(offer,"interrupt")
 if _,e=os.Stat(filepath.Join(root,"ready"));!os.IsNotExist(e){t.Fatal("partial publication")}
 if a:=exchange(offer,"corrupt");a.OK{t.Fatal("corrupt audio accepted")}
 a:=exchange(offer,"ok");if !a.OK||a.Phase!="staged"{t.Fatal(a)}
 var manifest spoolManifest
 if e=readPrivate(filepath.Join(root,"ready","manifest.json"),&manifest);e!=nil||manifest.Offer!=offer||manifest.Record!=a.Record{t.Fatal(manifest,e)}
 if !verifySpoolFile(filepath.Join(root,"ready","audio.wav"),offer.Size,offer.SHA)||!verifySpoolFile(filepath.Join(root,"ready","transcript.txt"),offer.TextSize,offer.TextSHA){t.Fatal("spool integrity")}
 if next:=exchange(offer,"");next!=a{t.Fatal("retry changed receipt")}
 b.Token=strings.Repeat("d",64);if e=atomicJSON(filepath.Join(dir,"cloud-binding.json"),b);e!=nil{t.Fatal(e)}
 if a:=exchange(offer,"");a.OK{t.Fatal("old binding spool reused")}
}
