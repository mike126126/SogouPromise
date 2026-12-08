package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalAudioBackend(t *testing.T) {
	root := t.TempDir()
	d := &localAudioStore{dataDir: root, id: strings.Repeat("a", 64)}
	ctx := context.Background()
	if e := d.probe(ctx, true, false); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(d.path(), localAudioMarker)); !os.IsNotExist(e) {
		t.Fatal("test saved marker")
	}
	if e := d.probe(ctx, true, true); e != nil {
		t.Fatal(e)
	}
	wrong := &localAudioStore{dataDir: root, id: strings.Repeat("b", 64)}
	if e := wrong.probe(ctx, true, true); e == nil {
		t.Fatal("foreign storage claimed")
	}
	raw := []byte("test audio")
	id := uploadIdentity{1, strings.Repeat("c", 32), strings.Repeat("d", 64), "mp3", int64(len(raw)), hashHex(raw)}
	source := filepath.Join(root, "stage.tmp")
	if e := os.WriteFile(source, raw, 0600); e != nil {
		t.Fatal(e)
	}
	name, _ := localAudioName(id)
	// A corrupt source must not publish a final object.
	if e := os.WriteFile(source, bytes.Repeat([]byte("x"), len(raw)), 0600); e != nil {
		t.Fatal(e)
	}
	if e := d.persist(ctx, id, source); e == nil || d.available(id) {
		t.Fatal("corrupt object accepted")
	}
	if e := os.WriteFile(source, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(d.path(), ".incoming-"+name), []byte("crash"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := d.persist(ctx, id, source); e != nil || !d.verify(ctx, id) {
		t.Fatal("verified persist:", e)
	}
	if e := d.persist(ctx, id, source); e != nil {
		t.Fatal("idempotent persist:", e)
	}
	f, e := d.openRange(ctx, id, 2, 5)
	if e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(f)
	f.Close()
	if e != nil || !bytes.Equal(got, raw[2:6]) {
		t.Fatal("range", got, e)
	}
	if e := os.Rename(d.path(), filepath.Join(root, "offline")); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(d.path(), 0700); e != nil {
		t.Fatal(e)
	}
	if d.available(id) || d.persist(ctx, id, source) == nil || d.remove(ctx, id) == nil || d.probe(ctx, false, true) == nil {
		t.Fatal("missing NAS volume silently replaced")
	}
	if e := os.Remove(d.path()); e != nil {
		t.Fatal(e)
	}
	if e := os.Rename(filepath.Join(root, "offline"), d.path()); e != nil {
		t.Fatal(e)
	}
	if !d.verify(ctx, id) {
		t.Fatal("remount lost recording")
	}
	if e := d.remove(ctx, id); e != nil || d.available(id) {
		t.Fatal("delete:", e)
	}
	if e := d.remove(ctx, id); e != nil {
		t.Fatal("idempotent deletion:", e)
	}
	// Neither symlinks nor an existing unrelated file can become audio.
	if e := os.Symlink(source, filepath.Join(d.path(), name)); e != nil {
		t.Fatal(e)
	}
	if d.available(id) || d.persist(ctx, id, source) == nil || d.remove(ctx, id) == nil {
		t.Fatal("unsafe symlink accepted")
	}
}

func TestLocalAudioPipeline(t *testing.T) {
	root := t.TempDir()
	if e := os.Chmod(root, 0700); e != nil {
		t.Fatal(e)
	}
	if e := adminFromStdin(root, testUser, false, strings.NewReader(testPass)); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(root)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	d := localBackend(s, strings.Repeat("a", 64))
	d.reserve = 0 // small isolated test fixture
	ctx := context.Background()
	if e = d.probe(ctx, true, true); e != nil {
		t.Fatal(e)
	}
	b := &stageB{s: s, remote: d, ai: &testSegmentAI{}, asrModel: "test-asr", chatModel: "test-chat"}
	s.phaseB = b
	p := openProductionTest(t, s)
	p.login(testPass)
	dev, rec := strings.Repeat("1", 32), strings.Repeat("b", 64)
	token, other := p.pair(dev), p.pair(strings.Repeat("2", 32))
	p.request("POST", "/v3/sync/record", liveMetadata{dev, rec, 1, "2026-12-07 12:00"}, token, false, nil, 200)
	mp3, wav := bytes.Repeat(syntheticMP3Frame(true), 3), []byte("test WAV bytes")
	m := uploadIdentity{1, dev, rec, "mp3", int64(len(mp3)), hashHex(mp3)}
	w := uploadIdentity{1, dev, rec, "wav", int64(len(wav)), hashHex(wav)}
	p.upload(m, token, mp3)
	p.upload(w, token, wav)
	step := func() {
		t.Helper()
		if ok, e := b.storageStep(ctx); !ok || e != nil {
			t.Fatalf("storage step %v %v", ok, e)
		}
	}
	step()
	if !d.verify(ctx, m) || d.available(w) {
		t.Fatal("MP3 not persisted first")
	}
	if ok, e := b.aiStep(ctx); !ok || e != nil {
		t.Fatal("AI before WAV:", ok, e)
	}
	step()
	if !d.verify(ctx, w) || p.record(dev, rec).CloudState != "complete" {
		t.Fatal("WAV not verified")
	}
	if e = b.evictVerified(); e != nil {
		t.Fatal(e)
	}
	for _, id := range []uploadIdentity{m, w} {
		if _, e = os.Stat(s.objectPath(id)); !os.IsNotExist(e) {
			t.Fatal("temporary spool retained", e)
		}
	}
	audio := "/v1/admin/records/audio?device_id=" + dev + "&record_id=" + rec + "&format=mp3"
	deviceAudio := "/v3/device/library/audio?device_id=" + dev + "&record_id=" + rec + "&format=mp3"
	p.request("GET", audio, nil, "", false, nil, 401)
	p.request("GET", deviceAudio, nil, other, false, nil, 401)
	_, got := p.request("GET", audio, nil, "", true, map[string]string{"Range": "bytes=3-12"}, 206)
	if !bytes.Equal(got, mp3[3:13]) {
		t.Fatal("range read after eviction")
	}
	path, release, e := b.audioForAI(ctx, m)
	if e != nil || !verifyObject(path, m.Bytes, m.SHA) {
		t.Fatal("AI snapshot after eviction", e)
	}
	release()
	p.request("GET", "/.sogoupromise-data/audio/"+func() string { x, _ := localAudioName(m); return x }(), nil, "", false, nil, 404)
	v := p.record(dev, rec)
	p.request("POST", "/v1/admin/records/action", libraryAction{Device: dev, Record: rec, Request: strings.Repeat("d", 32), Action: "delete_cloud", Revision: v.Revision}, "", true, nil, 200)
	step()
	step()
	if d.available(m) || d.available(w) || p.record(dev, rec).CleanupPending {
		t.Fatal("server deletion did not clean up permanent audio")
	}
}
