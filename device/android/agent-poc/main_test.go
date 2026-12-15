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
