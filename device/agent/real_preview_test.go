package main
import("os";"path/filepath";"strings";"testing";"time")
func TestRealSampleAdmissionExcludesHistorical(t *testing.T){
 root:=t.TempDir()
 old:=filepath.Join(root,"old.mp3");if e:=os.WriteFile(old,[]byte("historic"),0600);e!=nil{t.Fatal(e)}
 rows:=[]row{{ID:10,Type:1,Created:"history",Playback:old}}
 ids,paths,e:=newSampleBase(rows,root);if e!=nil{t.Fatal(e)}
 now:=time.Now()
 dev:=strings.Repeat("a",32);key:=strings.Repeat("b",64)
 mp:=&asset{Path:filepath.Join(root,"new.mp3"),Size:32,Modified:now.UnixNano(),Present:true,Status:"stable_candidate",SHA256:strings.Repeat("c",64)}
 wa:=&asset{Path:filepath.Join(root,"new.wav"),Size:32,Modified:now.UnixNano(),Present:true,Status:"stable_candidate",SHA256:strings.Repeat("d",64)}
 r:=&record{ID:key,OEMID:10,Created:"sample",Indexed:true,MP3:mp,WAV:wa}
 s:=&state{schema,dev,map[string]*record{key:r}}
 if v,e:=newSample(s,ids,paths,now);v!=nil||e!=nil{t.Fatal("historical ID admitted")}
 r.OEMID=11;mp.Path=old
 if v,e:=newSample(s,ids,paths,now);v!=nil||e!=nil{t.Fatal("historical path admitted")}
 mp.Path=filepath.Join(root,"new.mp3");wa.Status="writing"
 if v,e:=newSample(s,ids,paths,now);v!=nil||e!=nil{t.Fatal("active writer admitted")}
 wa.Status="stable_candidate"
 if v,e:=newSample(s,ids,paths,now);v!=r||e!=nil{t.Fatal("new completed pair rejected")}
 p:=realPrepared{"https://192.168.55.183:18443",strings.Repeat("f",32),*s}
 if a,e:=realAllowed(p);e!=nil||a.MP3.Record!=key||a.WAV.Format!="wav"{t.Fatal("invalid allowed pair")}
 r2:=*r;r2.ID=strings.Repeat("e",64);r2.OEMID=12;s.Records[r2.ID]=&r2
 if _,e:=newSample(s,ids,paths,now);e==nil{t.Fatal("multiple new pairs silently selected")}
 t.Log("PASS: old row/path, live file and ambiguous samples refused; one completed pair accepted")
}
