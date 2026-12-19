package main

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "sync/atomic"
 "testing"
)

func TestAndroidMigrationPreservesQueuesAndPolicy(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 old:=cloudDisk{Schema:1,Device:strings.Repeat("b",32),Token:strings.Repeat("c",64),Origin:"https://old.example.com"}
 if e:=atomicJSON(filepath.Join(root,"cloud-binding.json"),old);e!=nil{t.Fatal(e)}
 offer:=spoolOffer{"100",strings.Repeat("a",64),"local",200,strings.Repeat("d",64),0,digest(nil),"",0,""}
 pendingOffer:=spoolOffer{"101",strings.Repeat("f",64),"local",300,strings.Repeat("d",64),0,digest(nil),"",0,""}
 if e:=persist(root,state{Config:config{1,1,"local"},Recordings:[]recordingTask{{offer.ID,offer.Fingerprint,"local","local_done"},{pendingOffer.ID,pendingOffer.Fingerprint,"local","local_done"}}});e!=nil{t.Fatal(e)}
 q,e:=openAutoQueue(root);if e!=nil{t.Fatal(e)}
 if e=q.setEnabled(0,true);e!=nil{t.Fatal(e)}
 m,e:=spoolIdentity(root,offer);if e!=nil{t.Fatal(e)}
 if e=os.Mkdir(q.recordDir(m.Record),0700);e!=nil{t.Fatal(e)}
 if e=atomicJSON(filepath.Join(q.recordDir(m.Record),"manifest.json"),m);e!=nil{t.Fatal(e)}
 progress:=syncProgress{Schema:1,Record:m.Record,Phase:"done",Receipt:strings.Repeat("e",64)}
 if e=q.saveProgress(progress);e!=nil{t.Fatal(e)}
 receiptBefore,e:=os.ReadFile(q.progressPath(m.Record));if e!=nil{t.Fatal(e)}
 pending,e:=spoolIdentity(root,pendingOffer);if e!=nil{t.Fatal(e)}
 if e=os.Mkdir(q.recordDir(pending.Record),0700);e!=nil{t.Fatal(e)}
 if e=atomicJSON(filepath.Join(q.recordDir(pending.Record),"manifest.json"),pending);e!=nil{t.Fatal(e)}
 pendingProgress:=syncProgress{Schema:1,Record:pending.Record,Phase:"retry",Attempts:3,NextAttempt:123,Error:"interrupted"}
 if e=q.saveProgress(pendingProgress);e!=nil{t.Fatal(e)}
 pendingBefore,e:=os.ReadFile(q.progressPath(pending.Record));if e!=nil{t.Fatal(e)}
 legacy:=filepath.Join(root,"sync-spool-v19","ready")
 if e=os.MkdirAll(legacy,0700);e!=nil{t.Fatal(e)}
 if e=atomicJSON(filepath.Join(legacy,"manifest.json"),m);e!=nil{t.Fatal(e)}
 if e=atomicJSON(filepath.Join(root,"sync-v192.json"),progress);e!=nil{t.Fatal(e)}
 legacyBefore,e:=os.ReadFile(filepath.Join(root,"sync-v192.json"));if e!=nil{t.Fatal(e)}
 var missing atomic.Bool
 h:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+old.Token{w.WriteHeader(401);return}
  switch r.URL.Path{
  case "/v2/device/status":json.NewEncoder(w).Encode(map[string]any{"device_id":old.Device,"bound":true})
  case "/v3/device/library/record":
   if missing.Load()||r.URL.Query().Get("record_id")==pending.Record{w.WriteHeader(404);return}
   json.NewEncoder(w).Encode(migrationRecord{Device:old.Device,Record:m.Record,ASR:"done",Assets:[]migrationAsset{{Format:"wav",Size:offer.Size,SHA:offer.SHA,Offset:offer.Size,Verified:true}}})
  case "/v1/uploads/status":json.NewEncoder(w).Encode(map[string]any{"protocol":1,"device_id":old.Device,"record_id":m.Record,"format":"wav","size":offer.Size,"sha256":offer.SHA,"offset":offer.Size,"verified":true,"receipt":progress.Receipt})
  default:t.Error("unexpected network endpoint");w.WriteHeader(404)
  }
 }));defer h.Close()
 next:=old;next.Origin=h.URL
 c:=migrationClient{h.Client(),next.Origin,old.Device,old.Token}
 missing.Store(true)
 if _,e=androidMigrationChanges(context.Background(),root,old,next,c);e==nil{t.Fatal("missing cloud record accepted")}
 var saved cloudDisk
 if e=readPrivate(filepath.Join(root,"cloud-binding.json"),&saved);e!=nil||saved!=old{t.Fatal("failed verification changed binding",e)}
 missing.Store(false)
 changes,e:=androidMigrationChanges(context.Background(),root,old,next,c);if e!=nil{t.Fatal(e)}
 if e=migrationApply(root,changes);e!=nil{t.Fatal(e)}
 if e=readPrivate(filepath.Join(root,"cloud-binding.json"),&saved);e!=nil||saved!=next{t.Fatal("binding not preserved",e)}
 if !q.enabled(){t.Fatal("automatic policy changed")}
 if ready,e:=q.ready(m.Record);e!=nil||ready.Record!=m.Record||ready.Binding!=migrationFingerprint(next){t.Fatal("queue not migrated",e)}
 if got,e:=os.ReadFile(q.progressPath(m.Record));e!=nil||string(got)!=string(receiptBefore){t.Fatal("receipt changed")}
 if got,e:=os.ReadFile(filepath.Join(root,"sync-v192.json"));e!=nil||string(got)!=string(legacyBefore){t.Fatal("legacy receipt changed")}
 if got,e:=os.ReadFile(q.progressPath(pending.Record));e!=nil||string(got)!=string(pendingBefore){t.Fatal("pending progress changed")}
 if ready,e:=q.ready(pending.Record);e!=nil||ready.Record!=pending.Record||ready.Binding!=migrationFingerprint(next){t.Fatal("pending queue lost",e)}
 runner:=syncRunner{dir:root};if _,e=runner.ready();e!=nil{t.Fatal("legacy queue not migrated",e)}
 autoRunner:=syncRunner{dir:root,auto:q}
 if _,e=autoRunner.command(request{Op:"sync_auto_retry"},2000);e==nil{t.Fatal("unauthorized retry")}
 if v,e:=autoRunner.command(request{Op:"sync_auto_retry"},1000);e!=nil||v.Phase!="retry_requested"{t.Fatal("manual retry failed",e)}
 p,e:=q.progress(pending.Record);if e!=nil||p.Phase!="retry"||p.NextAttempt!=0||p.Attempts!=pendingProgress.Attempts||p.Error!=pendingProgress.Error{t.Fatal("manual retry changed pending identity",p,e)}
 if got,e:=os.ReadFile(q.progressPath(m.Record));e!=nil||string(got)!=string(receiptBefore){t.Fatal("completed receipt changed during retry")}
 if _,e=autoRunner.command(request{Op:"sync_auto_retry"},1000);e==nil{t.Fatal("manual retry rate limit missing")}
}
