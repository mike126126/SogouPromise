package main

import (
 "bytes"
 "net/http/httptest"
 "testing"
)

func TestProductionDevicePhotos(t *testing.T) {
 for _, name := range []string{"device-e1.webp", "device-e2.webp"} {
  t.Run(name, func(t *testing.T) {
   expected, err := productionShell.ReadFile("pwa_app/"+name)
   if err != nil { t.Fatal(err) }
   if len(expected)<12 || string(expected[:4])!="RIFF" || string(expected[8:12])!="WEBP" { t.Fatal("not a WebP product asset") }
   w:=httptest.NewRecorder()
   serveProductionShell(w,httptest.NewRequest("GET","/"+name,nil))
   if w.Code!=200 || w.Header().Get("Content-Type")!="image/webp" || !bytes.Equal(w.Body.Bytes(),expected) {
    t.Fatalf("product image response mismatch: status=%d, type=%q",w.Code,w.Header().Get("Content-Type"))
   }
  })
 }
}
