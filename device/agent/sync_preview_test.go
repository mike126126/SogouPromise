package main
import(
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)
func TestSyncPreviewDurabilityAndHistoricalIsolation(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 now:=time.Now().UnixNano()
 s:=&syncDisk{1,"https://192.168.1.10:18443",strings.Repeat("b",32),strings.Repeat("c",32),now,map[int64]bool{1:true},map[string]bool{"/old.mp3":true},state{schema,strings.Repeat("a",32),map[string]*record{}},"new"}
 mk:=func(id int64,key,path string)*record{
  return &record{ID:strings.Repeat(key,64),OEMID:id,Type:1,Created:"2026-12-07",Indexed:true,MP3:&asset{Path:path+".mp3",Size:100,Modified:now+1,Present:true,Status:"stable_candidate",SHA256:strings.Repeat("d",64)},WAV:&asset{Path:path+".wav",Size:200,Modified:now+1,Present:true,Status:"stable_candidate",SHA256:strings.Repeat("e",64)}}
 }
 old:=mk(1,"1","/historical");oldPath:=mk(9,"2","/old");r1:=mk(2,"3","/new1");r2:=mk(3,"4","/new2")
 seen:=&state{schema,s.Queue.DeviceID,map[string]*record{old.ID:old,oldPath.ID:oldPath,r1.ID:r1}}
 fresh,eligible,e:=syncReady(s,seen)
 if e!=nil||len(fresh)!=1||fresh[0]!=r1||len(eligible.Records)!=0{t.Fatal("historical exclusion failed")}
 r1.MP3.ConfirmedOffset=100;s.Queue.Records[r1.ID]=r1;s.Phase="checkpoint"
 if e=saveSync(dir,s);e!=nil{t.Fatal(e)}
 s,e=loadSync(dir);if e!=nil||s.Phase!="checkpoint"||s.Queue.Records[r1.ID].MP3.ConfirmedOffset!=100||!s.OldPaths["/old.mp3"]{t.Fatal("restart lost queue")}
 // A fresh process must observe unchanged files again; a saved receipt/offset
 // is not a license to ignore source stability.
 r1.MP3.Status="observing";seen.Records[r2.ID]=r2
 fresh,eligible,e=syncReady(s,seen)
 if e!=nil||len(fresh)!=1||fresh[0]!=r2||len(eligible.Records)!=0{t.Fatal("unstable source admitted")}
 r1.MP3.Status="stable_candidate"
 fresh,eligible,e=syncReady(s,seen)
 if e!=nil||len(eligible.Records)!=1{t.Fatal("stable restart source not admitted")}
 s.Queue.Records[r2.ID]=r2;eligible.Records[r2.ID]=r2
 s.Queue.Records[r1.ID].MP3.Receipt=strings.Repeat("f",64)
 c:=plan(eligible)
 if len(c)!=2||c[0].RecordID!=r2.ID||c[0].Format!="mp3"||c[1].Format!="wav"{t.Fatal("global MP3 priority lost")}
 third:=mk(4,"5","/new3");seen.Records[third.ID]=third
 if _,_,e=syncReady(s,seen);e==nil{t.Fatal("third sample admitted")}
 delete(seen.Records,third.ID)
 r1.MP3.Modified++
 if _,_,e=syncReady(s,seen);e==nil{t.Fatal("changed file admitted")}
 if e=os.WriteFile(filepath.Join(dir,"sync.json"),[]byte("invalid"),0600);e!=nil{t.Fatal(e)}
 if _,e=loadSync(dir);e==nil{t.Fatal("corrupt queue reset")}
 t.Log("PASS: durable baseline and offset, reobserve after restart, no old/third sample, global MP3 priority, changed file refused")
}
