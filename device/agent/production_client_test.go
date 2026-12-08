package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestPublicOriginUsesVerifiedPublicRoots(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	m := &managedService{root: dir, ctx: context.Background()}
	token := strings.Repeat("a", 64)
	c, e := m.previewClient("https://records.example.com", token)
	if e != nil {
		t.Fatal(e)
	}
	defer c.close()
	tr := c.client.Transport.(*http.Transport)
	if tr.TLSClientConfig.RootCAs == nil || tr.TLSClientConfig.InsecureSkipVerify || tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.Fatal("public TLS trust weakened")
	}
	// No plaintext fallback and no alternate root CA on public domains.
	if _, e = m.previewClient("http://records.example.com", token); e == nil {
		t.Fatal("plaintext accepted")
	}
	if _, e = m.previewClient("https://192.168.1.50:18443", token); e == nil {
		t.Fatal("preview root CA check skipped")
	}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer ts.Close()
	custom, e := m.previewClient(ts.URL, token)
	if e != nil {
		t.Fatal(e)
	}
	defer custom.close()
	if _, err := custom.client.Get(ts.URL); err == nil {
		t.Fatal("untrusted server accepted by public root pool")
	}
	if len(publicRootPEM) < 10000 {
		t.Fatal("embedded certificate roots missing")
	}
	if got := pairStartMessage(&pairHTTPError{503}); !strings.Contains(got, "503") {
		t.Fatal(got)
	}
}
