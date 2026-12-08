package main

import (
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestServerConfigChangeWithoutReinstall(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 audio:=filepath.Join(dir,"local-audio.fixture")
 if e:=os.WriteFile(audio,[]byte("untouched"),0600);e!=nil{t.Fatal(e)}
 a,e:=setServerConfig(dir,"https://Example.com:443/");if e!=nil||a.Origin!="https://example.com"{t.Fatalf("config: %v",e)}
 disk,e:=loadServerConfig(dir);if e!=nil||disk!=a{t.Fatal("config did not persist")}
 b:=savedBinding{Device:strings.Repeat("a",32),Origin:a.Origin,Token:strings.Repeat("b",64),Generation:a.Generation}
 if e=bindingMatchesConfig(dir,b);e!=nil{t.Fatal(e)}
 same,e:=setServerConfig(dir,"https://example.com/");if e!=nil||same!=a{t.Fatal("same origin invalidated identity")}
 for _,bad:=range []string{"http://example.com","https://user@example.com","https://example.com/path","https://example.com?x","https://example.com#x","https://example.com:0","https://example.com:65536","https://foo bar","https://example.com:"}{
  if _,e=setServerConfig(dir,bad);e==nil{t.Fatalf("accepted invalid origin %q",bad)}
 }
 c,e:=setServerConfig(dir,"https://new.example.com");if e!=nil||c.Generation==a.Generation{t.Fatal("generation did not change")}
 if e=bindingMatchesConfig(dir,b);e==nil{t.Fatal("old token accepted at new server")}
 again,e:=setServerConfig(dir,a.Origin);if e!=nil||again.Generation==a.Generation{t.Fatal("old generation revived")}
 if e=bindingMatchesConfig(dir,b);e==nil{t.Fatal("old binding revived")}
 got,e:=os.ReadFile(audio);if e!=nil||string(got)!="untouched"{t.Fatal("local recording changed")}
 t.Log("PASS: persistent independently editable HTTPS origin; invalid input unchanged; old binding cannot revive; local data untouched")
}
func TestServerPairQRAndOrigin(t *testing.T){
 ch,e:=createChallenge(strings.Repeat("a",32),"",time.Now());if e!=nil{t.Fatal(e)}
 code,e:=compactDescriptor(ch.descriptor);if e!=nil||!strings.HasPrefix(code,"E1P2:")||len(code)!=133{t.Fatal("wrong v2 QR")}
 d,e:=expandDescriptor(code);if e!=nil||d!=ch.descriptor||d.LAN!=""{t.Fatal("QR roundtrip failed")}
 p:=pairPayload{"https://example.com",strings.Repeat("b",64),d.Device,d.Nonce,time.Now().Add(time.Minute).Unix()}
 env,e:=sealPair(d,p);if e!=nil{t.Fatal(e)}
 opened,e:=ch.open(env,time.Now());if e!=nil||opened!=p{t.Fatal("could not decrypt matching server grant")}
 if _,e=ch.open(env,time.Now());e==nil{t.Fatal("accepted replay")}
}
