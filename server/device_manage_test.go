package main
import(
 "os"
 "strings"
 "testing"
 "time"
)
func TestDeviceSelfLifecycleAndCancellation(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 s,e:=openStore(dir);if e!=nil{t.Fatal(e)};defer s.close()
 if e=s.setAdmin(testUser,testPass,false);e!=nil{t.Fatal(e)}
 a:=makeTestAPI(t,s);defer a.close();a.login(testPass)
 d1,d2:=strings.Repeat("1",32),strings.Repeat("2",32)
 tok1,_:=a.pair(d1);tok2,_:=a.pair(d2)
 data:=fixture(12345,0x77);asset:=uploadIdentity{1,d1,strings.Repeat("c",64),"mp3",int64(len(data)),hashHex(data)}
 var receipt uploadReply
 a.call("/v1/uploads/status",asset,tok1,false,false,200,nil)
 a.call("/v1/uploads/chunk",uploadChunk{asset,0,hashHex(data),data},tok1,false,false,200,nil)
 a.call("/v1/uploads/commit",asset,tok1,false,false,200,&receipt)
 if !receipt.Verified||!validHex(receipt.Receipt,32){t.Fatal("synthetic asset not committed")}
 a.call("/v2/device/status",deviceSelfRequest{d1},tok2,false,false,401,nil)
 a.call("/v2/device/status",deviceSelfRequest{d1},tok1,false,false,200,nil)
 a.call("/v2/device/unbind",deviceSelfRequest{d1},tok2,false,false,401,nil)
 a.call("/v2/device/unbind",deviceSelfRequest{d1},tok1,false,false,200,nil)
 a.call("/v2/device/status",deviceSelfRequest{d1},tok1,false,false,401,nil)
 a.call("/v2/device/status",deviceSelfRequest{d2},tok2,false,false,200,nil)
 newToken,_:=a.pair(d1)
 var preserved uploadReply
 a.call("/v1/uploads/status",asset,newToken,false,false,200,&preserved)
 if preserved.Receipt!=receipt.Receipt||!verifyObject(s.objectPath(asset),asset.Bytes,asset.SHA){t.Fatal("device unbind or rebind destroyed recording")}
 a.call("/v2/device/status",deviceSelfRequest{d1},tok1,false,false,401,nil)
 a.call("/v2/device/status",deviceSelfRequest{d1},newToken,false,false,200,nil)
 ch,e:=createChallenge(strings.Repeat("a",32),"",time.Now());if e!=nil{t.Fatal(e)}
 d:=ch.descriptor;poll:=strings.Repeat("b",64)
 start:=pairStart{d.Device,d.Nonce,d.Public,hashHex([]byte(d.Secret)),hashHex([]byte(poll))}
 a.call("/v2/pair/start",start,"",false,false,200,nil)
 a.call("/v2/pair/cancel",pairPoll{d.Nonce,d.Secret},"",false,false,403,nil)
 a.call("/v2/pair/cancel",pairPoll{d.Nonce,poll},"",false,false,200,nil)
 a.call("/v2/pair/poll",pairPoll{d.Nonce,poll},"",false,false,403,nil)
 t.Log("PASS: device self-status/unbind, cross-device isolation, same identity rebind, old token rejected, QR cancellation")
}
