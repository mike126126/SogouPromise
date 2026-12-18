package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type productionTest struct {
	t      *testing.T
	s      *store
	ts     *httptest.Server
	csrf   string
	cookie *http.Cookie
}

func openProductionTest(t *testing.T, s *store) *productionTest {
	t.Helper()
	ts := httptest.NewUnstartedServer(nil)
	handler, e := newProduction(s, "https://"+ts.Listener.Addr().String(), false)
	if e != nil {
		t.Fatal(e)
	}
	ts.Config.Handler = handler
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return &productionTest{t: t, s: s, ts: ts}
}
func (p *productionTest) request(method, path string, body any, token string, admin bool, headers map[string]string, want int) (*http.Response, []byte) {
	p.t.Helper()
	var raw []byte
	if body != nil {
		var e error
		if c, ok := body.(uploadChunk); ok {
			raw = c.Data
		} else {
			raw, e = json.Marshal(body)
			if e != nil {
				p.t.Fatal(e)
			}
		}
	}
	req, e := http.NewRequest(method, p.ts.URL+path, bytes.NewReader(raw))
	if e != nil {
		p.t.Fatal(e)
	}
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	if admin {
		if p.cookie != nil {
			req.AddCookie(p.cookie)
		}
		req.Header.Set("Origin", p.ts.URL)
		req.Header.Set("X-CSRF-Token", p.csrf)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if c, ok := body.(uploadChunk); ok {
		id := c.uploadIdentity
		req.Header.Set("Content-Type", "application/octet-stream")
		for k, v := range map[string]string{"X-E1-Protocol": fmt.Sprint(id.Protocol), "X-E1-Device": id.Device, "X-E1-Record": id.Record, "X-E1-Format": id.Format, "X-E1-SHA256": id.SHA, "X-E1-Size": fmt.Sprint(id.Bytes), "X-E1-Offset": fmt.Sprint(c.Offset), "X-E1-Chunk-SHA256": c.ChunkSHA} {
			req.Header.Set(k, v)
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, e := p.ts.Client().Do(req)
	if e != nil {
		p.t.Fatal(e)
	}
	defer res.Body.Close()
	raw, e = io.ReadAll(res.Body)
	if e != nil {
		p.t.Fatal(e)
	}
	if res.StatusCode != want {
		p.t.Fatalf("%s %s = %d, want %d: %s", method, path, res.StatusCode, want, raw)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		p.t.Fatal("private response not no-store")
	}
	return res, raw
}
func decodeStageA[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var out T
	if e := json.Unmarshal(raw, &out); e != nil {
		t.Fatalf("bad response: %s: %v", raw, e)
	}
	return out
}
func (p *productionTest) login(password string) {
	p.t.Helper()
	res, b := p.request("POST", "/v1/admin/login", loginRequest{testUser, password}, "", true, nil, 200)
	p.csrf = decodeStageA[map[string]string](p.t, b)["csrf_token"]
	cs := res.Cookies()
	if len(cs) != 1 || !cs[0].Secure || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteStrictMode {
		p.t.Fatal("insecure login")
	}
	p.cookie = cs[0]
}
func (p *productionTest) pair(dev string) string {
	p.t.Helper()
	c, e := createChallenge(dev, "", time.Now())
	if e != nil {
		p.t.Fatal(e)
	}
	d := c.descriptor
	poll := strings.Repeat("a", 64)
	p.request("POST", "/v2/pair/start", pairStart{d.Device, d.Nonce, d.Public, hashHex([]byte(d.Secret)), hashHex([]byte(poll))}, "", false, nil, 200)
	p.request("POST", "/v2/admin/pair/approve", d, "", true, nil, 200)
	_, raw := p.request("POST", "/v2/pair/poll", pairPoll{d.Nonce, poll}, "", false, nil, 200)
	box := decodeStageA[pairPollReply](p.t, raw)
	if box.State != "approved" || box.Envelope == nil {
		p.t.Fatal("approval not relayed")
	}
	payload, e := c.open(*box.Envelope, time.Now())
	if e != nil {
		p.t.Fatal(e)
	}
	token, e := randomHex(32)
	if e != nil {
		p.t.Fatal(e)
	}
	req := enrollRequest{payload.Device, payload.Nonce, payload.Grant, hashHex([]byte(token))}
	p.request("POST", "/v1/devices/enroll", req, "", false, nil, 200)
	return token
}
func (p *productionTest) upload(id uploadIdentity, token string, b []byte) {
	p.t.Helper()
	p.request("POST", "/v1/uploads/status", id, token, false, nil, 200)
	p.request("POST", "/v1/uploads/chunk", uploadChunk{id, 0, hashHex(b), b}, token, false, nil, 200)
	_, raw := p.request("POST", "/v1/uploads/commit", id, token, false, nil, 200)
	reply := decodeStageA[uploadReply](p.t, raw)
	if !reply.Verified || reply.Offset != id.Bytes || !validHex(reply.Receipt, 32) {
		p.t.Fatal("receipt missing")
	}
}
func (p *productionTest) record(dev, rec string) libraryRecord {
	p.t.Helper()
	_, raw := p.request("GET", "/v1/admin/record?device_id="+dev+"&record_id="+rec, nil, "", true, nil, 200)
	return decodeStageA[libraryRecord](p.t, raw)
}
func TestStageAProductionLibrary(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := adminFromStdin(dir, testUser, false, strings.NewReader(testPass+"\n")); e != nil {
		t.Fatal(e)
	}
	if e := adminFromStdin(dir, testUser, false, strings.NewReader(testPass)); e == nil {
		t.Fatal("second admin permitted")
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if s != nil {
			s.close()
		}
	}()
	p := openProductionTest(t, s)
	p.request("GET", "/v1/admin/records", nil, "", false, nil, 401)
	p.request("POST", "/v1/admin/login", loginRequest{testUser, testPass}, "", false, nil, 403)
	p.login(testPass)
	_, raw := p.request("GET", "/v1/admin/session", nil, "", true, nil, 200)
	if decodeStageA[map[string]string](t, raw)["csrf_token"] != p.csrf {
		t.Fatal("session resume failed")
	}
	// v1 LAN approval is never exposed by the public router.
	p.request("POST", "/v1/admin/pair/grant", map[string]string{}, "", true, nil, 404)
	d1, d2 := strings.Repeat("1", 32), strings.Repeat("2", 32)
	token1, token2 := p.pair(d1), p.pair(d2)
	rec := strings.Repeat("c", 64)
	p.request("POST", "/v3/sync/record", liveMetadata{d1, rec, 1, "2026-12-07 10:00"}, token2, false, nil, 401)
	p.request("POST", "/v3/sync/record", liveMetadata{d1, rec, 1, "2026-12-07 10:00"}, token1, false, nil, 200)
	p.request("POST", "/v3/sync/record", liveMetadata{d2, rec, 7, "2026-12-07 11:00"}, token2, false, nil, 200)
	p.request("POST", "/v3/sync/record", liveMetadata{d1, rec, 1, "2026-12-07 10:00"}, token1, false, nil, 200)
	data, wave := []byte("sample-mp3-data"), []byte("sample-wav-data")
	id := uploadIdentity{1, d1, rec, "mp3", int64(len(data)), hashHex(data)}
	wav := uploadIdentity{1, d1, rec, "wav", int64(len(wave)), hashHex(wave)}
	memo := uploadIdentity{1, d2, rec, "mp3", int64(len(data)), hashHex(data)}
	p.request("POST", "/v1/uploads/status", id, token2, false, nil, 401)
	p.request("POST", "/v1/uploads/status", wav, token1, false, nil, 409)
	p.upload(id, token1, data)
	if p.record(d1, rec).CloudState != "complete" {
		t.Fatal("MP3 readiness not exposed until WAV")
	}
	other := id
	other.SHA = hashHex([]byte("other"))
	p.request("POST", "/v1/uploads/status", other, token1, false, nil, 409)
	p.upload(wav, token1, wave)
	p.upload(memo, token2, data)
	memoWav := wav
	memoWav.Device = d2
	p.request("POST", "/v1/uploads/status", memoWav, token2, false, nil, 403)
	v := p.record(d1, rec)
	if len(v.Assets) != 2 || v.CloudState != "complete" || v.LocalDeleteAllowed {
		t.Fatalf("wrong library record: %+v", v)
	}
	if p.record(d2, rec).CloudState != "complete" {
		t.Fatal("single MP3 memo must be complete")
	}
	_, raw = p.request("GET", "/v1/admin/records?limit=1", nil, "", true, nil, 200)
	page := decodeStageA[struct {
		Items []libraryRecord
		Total int
	}](t, raw)
	if len(page.Items) != 1 || page.Total != 2 {
		t.Fatal("pagination failed")
	}
	_, raw = p.request("GET", "/v3/device/library?device_id="+d1, nil, token1, false, nil, 200)
	page = decodeStageA[struct {
		Items []libraryRecord
		Total int
	}](t, raw)
	if page.Total != 1 || page.Items[0].Device != d1 {
		t.Fatal("device list leaked another device")
	}
	audio := "/v1/admin/records/audio?device_id=" + d1 + "&record_id=" + rec + "&format=mp3"
	p.request("GET", audio, nil, "", false, nil, 401)
	p.request("GET", "/v3/device/library/audio?device_id="+d1+"&record_id="+rec+"&format=mp3", nil, token2, false, nil, 401)
	res, raw := p.request("GET", audio, nil, "", true, map[string]string{"Range": "bytes=0-5"}, 206)
	if !bytes.Equal(raw, data[:6]) || res.Header.Get("Content-Range") == "" || res.Header.Get("X-Content-SHA256") != id.SHA {
		t.Fatal("Range or digest failed")
	}
	res, raw = p.request("GET", audio+"&download=1", nil, "", true, nil, 200)
	if !bytes.Equal(raw, data) || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Fatal("download failed")
	}
	// Rename is idempotent, revisioned, and survives a server restart.
	op := libraryAction{Device: d1, Record: rec, Request: strings.Repeat("a", 32), Action: "rename", Name: "会议记录", Revision: v.Revision}
	action := "/v1/admin/records/action"
	p.request("POST", action, op, "", true, map[string]string{"X-CSRF-Token": "bad"}, 403)
	p.request("POST", action, op, "", true, map[string]string{"Origin": "https://other.invalid"}, 403)
	p.request("POST", action, op, "", true, nil, 409) // Legacy Agent cannot execute file commands.
	for _, d := range []struct{ id, token string }{{d1, token1}, {d2, token2}} {
		_, b := p.request("POST", "/v3/device/library/status", deviceLibraryStatusRequest{d.id, 1, []string{"rename", "restore_local", "delete_both"}, 91}, d.token, false, nil, 200)
		if decodeStageA[deviceLibraryStatusView](t, b).StorageAlert != "critical" {
			t.Fatal("storage alert missing")
		}
	}
	_, raw = p.request("GET", "/v1/admin/devices/library-status?device_id="+d1, nil, "", true, nil, 200)
	status := decodeStageA[struct{ Items []deviceLibraryStatusView }](t, raw)
	if len(status.Items) != 1 || status.Items[0].StorageUsed != 91 {
		t.Fatal("device storage status not available")
	}
	_, raw = p.request("POST", action, op, "", true, nil, 200)
	if decodeStageA[libraryOperation](t, raw).State != "pending" {
		t.Fatal("rename claimed device applied")
	}
	p.request("POST", action, op, "", true, nil, 200)
	changed := op
	changed.Name = "changed"
	p.request("POST", action, changed, "", true, nil, 409)
	_, raw = p.request("GET", "/v1/admin/records?q=会议", nil, "", true, nil, 200)
	page = decodeStageA[struct {
		Items []libraryRecord
		Total int
	}](t, raw)
	if page.Total != 1 || page.Items[0].Name != op.Name {
		t.Fatal("search failed")
	}
	p.ts.Close()
	s.close()
	s = nil
	s, e = openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	p = openProductionTest(t, s)
	p.login(testPass)
	_, raw = p.request("GET", "/v3/device/library/commands?device_id="+d1, nil, token1, false, nil, 200)
	commands := decodeStageA[struct{ Items []libraryOperation }](t, raw)
	if len(commands.Items) != 1 || commands.Items[0].Request != op.Request {
		t.Fatal("command did not survive restart")
	}
	preflight := "/v3/device/library/command?device_id=" + d1 + "&request_id=" + op.Request
	p.request("GET", preflight, nil, token2, false, nil, 401)
	_, raw = p.request("GET", preflight, nil, token1, false, nil, 200)
	prepared := decodeStageA[commandPreflight](t, raw)
	if prepared.Operation.Request != op.Request || prepared.Operation.State != "pending" || prepared.Record.Revision != op.Revision+1 || prepared.Record.Name != op.Name {
		t.Fatal("invalid preflight snapshot")
	}
	p.request("POST", "/v3/device/library/status", deviceLibraryStatusRequest{d1, 1, []string{}, 91}, token1, false, nil, 200)
	p.request("GET", preflight, nil, token1, false, nil, 409)
	p.request("POST", "/v3/device/library/status", deviceLibraryStatusRequest{d1, 1, []string{"rename", "restore_local", "delete_both"}, 91}, token1, false, nil, 200)
	ack := libraryAck{Device: d1, Request: op.Request, State: "applied"}
	p.request("POST", "/v3/device/library/ack", ack, token2, false, nil, 401)
	p.request("POST", "/v3/device/library/ack", ack, token1, false, nil, 200)
	p.request("POST", "/v3/device/library/ack", ack, token1, false, nil, 200)
	_, raw = p.request("GET", preflight, nil, token1, false, nil, 200)
	if decodeStageA[commandPreflight](t, raw).Operation.State != "applied" {
		t.Fatal("lost acknowledgement cannot reconcile")
	}
	v = p.record(d1, rec)
	p.request("POST", "/v3/device/library/action", libraryAction{Device: d1, Record: rec, Request: strings.Repeat("b", 32), Action: "rename", Name: "E1新名称", Revision: v.Revision}, token1, false, nil, 200)
	v = p.record(d1, rec)
	if v.Name != "E1新名称" {
		t.Fatal("device rename did not reach PWA")
	}
	p.request("POST", action, libraryAction{Device: d1, Record: rec, Request: strings.Repeat("d", 32), Action: "set_category", Category: "工作", Revision: v.Revision}, "", true, nil, 200)
	v = p.record(d1, rec)
	p.request("POST", action, libraryAction{Device: d1, Record: rec, Request: strings.Repeat("e", 32), Action: "delete_local", Revision: v.Revision}, "", true, nil, 409)
	p.request("POST", "/v3/device/library/report", libraryReport{d1, rec, v.Revision, "absent", false}, token1, false, nil, 200)
	v = p.record(d1, rec)
	if v.Local != "absent" || v.CloudState != "complete" {
		t.Fatal("local report modified cloud")
	}
	restore := libraryAction{Device: d1, Record: rec, Request: strings.Repeat("f", 32), Action: "restore_local", Revision: v.Revision}
	p.request("POST", action, restore, "", true, nil, 200)
	p.request("POST", "/v3/device/library/ack", libraryAck{Device: d1, Request: restore.Request, State: "applied"}, token1, false, nil, 200)
	v = p.record(d1, rec)
	if v.Local != "present" {
		t.Fatal("restore ack failed")
	}
	del := libraryAction{Device: d1, Record: rec, Request: strings.Repeat("1", 32), Action: "delete_cloud", Revision: v.Revision}
	p.request("POST", action, del, "", true, nil, 200)
	p.request("POST", action, del, "", true, nil, 200)
	if _, e = os.Stat(s.objectPath(id)); !os.IsNotExist(e) {
		t.Fatal("cloud bytes not deleted")
	}
	p.request("GET", audio, nil, "", true, nil, 410)
	p.request("POST", "/v1/uploads/status", id, token1, false, nil, 410)
	p.request("POST", "/v3/sync/record", liveMetadata{d1, rec, 1, "2026-12-07 10:00"}, token1, false, nil, 410)
	if p.record(d2, rec).CloudState != "complete" {
		t.Fatal("another device's same record ID was modified")
	}
	// Two-end deletion only removes cloud data after local acknowledgement.
	v = p.record(d2, rec)
	both := libraryAction{Device: d2, Record: rec, Request: strings.Repeat("2", 32), Action: "delete_both", Revision: v.Revision}
	p.request("POST", action, both, "", true, nil, 200)
	if p.record(d2, rec).CloudState != "complete" {
		t.Fatal("cloud deleted prior to device ack")
	}
	p.request("POST", "/v3/device/library/ack", libraryAck{Device: d2, Request: both.Request, State: "applied"}, token2, false, nil, 200)
	if v = p.record(d2, rec); v.CloudState != "deleted" || v.Local != "absent" || v.CleanupPending {
		t.Fatalf("two-end deletion not completed: %+v", v)
	}
	// Offline reset invalidates old sessions but does not remove device authorization.
	oldCookie := p.cookie
	p.ts.Close()
	s.close()
	s = nil
	newPass := "Replacement-C9!"
	if e = adminFromStdin(dir, testUser, true, strings.NewReader(newPass)); e != nil {
		t.Fatal(e)
	}
	s, e = openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	p = openProductionTest(t, s)
	p.cookie = oldCookie
	p.request("GET", "/v1/admin/session", nil, "", true, nil, 401)
	p.login(newPass)
	p.request("POST", "/v2/device/status", deviceSelfRequest{d1}, token1, false, nil, 200)
}

func TestStageAProxyBoundary(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	const origin = "https://record.example.invalid"
	p, e := newProduction(s, origin, true)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range []struct {
		peer, host, scheme string
		want               int
	}{
		{"203.0.113.3:4000", "record.example.invalid", "https", 400},
		{"127.0.0.1:4000", "record.example.invalid", "http", 400},
		{"127.0.0.1:4000", "evil.example.invalid", "https", 400},
		{"127.0.0.1:4000", "record.example.invalid", "https", 200},
	} {
		r := httptest.NewRequest("GET", "http://"+x.host+"/healthz", nil)
		r.RemoteAddr = x.peer
		r.Header.Set("X-Forwarded-Proto", x.scheme)
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		if w.Code != x.want {
			t.Fatalf("proxy case %+v got %d", x, w.Code)
		}
	}
	if e = runProduction(dir, origin, "0.0.0.0:8080", "", "", true, io.Discard); e == nil {
		t.Fatal("public plaintext listener allowed")
	}
}

func TestStageAMigrationAndCleanup(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	d, rec := strings.Repeat("1", 32), strings.Repeat("2", 64)
	if _, e = s.db.Exec("INSERT INTO devices(id,token_hash,created) VALUES(?,?,1)", d, strings.Repeat("a", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO live_records VALUES(?,?,7,?)", d, rec, "legacy-record"); e != nil {
		t.Fatal(e)
	}
	data := []byte("legacy-audio")
	id := uploadIdentity{1, d, rec, "mp3", int64(len(data)), hashHex(data)}
	if e = durableChunk(s.objectPath(id), 0, data); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO uploads VALUES(?,?,?,?,?,?,?)", d, rec, id.Format, id.SHA, id.Bytes, id.Bytes, strings.Repeat("e", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("DROP TABLE device_library_status; DROP TABLE library_operations; DROP TABLE record_library; PRAGMA user_version=2"); e != nil {
		t.Fatal(e)
	}
	s.close()
	s, e = openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.getLibrary(d, rec)
	if e != nil || v.Name != "legacy-record" || v.CloudState != "complete" {
		t.Fatalf("migration lost data: %+v, %v", v, e)
	}
	if _, e = s.db.Exec("UPDATE record_library SET cloud_deleted=1,cleanup_pending=1 WHERE device_id=? AND record_id=?", d, rec); e != nil {
		t.Fatal(e)
	}
	s.close()
	s, e = openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	if e = s.finishCloudDeletes(); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(s.objectPath(id)); !os.IsNotExist(e) {
		t.Fatal("restart did not clean tombstone")
	}
	v, e = s.getLibrary(d, rec)
	if e != nil || v.CleanupPending || v.CloudState != "deleted" {
		t.Fatalf("invalid tombstone: %+v %v", v, e)
	}
}

func TestBoundDeviceModelIdentity(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	if e = s.setAdmin(testUser, testPass, false); e != nil {
		t.Fatal(e)
	}
	p := openProductionTest(t, s)
	p.login(testPass)
	d1, d2, d3 := strings.Repeat("1", 32), strings.Repeat("2", 32), strings.Repeat("3", 32)
	t1, t2, t3 := p.pair(d1), p.pair(d2), p.pair(d3)
	identity := deviceIdentityRequest{d2, "E2"}
	p.request("POST", "/v2/device/identity", identity, t1, false, nil, 401)
	p.request("POST", "/v2/device/identity", identity, t2, false, nil, 200)
	p.request("POST", "/v2/device/identity", identity, t2, false, nil, 200)
	p.request("POST", "/v2/device/identity", deviceIdentityRequest{d2, "S1"}, t2, false, nil, 409)
	p.request("POST", "/v2/device/identity", deviceIdentityRequest{d3, "not-a-model"}, t3, false, nil, 400)
	p.request("POST", "/v2/device/identity", deviceIdentityRequest{d3, "S1"}, t3, false, nil, 200)
	_, raw := p.request("GET", "/v1/admin/devices", nil, "", true, nil, 200)
	models := map[string]string{}
	for _, d := range decodeStageA[[]deviceView](t, raw) {
		models[d.ID] = d.Model
	}
	if len(models) != 3 || models[d1] != "E1" || models[d2] != "E2" || models[d3] != "S1" {
		t.Fatal(models)
	}
	p.request("POST", "/v2/device/status", deviceSelfRequest{d2}, t2, false, nil, 200)
	p.request("POST", "/v2/device/unbind", deviceSelfRequest{d2}, t2, false, nil, 200)
	p.request("POST", "/v2/device/identity", identity, t2, false, nil, 401)
	next := p.pair(d2)
	p.request("POST", "/v2/device/identity", identity, next, false, nil, 200)
	_, raw = p.request("GET", "/v1/admin/devices", nil, "", true, nil, 200)
	for _, d := range decodeStageA[[]deviceView](t, raw) {
		if d.ID == d2 && (d.Model != "E2" || d.Revoked != 0) {
			t.Fatal("rebind lost model or device")
		}
	}
}
