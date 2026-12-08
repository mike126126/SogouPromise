package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

type checkedReplica struct {
	memoryStageBRemote
	offline     bool
	failRangeAt int64
	starts      []int64
	deleteCalls int
}

func newCheckedReplica() *checkedReplica {
	return &checkedReplica{memoryStageBRemote: memoryStageBRemote{data: map[uploadIdentity][]byte{}}, failRangeAt: -1}
}
func (r *checkedReplica) probe(context.Context) error {
	if r.offline {
		return errors.New("offline")
	}
	return nil
}
func (r *checkedReplica) persist(c context.Context, id uploadIdentity, path string) error {
	if r.offline {
		return errors.New("offline")
	}
	return r.memoryStageBRemote.persist(c, id, path)
}
func (r *checkedReplica) openRange(c context.Context, id uploadIdentity, start, end int64) (io.ReadCloser, error) {
	r.starts = append(r.starts, start)
	if r.offline || start == r.failRangeAt {
		return nil, errors.New("interrupted")
	}
	return r.memoryStageBRemote.openRange(c, id, start, end)
}
func (r *checkedReplica) remove(c context.Context, id uploadIdentity) error {
	r.deleteCalls++
	if r.offline {
		return errors.New("offline")
	}
	return r.memoryStageBRemote.remove(c, id)
}
func TestDualStorageMigrationFailoverRepairAndDeletion(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := adminFromStdin(dir, testUser, false, strings.NewReader(testPass)); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	p := openProductionTest(t, s)
	p.login(testPass)
	device := strings.Repeat("3", 32)
	token := p.pair(device)
	home, backup := newCheckedReplica(), newCheckedReplica()
	a := storageDestination{"primary", home, home.probe}
	b := storageDestination{"secondary", backup, backup.probe}
	old := &stageB{s: s, remote: home}
	s.phaseB = old
	upload := func(r string, raw []byte) uploadIdentity {
		p.request("POST", "/v3/sync/record", liveMetadata{device, r, 7, "2026-12-07 11:00"}, token, false, nil, 200)
		id := uploadIdentity{1, device, r, "mp3", int64(len(raw)), hashHex(raw)}
		p.upload(id, token, raw)
		if ok, e := s.phaseB.storageStep(ctx); !ok || e != nil {
			t.Fatalf("persist: %v %v", ok, e)
		}
		return id
	}
	id := upload(strings.Repeat("a", 64), []byte("verified recording"))
	tx, e := s.db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	if e = seedDual(tx, a.target, b.target); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	dual := &dualStore{s: s, home: a, backup: b}
	s.phaseB = &stageB{s: s, remote: dual}
	if n, e := dual.missing(b.target); n != 1 || e != nil {
		t.Fatalf("missing: %d %v", n, e)
	}
	if ok, e := dual.replicate(ctx); !ok || e != nil {
		t.Fatalf("replicate: %v %v", ok, e)
	}
	if !bytes.Equal(home.data[id], backup.data[id]) {
		t.Fatal("migration not verified")
	}
	home.offline = true
	for i := 0; i < 3; i++ {
		dual.nextProbe = time.Time{}
		if e := dual.health(ctx); e != nil {
			t.Fatal(e)
		}
		active, _, _, _ := dual.roles()
		if i < 2 && active.target != a.target {
			t.Fatal("early failover")
		}
	}
	active, _, warning, e := dual.roles()
	if e != nil || active.target != b.target || warning != "primary_failed" {
		t.Fatalf("failover: %+v %s %v", active, warning, e)
	}
	// Reconstruct runtime using persisted role, not creation order.
	dual = &dualStore{s: s, home: a, backup: b}
	s.phaseB.remote = dual
	active, _, _, e = dual.roles()
	if e != nil || active.target != b.target {
		t.Fatal("role lost")
	}
	next := upload(strings.Repeat("b", 64), []byte("new audio after promotion"))
	if len(backup.data[next]) == 0 || len(home.data[next]) != 0 {
		t.Fatal("wrong active destination")
	}
	home.offline = false
	dual.nextProbe = time.Time{}
	if e = dual.health(ctx); e != nil {
		t.Fatal(e)
	}
	if ok, e := dual.replicate(ctx); !ok || e != nil {
		t.Fatalf("repair: %v %v", ok, e)
	}
	dual.nextProbe = time.Time{}
	if e = dual.health(ctx); e != nil {
		t.Fatal(e)
	}
	_, _, warning, e = dual.roles()
	if e != nil || warning != "ready_to_switch_back" {
		t.Fatalf("not ready: %s %v", warning, e)
	}
	if _, e = s.db.Exec("UPDATE storage_roles SET active=?,warning='' WHERE id=1", a.target); e != nil {
		t.Fatal(e)
	}
	home.offline = true
	if e = dual.remove(ctx, id); e == nil {
		t.Fatal("partial deletion confirmed")
	}
	if home.deleteCalls != 1 || backup.deleteCalls != 1 {
		t.Fatal("must try both destinations")
	}
	home.offline = false
	if e = dual.remove(ctx, id); e != nil || len(home.data[id]) != 0 || len(backup.data[id]) != 0 {
		t.Fatal("delete retry failed", e)
	}
}
func TestReplicaRangeResumeAndDigest(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	home, backup := newCheckedReplica(), newCheckedReplica()
	a, b := storageDestination{"primary", home, home.probe}, storageDestination{"secondary", backup, backup.probe}
	d := &dualStore{s: s, home: a, backup: b}
	// Insert a synthetic active record to exercise the final deletion fence.
	device, record := strings.Repeat("1", 32), strings.Repeat("2", 64)
	if _, e = s.db.Exec("INSERT INTO devices(id,token_hash,created) VALUES(?,?,1)", device, strings.Repeat("3", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO live_records(device_id,record_id,record_type,created) VALUES(?,?,7,'2026-12-07')", device, record); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO record_library(device_id,record_id,name) VALUES(?,?,'record')", device, record); e != nil {
		t.Fatal(e)
	}
	raw := bytes.Repeat([]byte("test"), (5<<20)/4)
	id := uploadIdentity{1, device, record, "mp3", int64(len(raw)), hashHex(raw)}
	home.data[id] = raw
	home.failRangeAt = 4 << 20
	if e = d.copy(ctx, a, b, id); e == nil {
		t.Fatal("interruption accepted")
	}
	path := replicaPath(s, id, b.target)
	st, e := os.Stat(path)
	if e != nil || st.Size() != 4<<20 {
		t.Fatalf("checkpoint: %v %v", st, e)
	}
	home.failRangeAt = -1
	home.starts = nil
	d = &dualStore{s: s, home: a, backup: b}
	if e = d.copy(ctx, a, b, id); e != nil {
		t.Fatal(e)
	}
	if len(home.starts) != 1 || home.starts[0] != 4<<20 || !bytes.Equal(backup.data[id], raw) {
		t.Fatal("did not resume verified range")
	}
	bad := append([]byte(nil), raw...)
	bad[0] ^= 1
	home.data[id] = bad
	if e = d.copy(ctx, a, b, id); e == nil {
		t.Fatal("corrupt source accepted")
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("bad checksum spool retained")
	}
}

func TestPrimaryFormatDeterminesSyncCompletion(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := adminFromStdin(dir, testUser, false, strings.NewReader(testPass)); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	p := openProductionTest(t, s)
	p.login(testPass)
	device := strings.Repeat("1", 32)
	token := p.pair(device)
	remote := newCheckedReplica()
	s.phaseB = &stageB{s: s, remote: remote}
	register := func(record, primary string) {
		p.request("POST", "/v3/sync/record", map[string]any{"device_id": device, "record_id": record, "record_type": 1, "created": "2026-12-07", "name": "OEM录音", "primary_format": primary}, token, false, nil, 200)
	}
	add := func(record, format string) uploadIdentity {
		raw := []byte("synthetic " + format)
		id := uploadIdentity{1, device, record, format, int64(len(raw)), hashHex(raw)}
		p.upload(id, token, raw)
		return id
	}
	single := strings.Repeat("2", 64)
	register(single, "wav")
	add(single, "wav")
	if ok, e := s.phaseB.storageStep(context.Background()); !ok || e != nil {
		t.Fatal("single wav", ok, e)
	}
	if r := p.record(device, single); r.CloudState != "complete" || r.Name != "OEM录音" {
		t.Fatal("single WAV primary or OEM name not recognized", r.CloudState, r.Name)
	}
	dual := strings.Repeat("3", 64)
	register(dual, "mp3")
	mp3 := add(dual, "mp3")
	add(dual, "wav")
	if e = s.phaseB.discoverLocked(); e != nil {
		t.Fatal(e)
	}
	// Simulate original storage completion first while primary has a retry.
	if _, e = s.db.Exec("UPDATE remote_assets SET state='verified' WHERE device_id=? AND record_id=? AND format='wav'", device, dual); e != nil {
		t.Fatal(e)
	}
	if p.record(device, dual).CloudState == "complete" {
		t.Fatal("optional WAV incorrectly completed primary")
	}
	if _, e = s.db.Exec("UPDATE remote_assets SET state='verified' WHERE device_id=? AND record_id=? AND format='mp3' AND sha256=?", device, dual, mp3.SHA); e != nil {
		t.Fatal(e)
	}
	if p.record(device, dual).CloudState != "complete" {
		t.Fatal("primary verification not reflected")
	}
}
