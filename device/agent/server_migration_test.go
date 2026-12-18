package main

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "reflect"
 "strings"
 "sync/atomic"
 "testing"
 "time"
)

func TestE1MigrationPreservesGenerationAndAllQueueFields(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 old,e:=initManaged(root,"https://old.example.com");if e!=nil{t.Fatal(e)}
 old.Token=strings.Repeat("a",64);if e=saveManaged(root,old);e!=nil{t.Fatal(e)}
 rec:=strings.Repeat("1",64);deleted:=strings.Repeat("2",64)
 sha:=strings.Repeat("b",64);receipt:=strings.Repeat("c",64)
 d:=&liveDisk{Version:1,Origin:old.Origin,Generation:old.Generation,Started:time.Now().UnixNano(),
  OldIDs:map[int64]bool{1:true},OldPaths:map[string]bool{"/old.mp3":true},History:true,BackupOriginal:true,
  Queue:state{Schema:schema,DeviceID:old.Device,Records:map[string]*record{
   rec:{ID:rec,OEMID:2,Created:"2026-12-18 01:02:03",Indexed:true,MP3:&asset{Path:"/a.mp3",Size:100,SHA256:sha,ConfirmedOffset:100,Receipt:receipt,Present:true,Status:"stable_candidate"},WAV:&asset{Path:"/a.wav",Size:200,SHA256:sha,ConfirmedOffset:50,Present:true,Status:"stable_candidate"}},
   deleted:{ID:deleted,OEMID:3,Created:"2026-12-18 01:02:04",Indexed:true,Note:cloudDeletedNote,MP3:&asset{Path:"/b.mp3",Size:100,SHA256:sha,Present:true,Status:"stable_candidate"}},
  }}}
 path,e:=liveDirectory(root,old.Generation);if e!=nil{t.Fatal(e)}
 if e=liveSave(path,d);e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 m,e:=newManagedService(ctx,root);if e!=nil{t.Fatal(e)}
 m.live=newLiveControl()
 m.live.heartbeat=recordHeartbeat{"ui",10,"idle"};m.live.last=time.Now();m.live.idleSince=time.Now().Add(-10*time.Second)
 var missing atomic.Bool
 h:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+old.Token{w.WriteHeader(401);return}
  switch r.URL.Path{
  case "/v2/device/status":json.NewEncoder(w).Encode(map[string]any{"device_id":old.Device,"bound":true})
  case "/v3/device/library/record":
   id:=r.URL.Query().Get("record_id")
   if id==deleted{json.NewEncoder(w).Encode(migrationRecord{Device:old.Device,Record:id,Deleted:1});return}
   if missing.Load(){w.WriteHeader(404);return}
   json.NewEncoder(w).Encode(migrationRecord{Device:old.Device,Record:rec,Assets:[]migrationAsset{{Format:"mp3",SHA:sha,Size:100,Offset:100,Verified:true},{Format:"wav",SHA:sha,Size:200,Offset:50}}})
  case "/v1/uploads/status":
   var v map[string]any;if json.NewDecoder(r.Body).Decode(&v)!=nil{w.WriteHeader(400);return}
   if v["format"]=="mp3"{v["offset"]=100;v["verified"]=true;v["receipt"]=receipt}else{v["offset"]=50;v["verified"]=false}
   json.NewEncoder(w).Encode(v)
  default:t.Error("unexpected network endpoint");w.WriteHeader(404)
  }
 }));defer h.Close()
 m.dial=func(origin,token string)(*uploadClient,error){return &uploadClient{base:origin,token:token,client:h.Client()},nil}
 run:=func(){
  t.Helper();m.mu.Lock();e:=m.startMigrationLocked(h.URL);m.mu.Unlock();if e!=nil{t.Fatal(e)}
  deadline:=time.Now().Add(5*time.Second)
  for time.Now().Before(deadline){m.mu.Lock();active:=m.active;m.mu.Unlock();if !active{return};time.Sleep(10*time.Millisecond)}
  t.Fatal("migration did not finish")
 }
 missing.Store(true);run()
 saved,e:=readManaged(root);if e!=nil||saved!=old{t.Fatal("failed verification changed binding",e)}
 got,e:=liveLoad(path,old);if e!=nil||!reflect.DeepEqual(d,got){t.Fatal("failed verification changed queue",e)}
 missing.Store(false);run()
 next:=old;next.Origin=h.URL
 saved,e=readManaged(root);if e!=nil||saved!=next{t.Fatal("identity or generation changed",e)}
 d.Origin=h.URL
 got,e=liveLoad(path,next);if e!=nil||!reflect.DeepEqual(d,got){t.Fatal("queue fields changed",e)}
}
