package main
import("os";"path/filepath";"strings";"testing";"time")
func TestLiveRecorderLease(t *testing.T){
 c:=newLiveControl();now:=time.Now()
 h:=func(n int64,s string,at time.Time){t.Helper();if e:=c.update(recordHeartbeat{"ui",n,s},at);e!=nil{t.Fatal(e)}}
 check:=func(at time.Time,want string,ok bool){t.Helper();s,b:=c.recorder(at);if s!=want||b!=ok{t.Fatalf("state=%s allowed=%t want %s %t",s,b,want,ok)}}
 check(now,"unknown",false)
 for i:=int64(1);i<=7;i++{h(i,"idle",now.Add(time.Duration(i-1)*time.Second))}
 check(now.Add(6*time.Second),"idle",true)
 h(8,"recording",now.Add(7*time.Second));check(now.Add(7*time.Second),"recording",false)
 h(7,"idle",now.Add(7*time.Second));check(now.Add(7*time.Second),"recording",false)
 h(9,"paused",now.Add(8*time.Second));check(now.Add(8*time.Second),"paused",false)
 h(10,"saving",now.Add(9*time.Second));check(now.Add(9*time.Second),"saving",false)
 for i:=int64(11);i<=17;i++{h(i,"idle",now.Add(time.Duration(i-1)*time.Second))}
 check(now.Add(16*time.Second),"idle",true)
 check(now.Add(20*time.Second),"unknown",false)
 h(18,"idle",now.Add(21*time.Second));check(now.Add(21*time.Second),"saving",false)
 t.Log("PASS: recording, paused, saving, stale or reordered heartbeat cannot grant upload; idle lease must settle")
}
func TestLiveQueueNewOnlyDurabilityAndMemo(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 b:=managedDisk{Version:1,Origin:"https://192.168.1.10:18443",Device:strings.Repeat("a",32),Generation:strings.Repeat("b",32)}
 now:=time.Now().UnixNano()
 d:=&liveDisk{1,b.Origin,b.Generation,now,map[int64]bool{1:true},map[string]bool{"/old.mp3":true},false,state{schema,b.Device,map[string]*record{}},true}
 mk:=func(n int64,key,path string,typ int)*record{
  r:=&record{ID:strings.Repeat(key,64),OEMID:n,Type:typ,Created:"2026-12-07",Indexed:true,MP3:&asset{Path:path+".mp3",Size:100,Modified:now+1,Present:true,Status:"stable_candidate"}}
  if typ!=7{r.WAV=&asset{Path:path+".wav",Size:200,Modified:now+1,Present:true,Status:"stable_candidate"}}
  return r
 }
 old:=mk(1,"1","/history",1);reuse:=mk(7,"2","/old",1);a:=mk(2,"3","/a",1);memo:=mk(3,"4","/memo",7);z:=mk(4,"5","/z",3)
 seen:=&state{schema,b.Device,map[string]*record{old.ID:old,reuse.ID:reuse,a.ID:a,memo.ID:memo,z.ID:z}}
 v,changed,blocked:=liveSelect(d,seen);if !changed||blocked!=0||len(v.Records)!=3||len(d.Queue.Records)!=3{t.Fatal("history exclusion or live multi-record failed")}
 a.MP3.SHA256=strings.Repeat("c",64);a.MP3.ConfirmedOffset=a.MP3.Size;a.MP3.Receipt=strings.Repeat("d",64)
 if p:=plan(v);len(p)!=3||p[0].Format!="mp3"||p[1].Format!="mp3"||p[2].Format!="wav"{t.Fatal("global priority failed")}
 path:=filepath.Join(dir,"queue.json");if e:=liveSave(path,d);e!=nil{t.Fatal(e)}
 loaded,e:=liveLoad(path,b);if e!=nil||!verified(loaded.Queue.Records[a.ID].MP3){t.Fatal("durable receipt failed",e)}
 loaded.History=true;v,changed,_=liveSelect(loaded,seen);if !changed||len(v.Records)!=5{t.Fatal("explicit history consent failed")}
 loaded.Queue.Records[z.ID].Note="source_changed";v,_,blocked=liveSelect(loaded,seen)
 if v.Records[z.ID]!=nil||blocked!=1{t.Fatal("changed source not quarantined")}
 t.Log("PASS: three new recordings including memo, old row/path excluded, MP3 priority, saved receipt, explicit historical opt-in")
}

