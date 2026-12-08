package main
import(
 "encoding/base64"
 "encoding/binary"
 "encoding/hex"
 "errors"
 "net"
 "net/url"
 "strconv"
)
func compactDescriptor(d pairDescriptor)(string,error){
 if !validDescriptor(d){return "",errors.New("invalid descriptor")}
 b:=make([]byte,0,102)
 for _,h:=range []string{d.Device,d.Nonce,d.Public,d.Secret}{v,_:=hex.DecodeString(h);b=append(b,v...)}
 if d.Version==2{return "E1P2:"+base64.RawURLEncoding.EncodeToString(b),nil}
 u,_:=url.Parse(d.LAN);ip:=net.ParseIP(u.Hostname()).To4();p,e:=strconv.ParseUint(u.Port(),10,16);if e!=nil||p==0{return "",errors.New("invalid port")}
 b=append(b,ip...);b=binary.BigEndian.AppendUint16(b,uint16(p))
 return "E1P1:"+base64.RawURLEncoding.EncodeToString(b),nil
}
func expandDescriptor(s string)(pairDescriptor,error){
 var d pairDescriptor
 if len(s)==133&&s[:5]=="E1P2:"{
  b,e:=base64.RawURLEncoding.Strict().DecodeString(s[5:]);if e!=nil||len(b)!=96{return d,errors.New("invalid QR payload")}
  d=pairDescriptor{2,hex.EncodeToString(b[:16]),hex.EncodeToString(b[16:32]),hex.EncodeToString(b[32:64]),hex.EncodeToString(b[64:96]),""}
  if !validDescriptor(d){return pairDescriptor{},errors.New("invalid QR descriptor")};return d,nil
 }
 if len(s)!=141||s[:5]!="E1P1:"{return d,errors.New("not an E1 pairing QR")}
 b,e:=base64.RawURLEncoding.Strict().DecodeString(s[5:]);if e!=nil||len(b)!=102{return d,errors.New("invalid QR payload")}
 p:=binary.BigEndian.Uint16(b[100:]);if p==0{return d,errors.New("invalid QR port")}
 d=pairDescriptor{1,hex.EncodeToString(b[:16]),hex.EncodeToString(b[16:32]),hex.EncodeToString(b[32:64]),hex.EncodeToString(b[64:96]),"http://"+net.JoinHostPort(net.IP(b[96:100]).String(),strconv.Itoa(int(p)))}
 if !validDescriptor(d){return pairDescriptor{},errors.New("invalid QR descriptor")};return d,nil
}
