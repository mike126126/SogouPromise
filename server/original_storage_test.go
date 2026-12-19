package main

import (
 "bytes"
 "context"
 "io"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "testing"
)

func TestOriginalNameLocalDualMigration(t *testing.T){
 ctx:=t.Context()
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(root,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(root);if e!=nil{t.Fatal(e)};defer s.close()
 p:=openProductionTest(t,s);p.login(testPass)
 dev,rec:=strings.Repeat("1",32),strings.Repeat("a",64)
 token:=p.pair(dev)
 other:=p.pair(strings.Repeat("2",32))
 home:=localBackend(s,strings.Repeat("a",64));home.reserve=0
 br:=t.TempDir();if e=os.Chmod(br,0700);e!=nil{t.Fatal(e)}
 backup:=&localAudioStore{dataDir:br,id:strings.Repeat("b",64)}
 for _,d:=range []*localAudioStore{home,backup}{if e=d.probe(ctx,true,true);e!=nil{t.Fatal(e)}}
 b:=&stageB{s:s,remote:home};s.phaseB=b
 p.request("POST","/v3/sync/record",liveMetadata{dev,rec,7,"2026-12-18 11:24:27"},token,false,nil,200)
 raw:=bytes.Repeat(syntheticMP3Frame(true),3)
 id:=uploadIdentity{1,dev,rec,"mp3",int64(len(raw)),hashHex(raw)}
 p.upload(id,token,raw)
 if ok,e:=b.storageStep(ctx);!ok||e!=nil{t.Fatal(ok,e)}
 old,_:=localAudioName(id)
 a,z:="local/"+home.id,"local/"+backup.id
 tx,e:=s.db.Begin();if e!=nil{t.Fatal(e)}
 if e=seedDual(tx,a,z);e!=nil{tx.Rollback();t.Fatal(e)}
 if e=tx.Commit();e!=nil{t.Fatal(e)}
 dual:=&dualStore{s:s,home:storageDestination{a,home,func(ctx context.Context)error{return home.probe(ctx,false,false)}},backup:storageDestination{z,backup,func(ctx context.Context)error{return backup.probe(ctx,false,false)}}}
 b.remote=dual
 if ok,e:=dual.replicate(ctx);!ok||e!=nil{t.Fatal(ok,e)}
 bindOriginalNaming(home,s,a);bindOriginalNaming(backup,s,z)
 endpoint:="/v3/device/library/original-name"
 filename:="20261218112427_会议 #+%.mp3"
 header:=map[string]string{originalNameHeader:url.QueryEscape(filename)}
 p.request("POST",endpoint,id,other,false,header,401)
 p.request("POST",endpoint,id,token,false,map[string]string{originalNameHeader:url.QueryEscape("../test.mp3")},422)
 wrong:=id;wrong.SHA=strings.Repeat("f",64);p.request("POST",endpoint,wrong,token,false,header,409)
 p.request("POST",endpoint,id,token,false,header,200)
 p.request("POST",endpoint,id,token,false,map[string]string{originalNameHeader:url.QueryEscape("改名.mp3")},200)
 rel,e:=home.naming.relative(id,false);if e!=nil||filepath.Base(rel)!=filename||!strings.Contains(rel,"2026.12"){t.Fatal(rel,e)}
 if read,e:=home.naming.relative(id,true);e!=nil||read!=""{t.Fatal("legacy path changed before verified copy",read,e)}
 check:=func(d *localAudioStore){t.Helper();r,e:=d.openRange(ctx,id,0,id.Bytes-1);if e!=nil{t.Fatal(e)};v,e:=io.ReadAll(r);r.Close();if e!=nil||!bytes.Equal(v,raw){t.Fatal("read mismatch",e)}}
 check(home);check(backup)
 // An unknown file with the same name blocks the migration, never overwrites.
 dst:=filepath.Join(home.path(),filepath.FromSlash(rel))
 if e=os.MkdirAll(filepath.Dir(dst),0700);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(dst,[]byte("unrelated"),0600);e!=nil{t.Fatal(e)}
 if ok,e:=b.originalNameStep(ctx);!ok||e!=nil{t.Fatal(ok,e)}
 if v,e:=os.ReadFile(dst);e!=nil||string(v)!="unrelated"{t.Fatal("overwrote conflict",e)}
 if _,e=os.Stat(filepath.Join(home.path(),old));e!=nil{t.Fatal("legacy removed on failure",e)}
 check(home)
 if e=os.Remove(dst);e!=nil{t.Fatal(e)}
 if _,e=s.db.Exec("UPDATE asset_name_layout SET next_at=0");e!=nil{t.Fatal(e)}
 if ok,e:=b.originalNameStep(ctx);!ok||e!=nil{t.Fatal(ok,e)}
 if _,e=os.Stat(filepath.Join(home.path(),old));!os.IsNotExist(e){t.Fatal("old local key not retired",e)}
 if _,e=os.Stat(filepath.Join(backup.path(),old));e!=nil{t.Fatal("standby retired prematurely",e)}
 check(home);check(backup)
 // Simulate restart of target adapters. The persisted layout is authoritative.
 bindOriginalNaming(home,s,a);bindOriginalNaming(backup,s,z)
 if ok,e:=b.originalNameStep(ctx);!ok||e!=nil{t.Fatal(ok,e)}
 if _,e=os.Stat(filepath.Join(backup.path(),old));!os.IsNotExist(e){t.Fatal("standby legacy not retired",e)}
 check(home);check(backup)
 // Reproduce the actual v0.15.7 error: both verified named objects live
 // under 日期未知, not the timestamp in the OEM basename.
 wrongRel:=filepath.ToSlash(filepath.Join(strings.Split(rel,"/")[0],"日期未知",filename))
 for _,d:=range []*localAudioStore{home,backup}{
  oldFile:=filepath.Join(d.path(),filepath.FromSlash(wrongRel))
  if e=os.MkdirAll(filepath.Dir(oldFile),0700);e!=nil{t.Fatal(e)}
  if e=os.Rename(filepath.Join(d.path(),filepath.FromSlash(rel)),oldFile);e!=nil{t.Fatal(e)}
 }
 if _,e=s.db.Exec("UPDATE asset_original_names SET relative_path=? WHERE device_id=? AND record_id=?",wrongRel,dev,rec);e!=nil{t.Fatal(e)}
 tx,e=s.db.Begin();if e!=nil{t.Fatal(e)}
 if e=repairOriginalDatePaths(tx);e!=nil{tx.Rollback();t.Fatal(e)}
 if e=tx.Commit();e!=nil{t.Fatal(e)}
 if got,e:=home.naming.relative(id,true);e!=nil||got!=wrongRel{t.Fatal("old path no longer readable",got,e)}
 check(home);check(backup)
 // A promoted backup must be migrated first, regardless of configured order.
 if _,e=s.db.Exec("UPDATE storage_roles SET active=? WHERE id=1",z);e!=nil{t.Fatal(e)}
 if ok,e:=b.originalNameStep(ctx);!ok||e!=nil{t.Fatal(ok,e)}
 if got,e:=backup.naming.relative(id,true);e!=nil||got!=rel{t.Fatal("active destination not corrected first",got,e)}
 if got,e:=home.naming.relative(id,true);e!=nil||got!=wrongRel{t.Fatal("standby migrated before active",got,e)}
 check(home);check(backup)
 if ok,e:=b.originalNameStep(ctx);!ok||e!=nil{t.Fatal(ok,e)}
 if got,e:=home.naming.relative(id,true);e!=nil||got!=rel{t.Fatal("standby not corrected",got,e)}
 for _,d:=range []*localAudioStore{home,backup}{
  check(d)
  if _,e=os.Stat(filepath.Join(d.path(),filepath.FromSlash(wrongRel)));!os.IsNotExist(e){t.Fatal("wrong date file not retired",e)}
 }
 if _,e=s.db.Exec("UPDATE storage_roles SET active=? WHERE id=1",z);e!=nil{t.Fatal(e)}
 r,e:=dual.openRange(ctx,id,0,id.Bytes-1);if e!=nil{t.Fatal(e)}
 v,e:=io.ReadAll(r);r.Close();if e!=nil||!bytes.Equal(v,raw){t.Fatal("failover read mismatch",e)}
 // Inline short audio must be byte-exact without any public URL.
 payload,e:=b.tencentTaskPayload(ctx,id);if e!=nil{t.Fatal(e)}
 if payload["SourceType"]!=1||payload["DataLen"]!=id.Bytes||!bytes.Equal(payload["Data"].([]byte),raw)||payload["Url"]!=nil{t.Fatal("invalid inline ASR payload")}
 // Dual storage can use a verified cloud replica independently of the
 // initial or current NAS role; a missing receipt must not sign a URL.
 cloud:=&dogeStore{prefix:"test",physical:"private",endpoint:"example.invalid",region:"test",creds:dogeCredentials{Access:"test",Secret:"secret"}}
 bindOriginalNaming(cloud,s,z)
 probes:=0
 reject:=false
 cloud.client=&http.Client{Transport:originalNameTransport(func(r *http.Request)(*http.Response,error){
  probes++
  if r.Header.Get("Range")!="bytes=0-0"||r.URL.Query().Get("X-Amz-Signature")==""||r.Header.Get("Authorization")!=""{t.Fatal("invalid preflight")}
  if r.URL.EscapedPath()!=s3PathEscape("/"+cloud.namedKey(id,rel))&&!cloud.pathStyle{t.Fatal("wrong named object")}
  if cloud.pathStyle&&r.URL.EscapedPath()!=s3PathEscape("/private/"+cloud.namedKey(id,rel)){t.Fatal("wrong path-style named object")}
  if reject{return &http.Response{StatusCode:403,Header:make(http.Header),Body:io.NopCloser(strings.NewReader(""))},nil}
  return &http.Response{StatusCode:206,ContentLength:1,Header:http.Header{"Content-Range":[]string{"bytes 0-0/"+strconv.FormatInt(id.Bytes,10)}},Body:io.NopCloser(bytes.NewReader(raw[:1]))},nil
 })}
 mixed:=&dualStore{s:s,home:dual.home,backup:storageDestination{target:z,remote:cloud}}
 delivery:=&stageB{s:s,remote:mixed,tencent:&tencentASR{origin:"https://nas.example.invalid:51888"}}
 if _,e=webKey(s,true);e!=nil{t.Fatal(e)}
 if _,e=s.db.Exec("UPDATE storage_roles SET active=? WHERE id=1",a);e!=nil{t.Fatal(e)}
 link,e:=delivery.asrDeliveryURL(ctx,id);if e!=nil||!strings.Contains(link,"private.example.invalid")||probes!=1{t.Fatal("verified standby not selected",e)}
 payload,e=delivery.tencentTaskPayload(ctx,id);if e!=nil||payload["SourceType"]!=0||payload["Data"]!=nil||!strings.Contains(payload["Url"].(string),"private.example.invalid")||probes!=2{t.Fatal("short cloud audio did not use direct URL",e)}
 if _,e=s.db.Exec("UPDATE storage_copies SET verified=0 WHERE target=?",z);e!=nil{t.Fatal(e)}
 link,e=delivery.asrDeliveryURL(ctx,id);if e==nil||link!=""||probes!=2{t.Fatal("unverified standby selected",e)}
 longID:=id;longID.Bytes=5_000_001
 if p,e:=delivery.tencentTaskPayload(ctx,longID);e==nil||p!=nil{t.Fatal("large cloud task fell back to NAS")}
 if _,e=s.db.Exec("UPDATE storage_copies SET verified=1 WHERE target=?",z);e!=nil{t.Fatal(e)}
 // The active cloud, the standby cloud, and the single cloud use the
 // identical named object, including spaces, Unicode and special bytes.
 if _,e=s.db.Exec("UPDATE storage_roles SET active=? WHERE id=1",z);e!=nil{t.Fatal(e)}
 payload,e=delivery.tencentTaskPayload(ctx,id);if e!=nil||payload["SourceType"]!=0||probes!=3{t.Fatal("active cloud URL not selected",e)}
 cloud.pathStyle=true
 single:=&stageB{s:s,remote:cloud,tencent:delivery.tencent}
 payload,e=single.tencentTaskPayload(ctx,id);if e!=nil||payload["SourceType"]!=0||!strings.HasPrefix(payload["Url"].(string),"https://example.invalid/private/")||probes!=4{t.Fatal("single cloud URL not selected",e)}
 reject=true
 if link,e=single.asrDeliveryURL(ctx,id);e==nil||link!=""{t.Fatal("failed signed link fell back to NAS")}
 if probes!=5{t.Fatal("missing rejected preflight")}
 // Same name of another recording is assigned a distinct directory.
 rec2:=strings.Repeat("b",64);p.request("POST","/v3/sync/record",liveMetadata{dev,rec2,7,"2026-12-18 11:24:27"},token,false,nil,200)
 id2:=id;id2.Record=rec2
 p.request("POST","/v1/uploads/status",id2,token,false,header,200)
 rel2,e:=home.naming.relative(id2,false);if e!=nil||rel2==rel||filepath.Base(rel2)!=filename{t.Fatal("collision",rel2,e)}
 // Legacy client still uploads with no new header.
 if e=dual.remove(ctx,id);e!=nil{t.Fatal(e)}
 if _,e=os.Stat(dst);!os.IsNotExist(e){t.Fatal("named home not removed",e)}
 if _,e=os.Stat(filepath.Join(backup.path(),filepath.FromSlash(rel)));!os.IsNotExist(e){t.Fatal("named standby not removed",e)}
}

type originalNameTransport func(*http.Request)(*http.Response,error)
func(f originalNameTransport)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func TestOriginalNameS3PathAndConditionalWrite(t *testing.T){
 raw:=[]byte("test recording");id:=uploadIdentity{1,strings.Repeat("1",32),strings.Repeat("a",64),"mp3",int64(len(raw)),hashHex(raw)}
 file:=filepath.Join(t.TempDir(),"source");if e:=os.WriteFile(file,raw,0600);e!=nil{t.Fatal(e)}
 data:=map[string][]byte{};var named string
 d:=&dogeStore{prefix:"test",physical:"private",endpoint:"example.invalid",region:"test",creds:dogeCredentials{Access:"test",Secret:"secret"}}
 key:=d.namedKey(id,"搜狗 E1-device/2026.12/会议 #+%.mp3")
 d.client=&http.Client{Transport:originalNameTransport(func(r *http.Request)(*http.Response,error){
  status:=200;var body []byte
  k:=strings.TrimPrefix(r.URL.Path,"/")
  if k==key{
   named=r.URL.EscapedPath()
   if named!=s3PathEscape("/"+key)||!strings.Contains(named,"%20%23%2B%25"){t.Fatalf("escaped key %s",named)}
   if r.Method=="PUT"&&(r.Header.Get("If-None-Match")!="*"||!strings.Contains(r.Header.Get("Authorization"),"if-none-match")){t.Fatal("conditional PUT missing or unsigned")}
  }
  switch r.Method{
  case "PUT":
   v,_:=io.ReadAll(r.Body);r.Body.Close()
   if _,ok:=data[k];ok&&r.Header.Get("If-None-Match")=="*"{status=412}else{data[k]=v}
  case "GET":
   if r.Header.Get("Authorization")==""{status=403}else if v,ok:=data[k];ok{body=v}else{status=404}
  case "DELETE":delete(data,k);status=204
  }
  return &http.Response{StatusCode:status,ContentLength:int64(len(body)),Header:make(http.Header),Body:io.NopCloser(bytes.NewReader(body))},nil
 })}
 ctx:=t.Context()
 if e:=d.persistKey(ctx,id,file,key,true);e!=nil{t.Fatal(e)}
 if named==""{t.Fatal("named request missing")}
 if e:=d.persistKey(ctx,id,file,key,true);e!=nil{t.Fatal("idempotent named PUT",e)}
 data[key]=[]byte("foreign object")
 if e:=d.persistKey(ctx,id,file,key,true);e==nil{t.Fatal("foreign object accepted")}
 if string(data[key])!="foreign object"{t.Fatal("foreign object overwritten")}
 if e:=d.removeNamedVerified(ctx,id,key);e==nil{t.Fatal("foreign object deleted")}
 data[key]=raw
 if e:=d.removeNamedVerified(ctx,id,key);e!=nil{t.Fatal(e)}
 if _,ok:=data[key];ok{t.Fatal("named object retained")}
}

func TestOriginalFilenameSafety(t *testing.T){
 for _,name:=range []string{"../x.wav","/x.wav","a\\b.wav",".hidden.wav","x.mp3","x.wav\n"," x.wav",strings.Repeat("x",256)+".wav"}{if validOriginalFilename(name,"wav"){t.Fatal("unsafe accepted",name)}}
 for _,name:=range []string{"20261218_会议.WAV","a #+%.wav","访谈（甲）.wav"}{if !validOriginalFilename(name,"wav"){t.Fatal("valid rejected",name)}}
}


func TestOEMDateFromActualBasename(t *testing.T){
 id:=uploadIdentity{Device:strings.Repeat("1",32)}
 for name,want:=range map[string]string{
  "20261208142345_meeting_denoise.mp3":"2026.12/12.08",
  "20261214_105710_interview.wav":"2026.12/12.14",
  "20260230010203_meeting.mp3":"日期未知",
 }{if got:=originalDateFolder(id,name,"unparseable old metadata");got!=want{t.Fatalf("%s: %s != %s",name,got,want)}}
}

func TestOriginalInventoryExactRecovery(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(root,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(root);if e!=nil{t.Fatal(e)};defer s.close()
 p:=openProductionTest(t,s);p.login(testPass)
 dev,rec:=strings.Repeat("3",32),strings.Repeat("c",64)
 token:=p.pair(dev)
 p.request("POST","/v3/sync/record",liveMetadata{dev,rec,7,"20261208142345"},token,false,nil,200)
 raw:=bytes.Repeat(syntheticMP3Frame(true),3)
 id:=uploadIdentity{1,dev,rec,"mp3",int64(len(raw)),hashHex(raw)}
 p.upload(id,token,raw)
 f:=sourceInventoryFile{"20261208142345_meeting_denoise.mp3","mp3",id.Bytes,id.SHA}
 req:=sourceInventoryRequest{dev,[]sourceInventoryFile{f},false}
 endpoint:="/v1/admin/original-names/recover"
 p.request("POST",endpoint,req,token,false,nil,403)
 _,res:=p.request("POST",endpoint,req,"",true,nil,200)
 if v:=decodeStageA[sourceInventoryResult](t,res);v.Matched!=1{t.Fatal(v)}
 var n int;if e=s.db.QueryRow("SELECT count(*) FROM asset_original_names").Scan(&n);e!=nil||n!=0{t.Fatal("preview wrote DB",n,e)}
 req.Files=append(req.Files,f)
 _,res=p.request("POST",endpoint,req,"",true,nil,200)
 if v:=decodeStageA[sourceInventoryResult](t,res);v.Ambiguous!=1||v.Matched!=0{t.Fatal(v)}
 req.Files=req.Files[:1];req.Apply=true
 _,res=p.request("POST",endpoint,req,"",true,nil,200)
 if v:=decodeStageA[sourceInventoryResult](t,res);v.Matched!=1{t.Fatal(v)}
 var rel string
 if e=s.db.QueryRow("SELECT relative_path FROM asset_original_names WHERE device_id=? AND record_id=?",dev,rec).Scan(&rel);e!=nil||!strings.Contains(rel,"2026.12/12.08/"){t.Fatal(rel,e)}
}
