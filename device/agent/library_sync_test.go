package main

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestLibraryObserverConservativePresence(t *testing.T){
 // Match the production worker, which resolves the recording root first.
 // macOS TMPDIR commonly sits behind /var -> /private/var.
 root:=temp(t)
 p:=filepath.Join(root,"test.mp3");w:=filepath.Join(root,"test.wav")
 if e:=os.WriteFile(p,[]byte("mp3"),0600);e!=nil{t.Fatal(e)}
 if e:=os.WriteFile(w,[]byte("wav"),0600);e!=nil{t.Fatal(e)}
 makeAsset:=func(path string)*asset{fi,e:=os.Stat(path);if e!=nil{t.Fatal(e)};return &asset{Path:path,Size:fi.Size(),Modified:fi.ModTime().UnixNano(),Present:true,Status:"stable_candidate"}}
 r:=&record{ID:strings.Repeat("a",64),OEMID:1,Type:1,Created:"sample",Indexed:true,MP3:makeAsset(p),WAV:makeAsset(w)}
 current:=*r
 if got:=observeLocalRecord(r,&current,root);got!="present"{t.Fatal(got)}
 current.Note="shared_path"
 if got:=observeLocalRecord(r,&current,root);got!="unknown"{t.Fatal(got)}
 if e:=os.Remove(p);e!=nil{t.Fatal(e)}
 if got:=observeLocalRecord(r,nil,root);got!="unknown"{t.Fatal("partial pair was considered absent",got)}
 if e:=os.Remove(w);e!=nil{t.Fatal(e)}
 if got:=observeLocalRecord(r,nil,root);got!="absent"{t.Fatal(got)}
 // A symlinked parent must remain unknown: do not weaken the production guard.
 alias:=filepath.Join(root,"alias")
 if e:=os.Symlink(root,alias);e!=nil{t.Fatal(e)}
 unsafe:=*r;mp3,wav:=*r.MP3,*r.WAV
 mp3.Path=filepath.Join(alias,"test.mp3");wav.Path=filepath.Join(alias,"test.wav")
 unsafe.MP3,unsafe.WAV=&mp3,&wav
 if got:=observeLocalRecord(&unsafe,nil,root);got!="unknown"{t.Fatal("symlinked parent treated as absence",got)}
 current.Note="no_mapped_audio";current.MP3=nil;current.WAV=nil
 if got:=observeLocalRecord(r,&current,root);got!="unknown"{t.Fatal("indexed row without audio was considered absent",got)}
 s:=&librarySyncState{}
 now:=time.Now()
 if s.confirmedLocal(r.ID,"absent",now)!=""||s.confirmedLocal(r.ID,"absent",now.Add(5*time.Second))!=""||s.confirmedLocal(r.ID,"absent",now.Add(6*time.Second))!="absent"{t.Fatal("absence confirmation failed")}
 if s.confirmedLocal(r.ID,"unknown",now.Add(7*time.Second))!="unknown"||s.confirmedLocal(r.ID,"absent",now.Add(8*time.Second))!=""{t.Fatal("absence evidence not reset")}
 r.MP3.Path=filepath.Join(root,"missing-parent","test.mp3")
 if got:=observeLocalRecord(r,nil,root);got!="unknown"{t.Fatal("missing parent treated as absence",got)}
}

