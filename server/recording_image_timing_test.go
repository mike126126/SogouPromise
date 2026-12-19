package main
import "testing"
func TestCalibratedImageOffsets(t *testing.T){
 p:=[]imageDocumentPage{{Ordinal:0,Relative:"2026.12/12.19/20261219_215244_593_rec.jpg"},{Ordinal:1,Relative:"2026.12/12.19/20261219_215253_474_rec.jpg"}}
 for _,marks:=range [][]int64{{8593,17474},{8,17},{8593000,17474000}}{
  got,source:=calibratedImageOffsets("20261219_215236_interview.wav",24000,p,marks)
  if len(got)!=2||source==""||*got[0]<8000||*got[0]>9000||*got[1]<17000||*got[1]>18000{t.Fatal(got,source)}
 }
 for _,marks:=range [][]int64{{0,0},{8593,29999},{8593,200},{-1,17000}}{if got,_:=calibratedImageOffsets("20261219_215236_interview.wav",24000,p,marks);got!=nil{t.Fatal("uncorroborated time accepted",marks)}}
 if got,_:=calibratedImageOffsets("unknown.wav",24000,p,[]int64{8593,17474});got!=nil{t.Fatal("missing original clock accepted")}
 if got,_:=calibratedImageOffsets("20261219_215236_interview.wav",1000,p,[]int64{8593,17474});got!=nil{t.Fatal("beyond duration")}
}
