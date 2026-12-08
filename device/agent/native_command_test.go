package main

import (
 "bytes"
 "context"
 "errors"
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
)

func commandFixture(action string,data []byte)(managedDisk,nativeCommand){
 b:=managedDisk{Version:1,Origin:"https://example.invalid",Device:strings.Repeat("a",32),Generation:strings.Repeat("b",32),Token:strings.Repeat("c",64)}
 r:=strings.Repeat("d",64)
 c:=nativeCommand{
  Operation:nativeOperation{Device:b.Device,Record:r,Request:strings.Repeat("e",32),Action:action,Actor:"admin",State:"pending",Revision:1},
  Record:nativeRecord{agentLibraryRecord:agentLibraryRecord{Device:b.Device,Record:r,Revision:2,Type:7,Created:"sample",Local:"present",CloudState:"complete"},Name:"sample",Assets:[]nativeAsset{{Format:"mp3",Size:int64(len(data)),SHA:digest(data),Offset:int64(len(data)),Verified:true,RemoteVerified:true}}},
 }
 if action=="rename"{c.Operation.Name="新名称";c.Record.Name=c.Operation.Name}
 return b,c
}
type fakeNativeTransport struct{
 command nativeCommand
 ackCalls int
 loseAck bool
 preflightCalls int
}
func(f *fakeNativeTransport)preflight(_ context.Context,d,r string)(nativeCommand,error){
 f.preflightCalls++
 if d!=f.command.Operation.Device||r!=f.command.Operation.Request{return nativeCommand{},errors.New("incorrect identity")}
 return f.command,nil
}
func(f *fakeNativeTransport)acknowledgeNative(_ context.Context,a nativeAck)(nativeOperation,error){
 f.ackCalls++
 if a.Device!=f.command.Operation.Device||a.Request!=f.command.Operation.Request||a.State!="applied"{return nativeOperation{},errors.New("incorrect ack")}
 f.command.Operation.State="applied";f.command.Record.Revision++
 if f.loseAck{return nativeOperation{},errors.New("lost ack")}
 return f.command.Operation,nil
}
type fakeNativeAdapter struct{
 observed nativeProbe
 calls int
 crash bool
}
func(f *fakeNativeAdapter)probe(_ context.Context,_ nativeCommand)(nativeProbe,error){return f.observed,nil}
func(f *fakeNativeAdapter)apply(_ context.Context,_ nativeCommand,guard func()bool)error{
 if !guard(){return errRecordingBusy}
 f.calls++
 f.observed=nativeAfter
 if f.crash{return errors.New("simulated interruption after local commit")}
 return nil
}
func TestNativeCommandJournalRecovery(t *testing.T){
 b,c:=commandFixture("rename",[]byte("recording"))
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)};req:=c.Operation.Request
 transport:=&fakeNativeTransport{command:c,loseAck:true}
 adapter:=&fakeNativeAdapter{observed:nativeBefore,crash:true}
 guard:=func()bool{return true}
 run:=func()(bool,error){return executeNativeCommand(context.Background(),dir,b,req,transport,adapter,guard)}
 if done,e:=executeNativeCommand(context.Background(),dir,b,req,transport,nil,guard);done||!errors.Is(e,errNativeDisabled){t.Fatal("nil native adapter was enabled",e)}
 if done,e:=executeNativeCommand(context.Background(),dir,b,req,transport,adapter,func()bool{return false});done||!errors.Is(e,errRecordingBusy)||transport.preflightCalls!=0{t.Fatal("busy native operation",e)}
 if done,e:=run();done||e==nil||adapter.calls!=1||transport.ackCalls!=0{t.Fatal("interruption not preserved",e)}
 path,e:=journalPath(dir,req);if e!=nil{t.Fatal(e)}
 j,e:=readNativeJournal(path,b,req);if e!=nil||j.Phase!="applying"{t.Fatal("intent not durable",e)}
 // Restart after local effect, before acknowledgement. Re-probe only.
 if done,e:=run();done||e==nil||adapter.calls!=1||transport.ackCalls!=1{t.Fatal("local operation repeated or lost ack not detected",e)}
 j,e=readNativeJournal(path,b,req);if e!=nil||j.Phase!="applied"{t.Fatal("applied checkpoint missing",e)}
 if done,e:=run();!done||e!=nil||adapter.calls!=1||transport.ackCalls!=1{t.Fatal("lost server ack not recovered",e)}
 j,e=readNativeJournal(path,b,req);if e!=nil||j.Phase!="acknowledged"{t.Fatal("ack checkpoint missing",e)}
 b.Generation=strings.Repeat("f",32)
 if _,e=readNativeJournal(path,b,req);e==nil{t.Fatal("cross binding journal accepted")}
}
func TestNativeCommandAmbiguousAndChanged(t *testing.T){
 b,c:=commandFixture("delete_both",[]byte("recording"))
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 tr:=&fakeNativeTransport{command:c}
 ad:=&fakeNativeAdapter{observed:nativeUncertain}
 run:=func()(bool,error){return executeNativeCommand(context.Background(),dir,b,c.Operation.Request,tr,ad,func()bool{return true})}
 if done,e:=run();done||!errors.Is(e,errNativeUncertain)||ad.calls!=0||tr.ackCalls!=0{t.Fatal("ambiguous deletion acknowledged",e)}
 tr.command.Record.Assets=append([]nativeAsset(nil),c.Record.Assets...)
 tr.command.Record.Assets[0].SHA=strings.Repeat("9",64)
 ad.observed=nativeBefore
 if done,e:=run();done||e==nil||ad.calls!=0||tr.ackCalls!=0{t.Fatal("changed manifest executed",e)}
 _,local:=commandFixture("delete_local",[]byte("recording"))
 local.Record.Assets[0].RemoteVerified=false
 if e:=local.validate(b,local.Operation.Request);e==nil{t.Fatal("local-only delete accepted unverified remote")}
 _,pair:=commandFixture("restore_local",[]byte("recording"))
 pair.Record.Type=1
 if e:=pair.validate(b,pair.Operation.Request);e==nil{t.Fatal("missing WAV accepted")}
}
type fakeRestoreSource struct{data []byte; starts []int64; corrupt bool}
func(f *fakeRestoreSource)restoreRange(_ context.Context,_ nativeCommand,_ nativeAsset,start,end int64)([]byte,error){
 f.starts=append(f.starts,start)
 data:=append([]byte(nil),f.data[start:end+1]...)
 if f.corrupt{data[0]^=1}
 return data,nil
}
func TestRestoreStagingResumeAndDigest(t *testing.T){
 data:=bytes.Repeat([]byte("SogouPromise"),chunkSize/8)
 b,c:=commandFixture("restore_local",data);a:=c.Record.Assets[0]
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)};if !stagingSpace(dir,a.Size){t.Skip("not enough test disk space")}
 src:=&fakeRestoreSource{data:data}
 guard:=func()bool{return true}
 step:=func()(string,bool,error){return stageRestoreAsset(context.Background(),dir,b,c,a,src,guard)}
 path,done,e:=step();if e!=nil||done||path==""{t.Fatal("first chunk",e)}
 fi,e:=os.Stat(path);if e!=nil||fi.Size()!=chunkSize{t.Fatal("durable chunk missing",e)}
 // Another invocation reads the durable partial file rather than restarting.
 path,done,e=step();if e!=nil||!done||len(src.starts)!=2||src.starts[1]!=chunkSize{t.Fatal("restore resume",e)}
 got,e:=os.ReadFile(path);if e!=nil||!bytes.Equal(got,data){t.Fatal("wrong staged data",e)}
 if _,done,e=step();e!=nil||!done||len(src.starts)!=2{t.Fatal("verified staging fetched twice",e)}
 if _,done,e=stageRestoreAsset(context.Background(),dir,b,c,a,src,func()bool{return false});done||!errors.Is(e,errRecordingBusy){t.Fatal("busy restore permitted",e)}
 // A corrupted completed file is never accepted merely because length matches.
 got[0]^=1
 if e=os.WriteFile(path,got,0600);e!=nil{t.Fatal(e)}
 if _,done,e=step();done||e==nil{t.Fatal("digest mismatch accepted")}
 fi,e=os.Stat(path);if e!=nil||fi.Size()!=0{t.Fatal("bad staging not reset",e)}
}
func TestRestoreHTTPRangeValidation(t *testing.T){
 data:=[]byte("abcdef")
 b,c:=commandFixture("restore_local",data);a:=c.Record.Assets[0]
 bad:=false
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+b.Token||r.Header.Get("Range")!="bytes=1-3"||r.URL.Query().Get("device_id")!=b.Device||r.URL.Query().Get("record_id")!=c.Operation.Record||r.URL.Query().Get("format")!="mp3"{t.Error("bad scoped request")}
  w.Header().Set("Content-Range",fmt.Sprintf("bytes 1-3/%d",len(data)))
  w.Header().Set("Content-Length","3")
  sha:=a.SHA;if bad{sha=strings.Repeat("0",64)}
  w.Header().Set("X-Content-SHA256",sha)
  w.WriteHeader(206);w.Write(data[1:4])
 }));defer srv.Close()
 client:=&uploadClient{srv.URL,b.Token,srv.Client()}
 got,e:=client.restoreRange(context.Background(),c,a,1,3);if e!=nil||string(got)!="bcd"{t.Fatal("range failed",e)}
 bad=true
 if _,e=client.restoreRange(context.Background(),c,a,1,3);e==nil{t.Fatal("incorrect digest header accepted")}
}