// Reproduce E1 wall-clock rollback across reboot: baseline is at 10:17,
// but newly recorded files can have mtimes at 10:12. Never admit old IDs,
// reused baseline paths or incomplete/ambiguous pairs as a workaround.
func TestLiveClockRollbackKeepsHistoryExcluded(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 b:=managedDisk{Version:1,Origin:"https://192.168.1.10:18443",Device:strings.Repeat("a",32),Generation:strings.Repeat("b",32)}
 start:=time.Date(2026,12,7,2,17,27,0,time.UTC).UnixNano()
 earlier:=start-int64(5*time.Minute)
 d:=&liveDisk{1,b.Origin,b.Generation,start,map[int64]bool{1:true,45:true},map[string]bool{"/old.mp3":true,"/old.wav":true},false,state{schema,b.Device,map[string]*record{}},true}
 mk:=func(id int64,key,path string)*record{return &record{ID:strings.Repeat(key,64),OEMID:id,Type:1,Created:"2026-12-07",Indexed:true,MP3:&asset{Path:path+".mp3",Size:100,Modified:earlier,Present:true,Status:"stable_candidate"},WAV:&asset{Path:path+".wav",Size:200,Modified:earlier,Present:true,Status:"stable_candidate"}}}
 a,c:=mk(46,"a","/test46"),mk(47,"b","/test47")
 old,gap,reused:=mk(45,"c","/oldrow"),mk(44,"d","/gap"),mk(48,"e","/old")
 incomplete:=mk(49,"f","/partial");incomplete.WAV=nil
 observing:=mk(50,"0","/busy");observing.MP3.Status="observing"
 seen:=&state{schema,b.Device,map[string]*record{}}
 for _,r:=range []*record{a,c,old,gap,reused,incomplete,observing}{seen.Records[r.ID]=r}
 view,changed,stats:=liveSelectDetailed(d,seen)
 if !changed||len(view.Records)!=3||len(d.Queue.Records)!=3||stats.ClockEarlier!=3||stats.Historical!=3||stats.Blocked!=0||stats.Observing!=1{t.Fatalf("unexpected admission: %+v",stats)}
 path:=filepath.Join(dir,"queue.json");if e:=liveSave(path,d);e!=nil{t.Fatal(e)}
 restored,e:=liveLoad(path,b);if e!=nil||restored.History||len(restored.Queue.Records)!=3{t.Fatal("durable queue or history policy failed",e)}
 if next,changed,n:=liveSelect(restored,seen);changed||len(next.Records)!=3||n!=0{t.Fatal("resume changed admission or duplicated queue")}
 t.Log("PASS: two post-baseline recordings survive earlier wall-clock mtime and reboot; old IDs/paths, missing formats and observing audio excluded")
}

func TestFeedbackPrimaryOnlyAndExplicitOriginal(t *testing.T){
 a:=&asset{Path:"/x.mp3",Present:true,Size:100,Status:"stable_candidate",SHA256:strings.Repeat("a",64),ConfirmedOffset:100,Receipt:"verified"}
 w:=&asset{Path:"/x.wav",Present:true,Size:200,Status:"stable_candidate"}
 r:=&record{ID:strings.Repeat("a",64),OEMID:8,Type:1,Created:"2026-12-07",Name:"正式录音",Indexed:true,MP3:a,WAV:w}
 s:=&state{schema,strings.Repeat("b",32),map[string]*record{r.ID:r}}
 d:=&liveDisk{Queue:*s,History:true}
 if !liveComplete(r)||!liveFullyComplete(d,r)||len(plan(liveTransferView(d,s)))!=0{t.Fatal("default must not send optional original")}
 d.BackupOriginal=true
 if liveFullyComplete(d,r)||len(plan(liveTransferView(d,s)))!=1{t.Fatal("optional original not queued")}
 r.MP3=nil
 if liveAdmission(d,r,0)!="eligible"||len(plan(liveTransferView(d,s)))!=1{t.Fatal("single WAV primary blocked")}
}
