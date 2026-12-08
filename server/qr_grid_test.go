package main

import (
 "bytes"
 "fmt"
 "image"
 "image/color"
 "testing"

 qrcodegen "github.com/skip2/go-qrcode"
)

// Fixed seeds cover varied masks and binary payloads reproducibly. Every
// generated PNG must pass the exact-grid fallback AND the actual PWA decoder.
func TestE1QRGridRegression(t *testing.T) {
 for i := 0; i < 64; i++ {
  for _, version := range []int{1,2} {
   h := func(field string) string {
    return hashHex([]byte(fmt.Sprintf("E1 QR regression/%d/%d/%s", version,i,field)))
   }
   d := pairDescriptor{Version:version,Device:h("device")[:32],Nonce:h("nonce")[:32],Public:h("public"),Secret:h("secret")}
   if version==1 {d.LAN="http://192.168.1.11:18888"}
   txt,err := compactDescriptor(d)
   if err != nil {t.Fatal(err)}
   png,err := qrcodegen.Encode(txt,qrcodegen.Medium,224)
   if err != nil {t.Fatal(err)}
   img,_,err := image.Decode(bytes.NewReader(png))
   if err != nil {t.Fatal(err)}
   got,err := decodeE1Grid(img)
   if err != nil || got != txt {t.Fatalf("grid round trip v%d case %d: %v",version,i,err)}
   got,err = decodeQRImage(png)
   if err != nil || got != txt {t.Fatalf("PWA round trip v%d case %d: %v",version,i,err)}
  }
 }
 t.Log("PASS: 128 original E1 QR code bitmaps decoded by both direct grid and real PWA scanner")
 // Non-E1 QR codes are still rejected. Neither the original decode nor
 // the new grid fallback grants authentication on its own.
 raw,err := qrcodegen.Encode("not an E1 binding descriptor",qrcodegen.Medium,224)
 if err != nil {t.Fatal(err)}
 if _,err=decodeQRImage(raw);err==nil {t.Fatal("foreign QR accepted")}
 img,_,err:=image.Decode(bytes.NewReader(raw))
 if err != nil {t.Fatal(err)}
 if _,err=decodeE1Grid(img);err==nil {t.Fatal("foreign QR accepted by fallback")}
 colored:=image.NewRGBA(image.Rect(0,0,224,224))
 colored.SetRGBA(0,0,color.RGBA{R:255,A:255})
 if _,err=decodeE1Grid(colored);err==nil {t.Fatal("invalid raster accepted")}
 if _,err=decodeE1Grid(image.NewGray(image.Rect(0,0,224,224)));err==nil {t.Fatal("blank raster accepted")}
}
