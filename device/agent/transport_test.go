package main

import (
 "context"
 "io"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestTransportEndToEnd(t *testing.T){
 if e:=transportSelftest(io.Discard);e!=nil{t.Fatal(e)}
}
func TestTransportRejectChangedSource(t *testing.T){
 root:=temp(t);r:=testRow(root);write(t,r.Playback);write(t,r.Wave)
 s:=fresh();three(t,s,[]row{r},root,map[string]observation{},time.Now())
 ts,c,e:=fixtureHTTPS(newFixtureServer());if e!=nil{t.Fatal(e)};defer ts.Close();defer c.close()
 if e=os.WriteFile(r.Playback,[]byte("changed content after observation"),0600);e!=nil{t.Fatal(e)}
 if e=transferOne(context.Background(),c,s,root,func()bool{return true},func(*state)error{return nil});e!=errSourceChanged{t.Fatalf("changed source result: %v",e)}
 if len(plan(s))!=0{t.Fatal("changed source still eligible")}
}
func TestTransportGuardUsesFDs(t *testing.T){
 root:=temp(t);name:=filepath.Join(root,"recording.mp3");write(t,name)
 proc:=temp(t);p:=filepath.Join(proc,"100");if e:=os.MkdirAll(filepath.Join(p,"fd"),0700);e!=nil{t.Fatal(e)}
 if e:=os.MkdirAll(filepath.Join(p,"fdinfo"),0700);e!=nil{t.Fatal(e)}
 if e:=os.Symlink(name,filepath.Join(p,"fd","3"));e!=nil{t.Fatal(e)}
 info:=filepath.Join(p,"fdinfo","3")
 fi,e:=os.Stat(root);if e!=nil{t.Fatal(e)}
 guard:=recordingGuard(proc,root,fi)
 if e=os.WriteFile(info,[]byte("flags:\t0100001\n"),0600);e!=nil{t.Fatal(e)}
 if guard(){t.Fatal("writer permitted")}
 if e=os.WriteFile(info,[]byte("flags:\t0100000\n"),0600);e!=nil{t.Fatal(e)}
 if !guard(){t.Fatal("read-only handle blocked")}
 if e=os.WriteFile(info,[]byte("flags:\tunknown\n"),0600);e!=nil{t.Fatal(e)}
 if guard(){t.Fatal("unavailable writer flags accepted")}
}
func TestTransportInputValidation(t *testing.T){
 for _,u:=range []string{"http://127.0.0.1","https://a.test/?q=1","https://a.test/path","https://foo:bar@a.test","https://a.test/#fragment"}{
  if _,e:=newUploadClient(u,fixtureToken,nil);e==nil{t.Fatalf("accepted %s",u)}
 }
 if _,e:=newUploadClient("https://a.test",strings.Repeat("x",23),nil);e==nil{t.Fatal("accepted short token")}
 for i:=0;i<20;i++{d,retry:=retryDelay(i,requestFailure{503,true});if !retry||d<2*time.Second||d>128*time.Second{t.Fatal("unbounded retry")}}
}

func TestAutomaticRetrySchedule(t *testing.T){
 q:=&transferSchedule{};now:=time.Now();calls:=0
 failure:=func()error{calls++;return requestFailure{503,true}}
 if tried,_:=q.tick(now,failure);!tried{t.Fatal("first attempt skipped")}
 if tried,_:=q.tick(now.Add(time.Second),failure);tried||calls!=1{t.Fatal("early retry")}
 if tried,_:=q.tick(now.Add(2*time.Second),failure);!tried||calls!=2{t.Fatal("retry did not run")}
 if tried,_:=q.tick(now.Add(5*time.Second),failure);tried{t.Fatal("exponential backoff ignored")}
 if tried,e:=q.tick(now.Add(6*time.Second),func()error{return nil});!tried||e!=nil||q.failures!=0{t.Fatal("retry recovery failed")}
 if tried,_:=q.tick(now.Add(7*time.Second),func()error{return requestFailure{401,false}});!tried||!q.blocked{t.Fatal("auth not blocked")}
 if tried,_:=q.tick(now.Add(time.Hour),failure);tried{t.Fatal("auth failure retried")}
}

func TestServerStoragePressureRetry(t *testing.T){
 for i:=0;i<20;i++{d,retry:=retryDelay(i,requestFailure{507,true});if !retry||d!=30*time.Second{t.Fatal("storage pressure retry must remain bounded and recoverable")}}
 q:=&transferSchedule{};now:=time.Now()
 if tried,e:=q.tick(now,func()error{return requestFailure{507,true}});!tried||e==nil||q.blocked{t.Fatal("storage pressure blocked uploads permanently")}
 if tried,_:=q.tick(now.Add(29*time.Second),func()error{return nil});tried{t.Fatal("premature storage retry")}
 if tried,e:=q.tick(now.Add(30*time.Second),func()error{return nil});!tried||e!=nil||q.failures!=0{t.Fatal("storage recovery failed")}
}
