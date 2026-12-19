package main

import (
 "os"
 "strings"
 "testing"
)

func TestFNOSSchema13Reopen(t *testing.T){
 t.Setenv("SOGOU_FNOS","1")
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 s,e:=openWebStore(dir);if e!=nil{t.Fatal(e)}
 if e=s.setAdmin(testUser,testPass,false);e!=nil{s.close();t.Fatal(e)}
 dev:=strings.Repeat("1",32)
 if _,e=s.db.Exec("INSERT INTO devices(id,token_hash,created,revoked) VALUES(?,?,1,0)",dev,strings.Repeat("a",64));e!=nil{s.close();t.Fatal(e)}
 if _,e=s.db.Exec("INSERT INTO device_models(device_id,model) VALUES(?,'E2')",dev);e!=nil{s.close();t.Fatal(e)}
 if _,e=s.db.Exec("INSERT INTO web_install(id,origin) VALUES(1,?)","https://record.example.com:51888");e!=nil{s.close();t.Fatal(e)}
 if _,e=s.db.Exec("PRAGMA user_version=13");e!=nil{s.close();t.Fatal(e)}
 s.close()
 s,e=openWebStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 var version int;var model string
 if e=s.db.QueryRow("PRAGMA user_version").Scan(&version);e!=nil||version!=databaseSchemaVersion{t.Fatal(version,e)}
 if _,e=s.db.Exec("SELECT document_id FROM image_documents LIMIT 1");e!=nil{t.Fatal("image schema missing",e)}
 if e=s.db.QueryRow("SELECT model FROM device_models WHERE device_id=?",dev).Scan(&model);e!=nil||model!="E2"{t.Fatal(model,e)}
 if !s.checkPassword(testUser,testPass){t.Fatal("original administrator lost")}
 if _,e=newWebRuntime(s,"");e!=nil{t.Fatal(e)}
}
