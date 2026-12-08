package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestWebInstallLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, e := openWebStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if s != nil {
			s.close()
		}
	}()
	s.storage, e = storagePolicyFromEnv()
	if e != nil {
		t.Fatal(e)
	}
	rt, e := newWebRuntime(s, "")
	if e != nil {
		t.Fatal(e)
	}
	origin := "https://record.example.com"
	request := func(method, path string, body any, originHeader string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, origin+path, bytes.NewReader(raw))
		r.TLS = nil
		r.RemoteAddr = "127.0.0.1:12345"
		// Reproduce BaoTa's default proxy, without X-Forwarded-Proto.
		r.Header.Set("X-Scheme", "https")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", originHeader)
		r.Header.Set("X-CSRF-Token", csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		rt.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/", nil, "", nil, ""); w.Code != 303 || w.Header().Get("Location") != "/setup" {
		t.Fatalf("initial redirect: %d", w.Code)
	}
	if w := request("GET", "/setup", nil, "", nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "setup.js") {
		t.Fatal("wizard not embedded")
	}
	if w := request("GET", "/setup", nil, "", nil, ""); !strings.Contains(w.Body.String(), `rel="icon"`) {
		t.Fatal("wizard favicon missing")
	}
	if w := request("GET", "/icon-192.png", nil, "", nil, ""); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Body.Len() < 100 {
		t.Fatal("wizard icon not accessible before installation")
	}
	if w := request("GET", "/providers.js", nil, "", nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "ProviderPanel") {
		t.Fatal("shared provider controls not available during setup")
	}
	if w := request("GET", "/v1/setup/status", nil, "", nil, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := request("POST", "/v1/setup/admin", loginRequest{testUser, testPass}, "https://evil.example", nil, ""); w.Code != 403 {
		t.Fatal("cross-origin setup accepted")
	}
	if w := request("POST", "/v1/setup/admin", loginRequest{testUser, "weak"}, origin, nil, ""); w.Code != 400 {
		t.Fatal("weak password accepted")
	}
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- request("POST", "/v1/setup/admin", loginRequest{testUser, testPass}, origin, nil, "").Code
		}()
	}
	wg.Wait()
	close(results)
	ok, conflict := 0, 0
	for c := range results {
		if c == 200 {
			ok++
		}
		if c == 409 {
			conflict++
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("parallel initialization: %d/%d", ok, conflict)
	}
	if w := request("GET", "/v1/setup/status", nil, "", nil, ""); w.Code != 409 {
		t.Fatal("setup not locked")
	}
	if w := request("POST", "/v1/setup/admin", loginRequest{"other", testPass}, origin, nil, ""); w.Code != 409 {
		t.Fatal("reinitialization accepted")
	}
	w := request("POST", "/v1/admin/login", loginRequest{testUser, testPass}, origin, nil, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	cookie := w.Result().Cookies()[0]
	csrf := decodeStageA[map[string]string](t, w.Body.Bytes())["csrf_token"]
	if w = request("GET", "/v1/admin/settings/providers", nil, "", cookie, ""); w.Code != 200 || !strings.Contains(w.Body.String(), defaultASRModel) {
		t.Fatal(w.Body.String())
	}
	if w = request("POST", "/v1/admin/settings/providers", webProviderRequest{Action: "unknown"}, origin, cookie, ""); w.Code != 403 {
		t.Fatal("missing CSRF allowed")
	}
	if w = request("POST", "/v1/admin/settings/providers", webProviderRequest{Action: "unknown"}, origin, cookie, csrf); w.Code != 400 {
		t.Fatalf("authenticated bad action: %d %s", w.Code, w.Body.String())
	}
	if w = request("POST", "/v1/uploads/status", nil, "", nil, ""); w.Code != 503 {
		t.Fatal("unverified storage allowed")
	}
	// A storage test does not configure storage, and no cloud credentials are needed.
	if w = request("POST", "/v1/admin/settings/providers", webProviderRequest{Action: "storage_test", Mode: "local"}, origin, cookie, csrf); w.Code != 200 {
		t.Fatalf("local test: %d %s", w.Code, w.Body.String())
	}
	if w = request("GET", "/v1/admin/settings/providers", nil, "", cookie, ""); !strings.Contains(w.Body.String(), `"storage_configured":false`) {
		t.Fatal("test unexpectedly saved storage")
	}
	if w = request("POST", "/v1/admin/settings/providers", webProviderRequest{Action: "storage_save", Mode: "local"}, origin, cookie, csrf); w.Code != 200 || !strings.Contains(w.Body.String(), `"storage_mode":"local"`) {
		t.Fatalf("local save: %d %s", w.Code, w.Body.String())
	}
	if w = request("POST", "/v1/uploads/status", nil, "", nil, ""); w.Code == 503 {
		t.Fatal("verified local storage did not enable upload API")
	}
	if w = request("POST", "/v1/admin/settings/providers", webProviderRequest{Action: "storage_save", Mode: "cloud"}, origin, cookie, csrf); w.Code != 409 {
		t.Fatal("storage target changed without migration")
	}
	// Synthetic SiliconFlow model lists; no provider calls or charged inference.
	catalogCalls := 0
	rt.lookupModels = func(_ context.Context, key, subtype string) ([]string, error) {
		catalogCalls++
		if key != "synthetic-model-key" {
			t.Fatal("wrong API key")
		}
		if subtype == "speech-to-text" {
			return []string{defaultASRModel, "XingChenAGI/XingChenASR-V3.2-Ultra"}, nil
		}
		return []string{"test/proofread", "test/summary"}, nil
	}
	models := webProviderRequest{Action: "ai_models", AIKey: "synthetic-model-key"}
	if w = request("POST", "/v1/admin/settings/providers", models, origin, cookie, csrf); w.Code != 200 || !strings.Contains(w.Body.String(), "test/summary") {
		t.Fatal("model catalogue retrieval", w.Body.String())
	}
	if rt.cfg.AIKey != "" || catalogCalls != 2 {
		t.Fatal("model list unexpectedly saved a key or queried wrong categories")
	}
	valid := webProviderRequest{Action: "ai_save", AIKey: models.AIKey, ASR: defaultASRModel, TextModel: "test/proofread", Consent: true}
	for _, tc := range []struct {
		name   string
		change func(*webProviderRequest)
		want   string
		calls  int
	}{
		{"asr missing", func(v *webProviderRequest) { v.ASR = "" }, "请选择语音识别模型", 0},
		{"asr unsupported", func(v *webProviderRequest) { v.ASR = "test/unsupported" }, "所选语音识别模型暂不受支持", 0},
		{"text missing", func(v *webProviderRequest) { v.TextModel = "" }, "请选择统一的文本处理模型", 0},
		{"conflicting legacy model", func(v *webProviderRequest) { v.Summary = "test/summary" }, "请选择统一的文本处理模型", 0},
		{"consent missing", func(v *webProviderRequest) { v.Consent = false }, "请勾选确认", 0},
		{"asr stale", func(v *webProviderRequest) { v.ASR = "FunAudioLLM/SenseVoiceSmall" }, "所选语音识别模型已不在", 2},
		{"text stale", func(v *webProviderRequest) { v.TextModel = "test/missing" }, "所选文本处理模型已不在", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := valid
			tc.change(&v)
			before := catalogCalls
			res := request("POST", "/v1/admin/settings/providers", v, origin, cookie, csrf)
			if res.Code != 400 || !strings.Contains(res.Body.String(), tc.want) || catalogCalls-before != tc.calls {
				t.Fatalf("invalid selection: %d %s calls=%d", res.Code, res.Body.String(), catalogCalls-before)
			}
			if rt.cfg.AIKey != "" {
				t.Fatal("invalid selection persisted key")
			}
		})
	}
	if w = request("POST", "/v1/admin/settings/providers", valid, origin, cookie, csrf); w.Code != 200 || !strings.Contains(w.Body.String(), `"ai_configured":true`) || strings.Contains(w.Body.String(), valid.AIKey) {
		t.Fatalf("valid AI save: %d %s", w.Code, w.Body.String())
	}
	if rt.cfg.ASR != valid.ASR || rt.cfg.Proofread != valid.TextModel || rt.cfg.Summary != valid.TextModel || s.phaseB.ai == nil {
		t.Fatal("model selection not persisted")
	}
	s.close()
	s = nil
	s, e = openWebStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	s.storage, e = storagePolicyFromEnv()
	if e != nil {
		t.Fatal(e)
	}
	rt, e = newWebRuntime(s, "")
	if e != nil {
		t.Fatal(e)
	}
	if rt.handler == nil || rt.handler.api.origin != origin {
		t.Fatal("installation state lost")
	}
	if rt.cfg.mode() != "local" || s.phaseB == nil {
		t.Fatal("local configuration lost on restart")
	}
	if rt.cfg.ASR != valid.ASR || rt.cfg.Proofread != valid.TextModel || rt.cfg.Summary != valid.TextModel || s.phaseB.ai == nil {
		t.Fatal("AI settings lost on restart")
	}
	if w = request("GET", "/v1/admin/settings/providers", nil, "", cookie, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"local_storage_available":true`) {
		t.Fatal("local marker or session lost", w.Body.String())
	}
	if w = request("POST", "/v1/setup/admin", loginRequest{testUser, testPass}, origin, nil, ""); w.Code != 409 {
		t.Fatal("setup reopened after restart")
	}
	s.close()
	s = nil
	if e = os.Remove(filepath.Join(dir, "app.sqlite")); e != nil {
		t.Fatal(e)
	}
	if lost, e := openWebStore(dir); e == nil {
		lost.close()
		t.Fatal("missing database recreated")
	}
}
func TestWebProviderEncryption(t *testing.T) {
	s, e := openWebStore(filepath.Join(t.TempDir(), "data"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	c := webProviderConfig{Access: "synthetic-access", Secret: "synthetic-secret", Bucket: "test-bucket", Prefix: "test-prefix", AIKey: "synthetic-ai-key", ASR: defaultASRModel}
	raw, e := encryptWebProviders(s, c)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(raw, []byte(c.Secret)) || bytes.Contains(raw, []byte(c.AIKey)) {
		t.Fatal("plaintext config")
	}
	if _, e = s.db.Exec("INSERT INTO web_provider_config VALUES(1,?)", raw); e != nil {
		t.Fatal(e)
	}
	got, e := loadWebProviders(s)
	if e != nil || got != c {
		t.Fatalf("encrypted roundtrip: %v", e)
	}
	if e = os.Remove(filepath.Join(s.root, "master.key")); e != nil {
		t.Fatal(e)
	}
	if _, e = loadWebProviders(s); e == nil {
		t.Fatal("missing key allowed")
	}
	if _, e = encryptWebProviders(s, c); e == nil {
		t.Fatal("missing encryption key recreated")
	}
}

func TestWebProxySchemeHeaders(t *testing.T) {
	for _, tc := range []struct {
		name              string
		remote            string
		forwarded, scheme []string
		want              int
	}{
		{"baota default", "127.0.0.1:12345", nil, []string{"https"}, 303},
		{"standard proxy", "127.0.0.1:12345", []string{"https"}, nil, 303},
		{"both consistent", "127.0.0.1:12345", []string{"https"}, []string{"https"}, 303},
		{"IPv6 loopback", "[::1]:12345", nil, []string{"https"}, 303},
		{"no scheme", "127.0.0.1:12345", nil, nil, 400},
		{"http on BaoTa", "127.0.0.1:12345", nil, []string{"http"}, 400},
		{"http on standard proxy", "127.0.0.1:12345", []string{"http"}, nil, 400},
		{"spoofed forwarded header", "127.0.0.1:12345", []string{"https"}, []string{"http"}, 400},
		{"spoofed scheme header", "127.0.0.1:12345", []string{"http"}, []string{"https"}, 400},
		{"duplicate header", "127.0.0.1:12345", []string{"https", "https"}, nil, 400},
		{"ambiguous scheme list", "127.0.0.1:12345", nil, []string{"https, http"}, 400},
		{"empty second header", "127.0.0.1:12345", []string{"https"}, []string{""}, 400},
		{"remote proxy spoofing", "192.0.2.1:12345", nil, []string{"https"}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := &webRuntime{}
			r := httptest.NewRequest("GET", "http://record.example.com/", nil)
			r.RemoteAddr = tc.remote
			for _, v := range tc.forwarded {
				r.Header.Add("X-Forwarded-Proto", v)
			}
			for _, v := range tc.scheme {
				r.Header.Add("X-Scheme", v)
			}
			w := httptest.NewRecorder()
			rt.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
			if tc.want == 303 && w.Header().Get("Location") != "/setup" {
				t.Fatalf("expected setup redirect, got %q", w.Header().Get("Location"))
			}
		})
	}
}

func TestWebInstallMountedAudio(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	audio := filepath.Join(dir, localAudioDir)
	if e := os.MkdirAll(audio, 0700); e != nil {
		t.Fatal(e)
	}
	s, e := openWebStore(dir)
	if e != nil {
		t.Fatal("fresh mount", e)
	}
	s.close()
	lost := filepath.Join(t.TempDir(), "lost")
	if e = os.MkdirAll(filepath.Join(lost, localAudioDir), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(lost, localAudioDir, localAudioMarker), []byte(strings.Repeat("a", 64)), 0600); e != nil {
		t.Fatal(e)
	}
	if s, e = openWebStore(lost); e == nil {
		s.close()
		t.Fatal("existing audio storage without DB reinitialized")
	}
}
func TestLegacyWebProviderTarget(t *testing.T) {
	c := webProviderConfig{Access: "legacy-access", Secret: "legacy-secret", Bucket: "legacy", Prefix: "legacy-prefix", Physical: "legacy-physical", Endpoint: "https://example.com"}
	s := &store{}
	b, e := c.stage(s)
	if e != nil || b == nil {
		t.Fatal("legacy cloud", e)
	}
	if c.mode() != "cloud" || c.target() != "legacy/legacy-prefix" {
		t.Fatal("legacy cloud target changed")
	}
	if _, ok := b.remote.(*dogeStore); !ok {
		t.Fatal("legacy cloud interpreted as local")
	}
}
