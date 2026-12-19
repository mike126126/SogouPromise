package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// The production router is deliberately separate from the accepted LAN fixture.
// The Agent's existing v1/v2/v3 endpoints and binary upload headers are unchanged.
type productionHandler struct {
	api     *api
	browser *pwaFixture
	host    string
	proxy   bool
	slots   chan struct{}
}

func newProduction(s *store, origin string, proxy bool) (*productionHandler, error) {
	a, err := newAPI(s, origin)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(origin)
	if err != nil || u.Opaque != "" || u.ForceQuery || u.RawFragment != "" || u.Host != strings.ToLower(u.Host) {
		return nil, errors.New("canonical lowercase HTTPS origin required")
	}
	a.production = true
	a.maxUploadBytes = liveMaxAudio
	// Do not publish the historical LAN preview UI on a public domain.
	// The accepted final PWA will be embedded in Stage C.
	p := &pwaFixture{fixture: &restrictedFixture{a: a}, origin: origin}
	return &productionHandler{a, p, u.Host, proxy, make(chan struct{}, 64)}, nil
}

// trustedHTTPSProxy accepts only a local reverse proxy which overwrites at
// least one supported scheme header on every request. BaoTa uses X-Scheme;
// other proxies commonly use X-Forwarded-Proto. Reject contradictory,
// duplicated or non-HTTPS values, including a client-supplied alternative.
func trustedHTTPSProxy(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	seen := false
	for _, name := range []string{"X-Forwarded-Proto", "X-Scheme"} {
		values := r.Header.Values(name)
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 || values[0] != "https" {
			return false
		}
		seen = true
	}
	return seen
}

func (p *productionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	w.Header().Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if (!p.api.nas && r.Host != p.host) || (p.api.nas && p.api.requestOrigin(r) == "") {
		http.Error(w, "host rejected", 400)
		return
	}
	if p.api.lanHTTP(r) {
		w.Header().Del("Strict-Transport-Security")
		if strings.HasPrefix(r.URL.Path, "/v2/") || strings.HasPrefix(r.URL.Path, "/v3/") || strings.HasPrefix(r.URL.Path, "/v1/uploads/") || strings.HasPrefix(r.URL.Path, "/v1/devices/") || strings.HasPrefix(r.URL.Path, "/v1/admin/pair/") {
			http.Error(w, "录音笔连接需要 HTTPS 安全地址", http.StatusForbidden)
			return
		}
	} else if r.TLS == nil {
		if !p.proxy || !trustedHTTPSProxy(r) {
			http.Error(w, "HTTPS required", 400)
			return
		}
		// This request can only arrive over the explicitly loopback-bound listener.
		// Mark the trusted TLS termination boundary for the existing core handlers.
		r = r.Clone(r.Context())
		r.TLS = &tls.ConnectionState{}
	}
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	default:
		http.Error(w, "server busy; retry later", 503)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/v1/admin/") || r.URL.Path == "/v2/admin/pair/approve" {
		if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("Origin") != p.api.requestOrigin(r) {
			http.Error(w, "origin rejected", 403)
			return
		}
	}
	switch r.URL.Path {
	case "/v1/admin/login", "/v2/admin/pair/approve", "/v1/admin/devices/revoke",
		"/v2/pair/start", "/v2/pair/poll", "/v2/pair/cancel", "/v1/devices/enroll",
		"/v2/device/status", "/v2/device/identity", "/v2/device/unbind",
		"/v1/uploads/status", "/v1/uploads/chunk", "/v1/uploads/commit":
		p.api.ServeHTTP(w, r)
	case "/v1/admin/devices":
		p.browser.devices(w, r)
	case "/v1/admin/pair/decode":
		p.browser.decode(w, r)
	case "/v1/admin/pair/text":
		p.browser.text(w, r)
	case "/v1/admin/logout":
		p.browser.logout(w, r)
	case "/v1/admin/original-names/recover":
		p.api.recoverOriginalInventory(w, r)
	case "/v1/admin/import":
		p.api.importAudio(w, r)
	case "/v1/admin/session":
		p.api.session(w, r)
	case "/v3/sync/record":
		p.api.registerRecord(w, r)
	case "/v3/android/companion":
		p.api.androidCompanion(w, r)
	case "/v3/android/record":
		p.api.androidRegister(w, r)
	case "/v3/device/library/original-name":
		p.api.originalNameReport(w, r)
	case "/v3/android/transcript":
		p.api.androidTranscript(w, r)
	case "/v1/admin/records", "/v1/admin/record", "/v1/admin/records/action",
		"/v1/admin/records/audio", "/v1/admin/records/commands", "/v1/admin/records/categories", "/v1/admin/devices/library-status",
		"/v3/device/library", "/v3/device/library/record", "/v3/device/library/audio",
		"/v3/device/library/action", "/v3/device/library/commands", "/v3/device/library/ack",
		"/v3/device/library/report", "/v3/device/library/status":
		p.api.library(w, r)
	case "/v3/device/library/command":
		p.api.deviceCommand(w, r)
	case "/v1/admin/settings/asr":
		p.api.asrSettings(w, r)
	case "/v1/admin/pwa/preferences":
		p.api.pwaPreferences(w, r)
	case "/v1/admin/storage":
		p.api.storageStatus(w, r)
	case "/v1/admin/records/processing":
		p.api.processing(w, r)
	case "/v1/admin/records/transcript":
		p.api.transcript(w, r)
	case "/v1/admin/images/record", "/v3/device/images/record":
		p.api.recordingImages(w, r)
	case "/v1/admin/images/list", "/v1/admin/images/detail", "/v1/admin/images/original":
		p.api.imageLibrary(w, r)
	case "/v1/admin/images/delete", "/v1/admin/images/retry":
		p.api.imageDocuments(w, r)
	case "/v3/device/images/register", "/v3/device/images/status", "/v3/device/images/page", "/v3/device/images/delete", "/v3/device/images/detail", "/v3/device/images/retry":
		p.api.imageDocuments(w, r)
	case "/v3/device/content/templates", "/v3/device/content/record", "/v3/device/content/summary":
		p.api.deviceContent(w, r)
	case "/v1/admin/summary-templates":
		p.api.templates(w, r)
	case "/v1/admin/records/summary":
		p.api.regenerateSummary(w, r)
	case "/healthz":
		if r.Method != "GET" {
			http.Error(w, "method rejected", 405)
			return
		}
		if err := p.api.s.db.PingContext(r.Context()); err != nil {
			http.Error(w, "database unavailable", 503)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	default:
		// Only embedded files can be served. Unknown API paths must never fall back to HTML.
		if strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/v2/") || strings.HasPrefix(r.URL.Path, "/v3/") || strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "method rejected", 405)
			return
		}
		serveProductionShell(w, r)
	}
}

