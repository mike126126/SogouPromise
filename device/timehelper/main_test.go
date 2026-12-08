package main
import("testing";"time";"encoding/binary";"errors")
func TestDecode(t *testing.T){
 p:=make([]byte,48);p[0]=0x24;p[1]=2;sent:=[]byte{1,2,3,4,5,6,7,8};copy(p[24:32],sent)
 stamp:=uint32(time.Date(2026,12,6,0,0,0,0,time.UTC).Unix()+ntpEpoch)
 binary.BigEndian.PutUint32(p[32:36],stamp);binary.BigEndian.PutUint32(p[40:44],stamp)
 if x,e:=decodeReply(p,sent);e!=nil||x.Year()!=2026{t.Fatal(x,e)}
 for _,i:=range []int{0,1,24,32,40}{q:=append([]byte{},p...);q[i]=0;if _,e:=decodeReply(q,sent);e==nil{t.Fatal("accepted bad field",i)}}
 binary.BigEndian.PutUint32(p[40:44],uint32(ntpEpoch))
 if _,e:=decodeReply(p,sent);e==nil{t.Fatal("accepted epoch")}
}
func TestConsensus(t *testing.T){
 now:=time.Now();a:=sample{now,now,nil};b:=sample{now.Add(time.Second),now,nil}
 if _,e:=consensus(a,b,now);e!=nil{t.Fatal(e)}
 b.value=now.Add(10*time.Second);if _,e:=consensus(a,b,now);e==nil{t.Fatal("accepted disagree")}
 b.err=errors.New("offline");if _,e:=consensus(a,b,now);e==nil{t.Fatal("accepted failure")}
}
