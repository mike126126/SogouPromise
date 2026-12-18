package main

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"
)

func TestMigrationTransactionAndRecovery(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 put:=func(rel,value string){t.Helper();if e:=os.WriteFile(filepath.Join(root,rel),[]byte(value),0600);e!=nil{t.Fatal(e)}}
 get:=func(rel string)string{t.Helper();b,e:=os.ReadFile(filepath.Join(root,rel));if e!=nil{t.Fatal(e)};return string(b)}
 put("binding","old");put("queue","receipt")
 if e:=migrationApply(root,map[string][]byte{"binding":[]byte("new"),"queue":[]byte("same receipt new origin")});e!=nil{t.Fatal(e)}
 if get("binding")!="new"||get("queue")!="same receipt new origin"{t.Fatal("transaction failed")}
 j:=filepath.Join(root,migrationJournal);if e:=os.Mkdir(j,0700);e!=nil{t.Fatal(e)}
 put(migrationJournal+"/000.old","new");put(migrationJournal+"/001.old","same receipt new origin");put(migrationJournal+"/plan.json",`{"paths":["binding","queue"]}`)
 put("binding","half written")
 if e:=migrationRecover(root);e!=nil{t.Fatal(e)}
 if get("binding")!="new"||get("queue")!="same receipt new origin"{t.Fatal("rollback failed")}
 if e:=migrationApply(root,map[string][]byte{"../invalid":[]byte("x")});e==nil{t.Fatal("path escape accepted")}
}
func TestMigrationVerifiesExistingReceipt(t *testing.T){
 dev:="device";rec:="record";receipt:="receipt";var statusCalls int
 h:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer token"{w.WriteHeader(401);return}
  switch r.URL.Path{
  case "/v2/device/status":json.NewEncoder(w).Encode(map[string]any{"device_id":dev,"bound":true})
  case "/v3/device/library/record":json.NewEncoder(w).Encode(migrationRecord{Device:dev,Record:rec,Assets:[]migrationAsset{{Format:"wav",SHA:"digest",Size:9,Offset:9,Verified:true}}})
  case "/v1/uploads/status":statusCalls++;json.NewEncoder(w).Encode(map[string]any{"protocol":1,"device_id":dev,"record_id":rec,"format":"wav","sha256":"digest","size":9,"offset":9,"verified":true,"receipt":receipt})
  default:t.Error("unexpected endpoint");w.WriteHeader(404)
  }
 }));defer h.Close()
 c:=migrationClient{h.Client(),h.URL,dev,"token"};ctx:=context.Background()
 if e:=c.verify(ctx);e!=nil{t.Fatal(e)}
 v,ok,e:=c.record(ctx,rec);if e!=nil||!ok{t.Fatal(e)}
 if e=c.asset(ctx,v,"wav","digest",9,9,receipt);e!=nil{t.Fatal(e)}
 if e=c.asset(ctx,v,"wav","digest",9,9,"different");e==nil{t.Fatal("wrong receipt accepted")}
 if e=c.asset(ctx,v,"wav","absent",9,9,receipt);e==nil||statusCalls!=2{t.Fatal("missing asset accepted or created")}
}