func sessionCSRF(token string) string { return hashHex([]byte("sogoupromise-csrf-v1\x00" + token)) }
func (a *api) session(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "method rejected", 405)
		return
	}
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	if !a.adminOK(r, false) {
		http.Error(w, "login required", 401)
		return
	}
	c, _ := r.Cookie(a.cookieName(r))
	csrf := sessionCSRF(c.Value)
	var h, username string
	if err := a.s.db.QueryRow("SELECT csrf_hash FROM sessions WHERE token_hash=?", a.sessionHash(r, c.Value)).Scan(&h); err != nil || !eqPair(h, hashHex([]byte(csrf))) {
		http.Error(w, "session requires login again", 401)
		return
	}
	if err := a.s.db.QueryRow("SELECT username FROM admin WHERE id=1").Scan(&username); err != nil {
		http.Error(w, "database unavailable", 503)
		return
	}
	// Renew only a still-valid session; never recreate a deleted or expired token.
	now := time.Now()
	exp := now.Add(a.sessionDuration(r))
	result, err := a.s.db.Exec("UPDATE sessions SET expires=? WHERE token_hash=? AND expires>?", exp.Unix(), a.sessionHash(r, c.Value), now.Unix())
	if err != nil {
		http.Error(w, "session renewal unavailable", 503)
		return
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		http.Error(w, "login required", 401)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(r), Value: c.Value, Path: "/", Secure: !a.lanHTTP(r), HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: exp})
	writeJSON(w, map[string]string{"username": username, "csrf_token": csrf})
}

func adminFromStdin(dir, user string, reset bool, in io.Reader) error {
	if dir == "" {
		return errors.New("--data-dir is required")
	}
	raw, err := io.ReadAll(io.LimitReader(in, 131))
	if err != nil || len(raw) > 130 {
		return errors.New("invalid password input")
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if strings.ContainsAny(password, "\r\n\x00") || !validPassword(password) {
		return errors.New("password must have 12–128 bytes, uppercase, lowercase, digit and symbol")
	}
	s, err := openStore(dir)
	if err != nil {
		return err
	}
	defer s.close()
	return s.setAdmin(user, password, reset)
}

func runProduction(dir, origin, listen, cert, key string, proxy bool, out io.Writer) error {
	if dir == "" {
		return errors.New("--data-dir is required")
	}
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return errors.New("invalid --listen")
	}
	if proxy {
		if !net.ParseIP(host).IsLoopback() || cert != "" || key != "" {
			return errors.New("--behind-proxy requires explicit loopback IP and no TLS files")
		}
	} else if cert == "" || key == "" {
		return errors.New("TLS cert/key required unless using loopback reverse proxy")
	}
	s, err := openStore(dir)
	if err != nil {
		return err
	}
	defer s.close()
	if err = s.assertWAL(); err != nil {
		return err
	}
	var admins int
	if err = s.db.QueryRow("SELECT count(*) FROM admin").Scan(&admins); err != nil {
		return err
	}
	if admins != 1 {
		return errors.New("initialize the administrator with --init-admin before serving")
	}
	h, err := newProduction(s, origin, proxy)
	if err != nil {
		return err
	}
	s.storage, err = storagePolicyFromEnv()
	if err != nil {
		return err
	}
	s.phaseB, err = configureStageB(s)
	if err != nil {
		return err
	}
	if err = s.cleanStageBWork(); err != nil {
		return err
	}
	if err = s.finishCloudDeletes(); err != nil {
		return fmt.Errorf("pending cloud cleanup failed: %w", err)
	}
	if _, err = s.storageSnapshot(); err != nil {
		return fmt.Errorf("storage inventory failed: %w", err)
	}
	srv := &http.Server{Addr: listen, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	// Obtain the listener and certificate before advertising readiness.
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	if !proxy {
		pair, er := tls.LoadX509KeyPair(cert, key)
		if er != nil {
			return er
		}
		srv.TLSConfig.Certificates = []tls.Certificate{pair}
		ln = tls.NewListener(ln, srv.TLSConfig)
	}
	// Downloads use per-write deadlines rather than a short whole-file timeout.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if s.phaseB != nil {
		workerCtx, cancelWorker := context.WithCancel(ctx)
		workerDone := make(chan struct{})
		go func() { defer close(workerDone); s.phaseB.loop(workerCtx) }()
		defer func() { cancelWorker(); <-workerDone }()
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Fprintf(out, "SOGOU_PROMISE_READY origin=%s; SQLite WAL; Stage C development\n", origin)
	select {
	case err = <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err = srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
			return err
		}
		return nil
	}
}
