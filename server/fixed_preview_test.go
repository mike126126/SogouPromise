package main

import(
 "bytes"
 "crypto/tls"
 "crypto/x509"
 "encoding/json"
 "net"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"
 "time"
)

func TestFixedPreviewReuseIdentityAndTLS(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 mac:="192.168.55.183"
 id,created,e:=loadOrCreateFixedIdentity(dir,mac,true);if e!=nil||!created{t.Fatalf("first identity: %v",e)}
 cert,root,e:=validateFixedIdentity(id,mac,time.Now());if e!=nil{t.Fatal(e)}
 if root.NotAfter.Sub(time.Now())<89*24*time.Hour{t.Fatal("unexpected certificate lifetime")}
 file:=filepath.Join(dir,"fixed-identity.json")
 before,e:=os.ReadFile(file);if e!=nil{t.Fatal(e)}
 id2,created,e:=loadOrCreateFixedIdentity(dir,mac,false);if e!=nil||created||id2.Password!=id.Password||!bytes.Equal(id2.Key,id.Key)||!bytes.Equal(id2.CA,id.CA)||!bytes.Equal(id2.Chain,id.Chain){t.Fatal("identity did not persist")}
 after,e:=os.ReadFile(file);if e!=nil||!bytes.Equal(before,after){t.Fatal("identity changed on reopen")}
 if _,_,e=validateFixedIdentity(id2,"192.168.55.184",time.Now());e==nil{t.Fatal("accepted changed address")}
 if _,_,e=validateFixedIdentity(id2,mac,root.NotAfter.Add(time.Second));e==nil{t.Fatal("accepted expired certificate")}
 if e=fixedWriteOnce(filepath.Join(dir,"ca.pem"),id.CA);e!=nil{t.Fatal(e)}
 if e=fixedWriteOnce(filepath.Join(dir,"ca.pem"),id2.CA);e!=nil{t.Fatal(e)}
 if e=fixedWriteOnce(filepath.Join(dir,"ca.pem"),[]byte("unexpected"));e==nil{t.Fatal("overwrote saved CA")}
 // Real verified TLS on loopback; ServerName is the stored private LAN IP.
 ts:=httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Write([]byte("ok"))}))
 ts.TLS=&tls.Config{Certificates:[]tls.Certificate{cert},MinVersion:tls.VersionTLS12};ts.StartTLS();defer ts.Close()
 roots:=x509.NewCertPool();roots.AddCert(root)
 d:=&net.Dialer{Timeout:2*time.Second}
 c:=&http.Client{Transport:&http.Transport{TLSClientConfig:&tls.Config{RootCAs:roots,ServerName:mac,MinVersion:tls.VersionTLS12},DialContext:d.DialContext},Timeout:3*time.Second}
 defer c.CloseIdleConnections()
 r,e:=c.Get(ts.URL);if e!=nil{t.Fatal(e)};r.Body.Close();if r.StatusCode!=200{t.Fatal("TLS status")}
 // One trust identity is used on both launches, with no private CA key persisted.
 var saved map[string]json.RawMessage
 if e=json.Unmarshal(before,&saved);e!=nil||len(saved)!=7||saved["leaf_key_pem"]==nil{t.Fatal("unexpected identity fields")}
 t.Log("PASS: same CA, TLS leaf, port, password after reopen; wrong IP, expired CA and corrupted export refused")
}

func TestFixedPreviewPersistentAdminAndDevices(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 id,_,e:=loadOrCreateFixedIdentity(dir,"192.168.55.183",true);if e!=nil{t.Fatal(e)}
 path:=filepath.Join(dir,"db")
 s,e:=openStore(path);if e!=nil{t.Fatal(e)}
 defer func(){if s!=nil{s.close()}}()
 if e=s.setAdmin(fixtureAdmin,id.Password,false);e!=nil{t.Fatal(e)}
 a:=makeTestAPI(t,s)
 a.login(id.Password)
 tok,_:=a.pair("1234567890abcdef1234567890abcdef")
 a.close();s.close();s=nil
 id2,created,e:=loadOrCreateFixedIdentity(dir,id.MacIP,false);if e!=nil||created{t.Fatal("recreated identity")}
 s,e=openStore(path);if e!=nil{t.Fatal(e)};if e=s.assertWAL();e!=nil{t.Fatal(e)}
 if !s.checkPassword(fixtureAdmin,id2.Password){t.Fatal("lost password")}
 a=makeTestAPI(t,s);defer a.close();a.login(id2.Password)
 a.call("/v2/device/status",deviceSelfRequest{"1234567890abcdef1234567890abcdef"},tok,false,false,200,nil)
 t.Log("PASS: stable credentials and device binding after SQLite reopen")
}
