package main

import (
 "strings"
 "testing"
 "time"
)

func TestRound3MissingQueueNotRecording(t *testing.T){
 id:=strings.Repeat("a",64)
 queue:=&liveDisk{Queue:state{schema,strings.Repeat("b",32),map[string]*record{id:{ID:id,OEMID:1,Name:"missing",MP3:&asset{Path:"/missing.mp3",Size:2}}}}}
 seen:=&state{schema,queue.Queue.DeviceID,map[string]*record{}}
 got:=makeDeviceLibrary(seen,queue,remoteFileCache{})
 if !got.Ready||len(got.Items)!=0||queue.Queue.Records[id]==nil{t.Fatal("missing item masqueraded as recording or queue erased")}
 seen.Records[id]=&record{ID:id,OEMID:1,Name:"local",Indexed:true,MP3:&asset{Path:"/local.mp3",Size:2,Present:true}}
 got=makeDeviceLibrary(seen,nil,remoteFileCache{})
 if !got.Ready||len(got.Items)!=1||!got.Items[0].Local{t.Fatal("unbound local view lost")}
}
func TestRound3PreviewEpoch(t *testing.T){
 c:=newLiveControl()
 if e:=c.update(recordHeartbeat{"a",1,"recording"},time.Now());e!=nil{t.Fatal(e)}
 first,ok:=c.previewSession();if !ok{t.Fatal("recording not detected")}
 _=c.update(recordHeartbeat{"a",2,"recording"},time.Now())
 next,ok:=c.previewSession();if !ok||next!=first{t.Fatal("heartbeat reset recording")}
 _=c.update(recordHeartbeat{"a",3,"paused"},time.Now())
 if _,ok=c.previewSession();ok{t.Fatal("paused preview allowed")}
 _=c.update(recordHeartbeat{"a",4,"recording"},time.Now())
 next,ok=c.previewSession();if !ok||next==first{t.Fatal("stale preview could cross pause")}
}
