package main

import (
 "testing"
 "os"
 "strings"
)

func TestASRSettingsAndPinnedModel(t *testing.T){
 t.Setenv("SOGOU_ASR_MODEL","")
 t.Setenv("SOGOU_SILICONFLOW_KEY","")
 t.Setenv("SOGOU_CHAT_MODEL","")
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 if e:=adminFromStdin(dir,testUser,false,strings.NewReader(testPass));e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 p:=openProductionTest(t,s)
 path:="/v1/admin/settings/asr"
 p.request("GET",path,nil,"",false,nil,403)
 p.login(testPass)
 _,raw:=p.request("GET",path,nil,"",true,nil,200)
 v:=decodeStageA[struct{Model string;Options []asrOption}](t,raw)
 if v.Model!=defaultASRModel||len(v.Options)!=4||v.Options[0].ID!=tencentModel{t.Fatal("incorrect model defaults")}
 for _,m:=range v.Options{if m.Description==""{t.Fatal("missing scene description")}}
 p.request("POST",path,map[string]string{"model":"unknown"},"",true,nil,400)
 d,r:=strings.Repeat("a",32),strings.Repeat("b",64);token:=p.pair(d)
 p.request("POST","/v3/sync/record",liveMetadata{d,r,7,"2026-12-07 12:00"},token,false,nil,200)
 if _,e=s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind) VALUES(?,?,'asr')",d,r);e!=nil{t.Fatal(e)}
 b:=&stageB{s:s,ai:&siliconClient{asrModel:defaultASRModel},asrModel:defaultASRModel}
 w:=aiWork{device:d,record:r}
 first,e:=b.modelForASR(w);if e!=nil||first!=defaultASRModel{t.Fatal("default model",first,e)}
 if _,e=s.db.Exec("UPDATE ai_jobs SET model=? WHERE device_id=? AND record_id=?",first,d,r);e!=nil{t.Fatal(e)}
 p.request("POST",path,map[string]string{"model":asrOptions[2].ID},"",true,nil,200)
 selected,e:=s.selectedASR("");if e!=nil||selected!=asrOptions[2].ID{t.Fatal("saved model",selected,e)}
 pinned,e:=b.modelForASR(w);if e!=nil||pinned!=first{t.Fatal("active model changed",pinned,e)}
}