func TestLibraryObserverAuthenticatedStatusAndTombstone(t *testing.T){
 root:=temp(t);path:=filepath.Join(root,"queue.json")
 p:=filepath.Join(root,"record.mp3")
 if e:=os.WriteFile(p,[]byte("sample"),0600);e!=nil{t.Fatal(e)}
 fi,e:=os.Stat(p);if e!=nil{t.Fatal(e)}
 dev,id:=strings.Repeat("a",32),strings.Repeat("b",64)
 b:=managedDisk{Version:1,Device:dev,Origin:"https://rec.example.invalid",Generation:strings.Repeat("c",32),Token:strings.Repeat("d",64)}
 rec:=&record{ID:id,OEMID:2,Type:7,Created:"sample",Indexed:true,MP3:&asset{Path:p,Size:fi.Size(),Modified:fi.ModTime().UnixNano(),Present:true,Status:"stable_candidate"}}
 d:=&liveDisk{1,b.Origin,b.Generation,time.Now().UnixNano(),map[int64]bool{},map[string]bool{},false,state{schema,dev,map[string]*record{id:rec}},true}
 if e=liveSave(path,d);e!=nil{t.Fatal(e)}
 seen:=&state{schema,dev,map[string]*record{id:rec}}
 remote:=agentLibraryRecord{Device:dev,Record:id,Revision:1,Type:7,Created:"sample",Local:"unknown",CloudState:"uploading"}
 statusCalls,reports,gets:=0,0,0
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+b.Token{t.Error("missing auth");w.WriteHeader(401);return}
  w.Header().Set("Content-Type","application/json")
  switch r.URL.Path{
  case "/v3/device/library/status":
   statusCalls++
   var req agentLibraryStatus
   if json.NewDecoder(r.Body).Decode(&req)!=nil||req.Device!=dev||req.Protocol!=1||req.Capabilities==nil||len(req.Capabilities)!=0||req.Used<0||req.Used>100{t.Error("unsafe capability or status");w.WriteHeader(400);return}
   json.NewEncoder(w).Encode(map[string]any{"device_id":dev,"protocol":1})
  case "/v3/device/library/record":
   gets++
   if r.URL.Query().Get("device_id")!=dev||r.URL.Query().Get("record_id")!=id{t.Error("incorrect record scope");w.WriteHeader(400);return}
   json.NewEncoder(w).Encode(remote)
  case "/v3/device/library/report":
   reports++
   var req agentLibraryReport
   if json.NewDecoder(r.Body).Decode(&req)!=nil||req.Device!=dev||req.Record!=id||req.Revision!=remote.Revision||req.Local!="present"{t.Error("incorrect report");w.WriteHeader(400);return}
   remote.Local=req.Local;remote.Revision++
   json.NewEncoder(w).Encode(remote)
  default:t.Error("unexpected mutation",r.URL.Path);w.WriteHeader(400)
  }
 }));defer srv.Close()
 c:=&uploadClient{srv.URL,b.Token,srv.Client()}
 syncer:=&librarySyncState{}
 now:=time.Now()
 guard:=func()bool{return true}
 if e=syncer.tick(context.Background(),c,b,d,seen,root,path,func()bool{return false},now);e!=errRecordingBusy||statusCalls!=0||gets!=0{t.Fatal("busy recorder contacted server",e)}
 if e=syncer.tick(context.Background(),c,b,d,seen,root,path,guard,now);e!=nil||reports!=1||statusCalls!=1||gets!=1{t.Fatal("status or observation failed",e)}
 remote.CloudDeleted=10;remote.CloudState="deleted"
 if e=syncer.tick(context.Background(),c,b,d,seen,root,path,guard,now.Add(6*time.Second));e!=nil{t.Fatal(e)}
 saved,e:=liveLoad(path,b)
 if e!=nil||saved.Queue.Records[id].Note!=cloudDeletedNote{t.Fatal("tombstone not durable",e)}
 if raw,e:=os.ReadFile(p);e!=nil||string(raw)!="sample"{t.Fatal("local file altered")}
 if v,changed,blocked:=liveSelect(saved,seen);changed||blocked!=0||len(v.Records)!=0{t.Fatal("deleted recording selected again")}
 // Missing the local file later is still not a pending upload or an error.
 if v,_,blocked:=liveSelect(saved,&state{schema,dev,map[string]*record{}});blocked!=0||len(v.Records)!=0{t.Fatal("tombstone lost for missing local record")}
}

func TestLibraryObserverLegacyAndWrongIdentity(t *testing.T){
 root:=temp(t);path:=filepath.Join(root,"queue.json")
 dev,id:=strings.Repeat("1",32),strings.Repeat("2",64)
 b:=managedDisk{Version:1,Device:dev,Origin:"https://example.invalid",Generation:strings.Repeat("3",32),Token:strings.Repeat("4",64)}
 rec:=&record{ID:id,OEMID:1,Type:7,Created:"sample",Indexed:true,MP3:&asset{Path:filepath.Join(root,"rec.mp3"),Size:3,Status:"stable_candidate",Present:true}}
 d:=&liveDisk{1,b.Origin,b.Generation,time.Now().UnixNano(),map[int64]bool{},map[string]bool{},false,state{schema,dev,map[string]*record{id:rec}},true}
 seen:=&state{schema,dev,map[string]*record{id:rec}}
 old:=true;calls:=0
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls++
  if old{w.WriteHeader(404);return}
  if r.URL.Path=="/v3/device/library/status"{json.NewEncoder(w).Encode(map[string]any{"device_id":dev,"protocol":1});return}
  json.NewEncoder(w).Encode(agentLibraryRecord{Device:strings.Repeat("9",32),Record:id,Revision:1,Type:7,Created:"sample",CloudDeleted:1,CloudState:"deleted"})
 }));defer srv.Close()
 c:=&uploadClient{srv.URL,b.Token,srv.Client()}
 s:=&librarySyncState{};now:=time.Now();guard:=func()bool{return true}
 if e:=s.tick(context.Background(),c,b,d,seen,root,path,guard,now);e!=nil||calls!=1{t.Fatal("legacy fixture failed",e)}
 if e:=s.tick(context.Background(),c,b,d,seen,root,path,guard,now.Add(time.Minute));e!=nil||calls!=1{t.Fatal("legacy backoff failed",e)}
 old=false
 if e:=s.tick(context.Background(),c,b,d,seen,root,path,guard,now.Add(6*time.Minute));e==nil||rec.Note!=""{t.Fatal("foreign tombstone accepted")}
}
