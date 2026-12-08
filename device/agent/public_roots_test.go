package main

import (
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func TestEmbeddedMozillaRoots(t *testing.T) {
	raw := publicRootPEM
	count := 0
	for {
		b, remaining := pem.Decode(raw)
		if b == nil {
			break
		}
		if b.Type != "CERTIFICATE" {
			t.Fatal("unexpected embedded PEM block")
		}
		c, err := x509.ParseCertificate(b.Bytes)
		if err != nil || !c.IsCA {
			t.Fatalf("invalid public root: %v", err)
		}
		count++
		raw = remaining
	}
	if count < 100 {
		t.Fatalf("incomplete bundled public trust: %d roots", count)
	}
	if publicRootPool() == nil || publicRootPool() != publicRootPool() {
		t.Fatal("public root pool not available or not reused")
	}
}
