package main

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestC2SpoolAdmissionRetryAndRestart(t *testing.T){
 dir:=t.TempDir()
 if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)}
 defer func(){if s!=nil{s.close()}}()
 free:=int64(1<<20)
 policy:=func()*storagePolicy{return &storagePolicy{limit:100,reserve:64,space:func(string)(diskSpace,error){return diskSpace{free,1<<20,100},nil},work:map[string]int64{}}}
 s.storage=policy()
 p:=openProductionTest(t,s);p.login(testPass)
 d:=strings.Repeat("6",32);token:=p.pair(d)
 create:=func(ch string,raw []byte)uploadIdentity{
  rec:=strings.Repeat(ch,64)
  p.request("POST","/v3/sync/record",liveMetadata{d,rec,7,"2026-12-07 12:00"},token,false,nil,200)
  return uploadIdentity{1,d,rec,"mp3",int64(len(raw)),hashHex(raw)}
 }
 first:=[]byte(strings.Repeat("a",70));second:=[]byte(strings.Repeat("b",40))
 id:=create("a",first);other:=create("b",second)
 status:="/v1/uploads/status";chunk:="/v1/uploads/chunk";commit:="/v1/uploads/commit"
 p.request("GET","/v1/admin/storage",nil,"",false,nil,401)
 p.request("POST",status,id,token,false,nil,200)
 res,_:=p.request("POST",status,other,token,false,nil,507)
 if res.Header.Get("Retry-After")!="30"{t.Fatal("retry hint missing")}
 var count int
 if e=s.db.QueryRow("SELECT count(*) FROM uploads").Scan(&count);e!=nil||count!=1{t.Fatal("denied upload reserved capacity",e)}
 _,raw:=p.request("GET","/v1/admin/storage",nil,"",true,nil,200)
 v:=decodeStageA[storageView](t,raw)
 if v.UploadReserved!=70||v.Used!=0{t.Fatalf("incorrect reservation: %+v",v)}
 part:=uploadChunk{uploadIdentity:id,Offset:0,ChunkSHA:hashHex(first[:30]),Data:first[:30]}
 p.request("POST",chunk,part,token,false,nil,200)
 // Simulate an fsynced but unacknowledged crash tail. It must never be
 // returned as a confirmed offset or counted twice against reservation.
 f,e:=os.OpenFile(s.objectPath(id),os.O_APPEND|os.O_WRONLY,0600);if e!=nil{t.Fatal(e)}
 if _,e=f.Write(first[30:40]);e!=nil{t.Fatal(e)};f.Close()
 _,raw=p.request("GET","/v1/admin/storage",nil,"",true,nil,200)
 v=decodeStageA[storageView](t,raw)
 if v.Used!=40||v.UploadReserved!=30{t.Fatalf("crash tail accounting: %+v",v)}
 p.ts.Close();s.close();s=nil
 s,e=openStore(dir);if e!=nil{t.Fatal(e)}
 s.storage=policy()
 p=openProductionTest(t,s);p.login(testPass)
 _,raw=p.request("POST",status,id,token,false,nil,200)
 if decodeStageA[uploadReply](t,raw).Offset!=30{t.Fatal("confirmed offset lost")}
 free=64
 next:=uploadChunk{uploadIdentity:id,Offset:30,ChunkSHA:hashHex(first[30:]),Data:first[30:]}
 p.request("POST",chunk,next,token,false,nil,507)
 _,raw=p.request("POST",status,id,token,false,nil,200)
 if decodeStageA[uploadReply](t,raw).Offset!=30{t.Fatal("rejected chunk advanced offset")}
 free=1<<20
 p.request("POST",chunk,next,token,false,nil,200)
 _,raw=p.request("POST",commit,id,token,false,nil,200)
 receipt:=decodeStageA[uploadReply](t,raw).Receipt
 if receipt==""{t.Fatal("commit failed")}
 if !verifyObject(s.objectPath(id),id.Bytes,id.SHA){t.Fatal("crash retry corrupted audio")}
 // Unverified remote storage cannot free a locally committed file.
 p.request("POST",status,other,token,false,nil,507)
 vrec:=p.record(d,id.Record)
 p.request("POST","/v1/admin/records/action",libraryAction{Device:d,Record:id.Record,Request:strings.Repeat("c",32),Action:"delete_cloud",Revision:vrec.Revision},"",true,nil,200)
 p.request("POST",status,other,token,false,nil,200)
 _,raw=p.request("GET","/v1/admin/storage",nil,"",true,nil,200)
 v=decodeStageA[storageView](t,raw)
 if v.UploadReserved!=40||v.Used!=0{t.Fatalf("deleted record still reserves quota: %+v",v)}
}
func TestC2WorkReservationAndSafeCleanup(t *testing.T){
 s,e:=openStore(t.TempDir()+"/private");if e!=nil{t.Fatal(e)};defer s.close()
 s.storage=&storagePolicy{limit:100,reserve:10,space:func(string)(diskSpace,error){return diskSpace{1000,2000,100},nil},work:map[string]int64{}}
 dir:=filepath.Join(s.root,"objects")
 p:=filepath.Join(dir,".stageb-work-"+strings.Repeat("a",32))
 release,e:=s.reserveWork(p,70);if e!=nil{t.Fatal(e)}
 if _,e=s.reserveWork(filepath.Join(dir,".stageb-work-segment-123"),31);!errors.Is(e,errStoragePressure){t.Fatal("overbooked work",e)}
 if e=os.WriteFile(p,[]byte(strings.Repeat("x",40)),0600);e!=nil{t.Fatal(e)}
 link:=filepath.Join(dir,strings.Repeat("b",64)+".bin")
 if e=os.Link(p,link);e!=nil{t.Fatal(e)}
 v,e:=s.storageSnapshot();if e!=nil||v.Used!=40||v.WorkReserved!=30||v.OrphanObjects!=1{t.Fatalf("hardlink accounting: %+v %v",v,e)}
 if e=os.Remove(p);e!=nil{t.Fatal(e)};release()
 unknown:=filepath.Join(dir,".stageb-work-user-backup")
 if e=os.WriteFile(unknown,[]byte("keep"),0600);e!=nil{t.Fatal(e)}
 temp:=filepath.Join(dir,".stageb-work-segment-987")
 if e=os.WriteFile(temp,[]byte("temporary"),0600);e!=nil{t.Fatal(e)}
 if e=s.cleanStageBWork();e!=nil{t.Fatal(e)}
 if _,e=os.Stat(temp);!os.IsNotExist(e){t.Fatal("recognized stale temp retained",e)}
 for _,path:=range []string{link,unknown}{if _,e=os.Stat(path);e!=nil{t.Fatal("unknown or orphan deleted",e)}}
 v,e=s.storageSnapshot();if e!=nil||v.UnknownFiles!=1||v.OrphanObjects!=1{t.Fatalf("unexpected inventory: %+v %v",v,e)}
}
func TestC2AIStoragePressureDoesNotExhaustRetries(t *testing.T){
 s,p,b,_,d,r,_:=setupTextFixture(t);defer s.close()
 // Directly test the pressure policy on a verified remote MP3 with no local
 // copy. The production AI worker must not issue a new ASR call or consume
 // its attempt budget while it has no space for the remote staging file.
 data:=[]byte("synthetic audio")
 id:=uploadIdentity{1,d,r,"mp3",int64(len(data)),hashHex(data)}
 remote:=&memoryStageBRemote{data:map[uploadIdentity][]byte{id:data}}
 b.remote=remote
 if _,e:=s.db.Exec("INSERT INTO uploads(device_id,record_id,format,sha256,size,offset,receipt) VALUES(?,?,?,?,?,?,?)",d,r,id.Format,id.SHA,id.Bytes,id.Bytes,strings.Repeat("a",64));e!=nil{t.Fatal(e)}
 if _,e:=s.db.Exec("INSERT INTO remote_assets(device_id,record_id,format,sha256,state) VALUES(?,?,?,?,'verified')",d,r,id.Format,id.SHA);e!=nil{t.Fatal(e)}
 s.storage=&storagePolicy{limit:100,reserve:64,space:func(path string)(diskSpace,error){if path==s.root{return diskSpace{1000,2000,100},nil};return diskSpace{64,1000,100},nil},work:map[string]int64{}}
 for i:=0;i<7;i++{
  ok,e:=b.aiStep(context.Background());if !ok||e!=nil{t.Fatalf("pressure job step %v %v",ok,e)}
  var state,msg string;var attempts int;var next int64
  if e=s.db.QueryRow("SELECT state,error,attempts,next_at FROM ai_jobs WHERE kind='asr'").Scan(&state,&msg,&attempts,&next);e!=nil||state!="retry"||msg!="ai_temporary_storage_pressure"||attempts!=0||next<=time.Now().Unix(){t.Fatalf("pressure retry %s %s %d %d %v",state,msg,attempts,next,e)}
  if _,e=s.db.Exec("UPDATE ai_jobs SET next_at=0 WHERE kind='asr'");e!=nil{t.Fatal(e)}
 }
 if len(s.storage.work)!=0{t.Fatal("failed reservation leaked")}
 _=p
}

func TestC2CrashTailAtExactCapacity(t *testing.T){
 s,e:=openStore(t.TempDir()+"/private");if e!=nil{t.Fatal(e)};defer s.close()
 s.storage=&storagePolicy{limit:70,reserve:10,space:func(string)(diskSpace,error){return diskSpace{1000,2000,100},nil},work:map[string]int64{}}
 data:=[]byte(strings.Repeat("x",70))
 id:=uploadIdentity{1,strings.Repeat("1",32),strings.Repeat("2",64),"mp3",70,hashHex(data)}
 if e=os.WriteFile(s.objectPath(id),data,0600);e!=nil{t.Fatal(e)}
 if e=s.admitChunk(id,30,40);e!=nil{t.Fatal("zero-growth retry at exact cap blocked",e)}
 if e=s.admitSpool(1);!errors.Is(e,errStoragePressure){t.Fatal("additional allocation accepted at cap",e)}
}
