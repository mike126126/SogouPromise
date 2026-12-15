package main

import (
 "strings"
 "testing"
)
func TestDurabilityAndAccess(t *testing.T){
 dir:=t.TempDir();s,e:=load(dir);if e!=nil{t.Fatal(e)}
 if s.Config.Engine!="local"||s.Config.Revision!=1{t.Fatal(s)}
 if handle(&s,dir,request{Op:"status"},2000).OK{t.Fatal("shell authorized")}
 if handle(&s,dir,request{Op:"test_enqueue",ID:"a"},1000).OK{t.Fatal("system UID write authorized")}
 for i:=0;i<2;i++{if !handle(&s,dir,request{Op:"test_enqueue",ID:"a"},0).OK{t.Fatal("enqueue")}}
 if len(s.Tasks)!=1{t.Fatal("duplicate")}
 if handle(&s,dir,request{Op:"test_config",Engine:"cloud",Revision:0},0).OK{t.Fatal("stale revision accepted")}
 if !handle(&s,dir,request{Op:"test_config",Engine:"cloud",Revision:1},0).OK{t.Fatal("config")}
 recovered,e:=load(dir);if e!=nil||len(recovered.Tasks)!=1||recovered.Config.Engine!="cloud"||recovered.Config.Revision!=2{t.Fatal(recovered,e)}
 if !handle(&recovered,dir,request{Op:"test_remove",ID:"a"},0).OK||len(recovered.Tasks)!=0{t.Fatal("remove")}
}
func TestProtocol(t *testing.T){
 for _,s:=range []string{"{\"op\":\"status\",\"extra\":1}\n",strings.Repeat("a",4097)+"\n","{} {}\n"}{
  var r request;if readFrame(strings.NewReader(s),&r)==nil{t.Fatal("invalid frame accepted")}
 }
 var r request;if e:=readFrame(strings.NewReader("{\"op\":\"status\"}\n"),&r);e!=nil||r.Op!="status"{t.Fatal(e,r)}
}

func TestRecordingRoutingAndRecovery(t *testing.T){
 dir:=t.TempDir();s,e:=load(dir);if e!=nil{t.Fatal(e)}
 fp:=strings.Repeat("a",64)
 offer:=request{Op:"record_offer",ID:"1797229322",Fingerprint:fp}
 if handle(&s,dir,offer,2000).OK||handle(&s,dir,offer,0).OK{t.Fatal("unauthorized offer")}
 if !handle(&s,dir,offer,1000).OK||!handle(&s,dir,offer,1000).OK||len(s.Recordings)!=1{t.Fatal("offer dedup")}
 if s.Recordings[0].Engine!="local"||s.Recordings[0].State!="pending_local"{t.Fatal(s)}
 conflict:=offer;conflict.Fingerprint=strings.Repeat("b",64)
 if handle(&s,dir,conflict,1000).OK{t.Fatal("identity conflict accepted")}
 if !handle(&s,dir,request{Op:"test_config",Engine:"cloud",Revision:1},0).OK{t.Fatal("config")}
 second:=request{Op:"record_offer",ID:"1797229323",Fingerprint:fp}
 if !handle(&s,dir,second,1000).OK||s.Recordings[1].State!="waiting_cloud"{t.Fatal("cloud routing")}
 done:=request{Op:"record_result",ID:offer.ID,Fingerprint:fp,Result:"local_done"}
 if !handle(&s,dir,done,1000).OK||!handle(&s,dir,done,1000).OK{t.Fatal("result dedup")}
 done.ID=second.ID
 if handle(&s,dir,done,1000).OK{t.Fatal("cloud task incorrectly completed as local")}
 recovered,e:=load(dir)
 if e!=nil||len(recovered.Recordings)!=2||recovered.Recordings[0].State!="local_done"||recovered.Recordings[1].State!="waiting_cloud"{t.Fatal(recovered,e)}
}
