package main

import (
 "crypto/aes"
 "crypto/cipher"
 "crypto/ecdh"
 "crypto/hmac"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net"
 "net/url"
 "time"
)

// QR descriptor is displayed only during a user-initiated pairing session.
// The LAN relay transports ciphertext only; the server never calls the LAN address.
type pairDescriptor struct{
 Version int `json:"version"`
 Device string `json:"device_id"`
 Nonce string `json:"nonce"`
 Public string `json:"public_key"`
 Secret string `json:"secret"`
 LAN string `json:"lan_origin"`
}
type pairEnvelope struct{
 Public string `json:"ephemeral_public_key"`
 IV string `json:"iv"`
 Ciphertext string `json:"ciphertext"`
}
type pairPayload struct{
 Origin string `json:"server_origin"`
 Grant string `json:"grant"`
 Device string `json:"device_id"`
 Nonce string `json:"nonce"`
 Expires int64 `json:"expires"`
}
type pairChallenge struct{
 descriptor pairDescriptor
 key *ecdh.PrivateKey
 expires time.Time
 accepted bool
}
func validOrigin(raw string)bool{
 u,e:=url.Parse(raw);return e==nil&&u.Scheme=="https"&&u.Hostname()!=""&&u.User==nil&&u.Path==""&&u.RawQuery==""&&u.Fragment==""
}
func validDescriptor(d pairDescriptor)bool{
 if d.Device==importNamespace{return false}
 if d.Version==2{return d.LAN==""&&validHex(d.Device,16)&&validHex(d.Nonce,16)&&validHex(d.Public,32)&&validHex(d.Secret,32)}
 u,e:=url.Parse(d.LAN)
 if e!=nil||u.Scheme!="http"||u.User!=nil||u.Port()==""||u.Path!=""||u.RawQuery!=""||u.Fragment!=""{return false}
 ip:=net.ParseIP(u.Hostname())
 return d.Version==1&&validHex(d.Device,16)&&validHex(d.Nonce,16)&&validHex(d.Public,32)&&validHex(d.Secret,32)&&ip!=nil&&ip.To4()!=nil&&ip.IsPrivate()
}
func createChallenge(device,lan string,now time.Time)(*pairChallenge,error){
 k,e:=ecdh.X25519().GenerateKey(rand.Reader);if e!=nil{return nil,e}
 nonce,e:=randomHex(16);if e!=nil{return nil,e}
 secret,e:=randomHex(32);if e!=nil{return nil,e}
 version:=1;if lan==""{version=2}
 d:=pairDescriptor{version,device,nonce,hex.EncodeToString(k.PublicKey().Bytes()),secret,lan}
 if !validDescriptor(d){return nil,errors.New("invalid local pair descriptor")}
 return &pairChallenge{descriptor:d,key:k,expires:now.Add(5*time.Minute)},nil
}
func pairAEAD(priv *ecdh.PrivateKey,public string,d pairDescriptor)(cipher.AEAD,[]byte,error){
 b,e:=hex.DecodeString(public);if e!=nil{return nil,nil,e}
 peer,e:=ecdh.X25519().NewPublicKey(b);if e!=nil{return nil,nil,e}
 shared,e:=priv.ECDH(peer);if e!=nil{return nil,nil,e}
 salt,e:=hex.DecodeString(d.Secret);if e!=nil{return nil,nil,e}
 // RFC5869 extract + single 32-byte expand block. Domain-separated by descriptor.
 extract:=hmac.New(sha256.New,salt);extract.Write(shared)
 aad,e:=json.Marshal(d);if e!=nil{return nil,nil,e}
 expand:=hmac.New(sha256.New,extract.Sum(nil));expand.Write([]byte("sogou-e1-pair-v1\x00"));expand.Write(aad);expand.Write([]byte{1})
 block,e:=aes.NewCipher(expand.Sum(nil));if e!=nil{return nil,nil,e}
 a,e:=cipher.NewGCM(block);return a,aad,e
}
func sealPair(d pairDescriptor,p pairPayload)(pairEnvelope,error){
 var out pairEnvelope
 if !validDescriptor(d)||!validOrigin(p.Origin)||p.Device!=d.Device||p.Nonce!=d.Nonce||!validHex(p.Grant,32){return out,errors.New("invalid pair data")}
 k,e:=ecdh.X25519().GenerateKey(rand.Reader);if e!=nil{return out,e}
 a,aad,e:=pairAEAD(k,d.Public,d);if e!=nil{return out,e}
 raw,e:=json.Marshal(p);if e!=nil{return out,e}
 iv:=make([]byte,a.NonceSize());if _,e=rand.Read(iv);e!=nil{return out,e}
 return pairEnvelope{hex.EncodeToString(k.PublicKey().Bytes()),hex.EncodeToString(iv),hex.EncodeToString(a.Seal(nil,iv,raw,aad))},nil
}
func(c *pairChallenge)open(env pairEnvelope,now time.Time)(pairPayload,error){
 var p pairPayload
 if c==nil||c.accepted||!now.Before(c.expires)||!validHex(env.Public,32)||!validHex(env.IV,12)||len(env.Ciphertext)>8192{return p,errors.New("expired or invalid pair envelope")}
 a,aad,e:=pairAEAD(c.key,env.Public,c.descriptor);if e!=nil{return p,e}
 iv,_:=hex.DecodeString(env.IV);box,e:=hex.DecodeString(env.Ciphertext);if e!=nil{return p,e}
 raw,e:=a.Open(nil,iv,box,aad);if e!=nil{return p,errors.New("pair envelope authentication failed")}
 if e=json.Unmarshal(raw,&p);e!=nil||p.Device!=c.descriptor.Device||p.Nonce!=c.descriptor.Nonce||!validOrigin(p.Origin)||!validHex(p.Grant,32)||p.Expires<=now.Unix()||p.Expires>now.Add(6*time.Minute).Unix(){return pairPayload{},errors.New("invalid pair payload")}
 c.accepted=true
 return p,nil
}
