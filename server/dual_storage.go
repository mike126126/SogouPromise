package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Independent, durable receipts per destination. remote_assets remains the
// legacy primary receipt; the second destination never receives device uploads.
const dualStorageSchema = `
CREATE TABLE IF NOT EXISTS storage_roles (
 id INTEGER PRIMARY KEY CHECK(id=1), active TEXT NOT NULL, failures INTEGER NOT NULL DEFAULT 0,
 warning TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS storage_copies (
 target TEXT NOT NULL, device_id TEXT NOT NULL, record_id TEXT NOT NULL, format TEXT NOT NULL, sha256 TEXT NOT NULL,
 verified INTEGER NOT NULL DEFAULT 0, attempts INTEGER NOT NULL DEFAULT 0, next_at INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(target,device_id,record_id,format,sha256)
);
`

type storageDestination struct {
	target string
	remote remoteBackend
	probe  func(context.Context) error
}
type dualStore struct {
	s            *store
	home, backup storageDestination
	copyMu       sync.Mutex // deletion and replication must not resurrect deleted data
	nextProbe    time.Time  // one health worker
}

func (d *dualStore) roles() (storageDestination, storageDestination, string, error) {
	var active, warning string
	e := d.s.db.QueryRow("SELECT active,warning FROM storage_roles WHERE id=1").Scan(&active, &warning)
	if e != nil {
		return d.home, d.backup, "", e
	}
	switch active {
	case d.home.target:
		return d.home, d.backup, warning, nil
	case d.backup.target:
		return d.backup, d.home, warning, nil
	}
	return d.home, d.backup, "", errors.New("storage role mismatch")
}
func (d *dualStore) receipt(target string, id uploadIdentity) (bool, error) {
	var n int
	e := d.s.db.QueryRow("SELECT count(*) FROM storage_copies WHERE target=? AND device_id=? AND record_id=? AND format=? AND sha256=? AND verified=1", target, id.Device, id.Record, id.Format, id.SHA).Scan(&n)
	return n == 1, e
}
func (d *dualStore) recordCopy(target string, id uploadIdentity, ok bool) error {
	if ok {
		_, e := d.s.db.Exec(`INSERT INTO storage_copies(target,device_id,record_id,format,sha256,verified)
 VALUES(?,?,?,?,?,1) ON CONFLICT(target,device_id,record_id,format,sha256)
 DO UPDATE SET verified=1,attempts=0,next_at=0`, target, id.Device, id.Record, id.Format, id.SHA)
		return e
	}
	_, e := d.s.db.Exec(`INSERT INTO storage_copies(target,device_id,record_id,format,sha256,attempts,next_at)
 VALUES(?,?,?,?,?,1,?) ON CONFLICT(target,device_id,record_id,format,sha256)
 DO UPDATE SET attempts=attempts+1,next_at=excluded.next_at`, target, id.Device, id.Record, id.Format, id.SHA, time.Now().Add(time.Minute).Unix())
	return e
}
func (d *dualStore) persist(ctx context.Context, id uploadIdentity, path string) error {
	active, _, _, e := d.roles()
	if e != nil {
		return e
	}
	if e = active.remote.persist(ctx, id, path); e != nil {
		return e
	}
	return d.recordCopy(active.target, id, true)
}
func (d *dualStore) remove(ctx context.Context, id uploadIdentity) error {
	d.copyMu.Lock()
	defer d.copyMu.Unlock()
	// Both configured destinations even if a PUT was interrupted before a receipt.
	e1 := d.home.remote.remove(ctx, id)
	e2 := d.backup.remote.remove(ctx, id)
	if e1 != nil || e2 != nil {
		return errors.New("one or more storage deletes pending")
	}
	for _, target := range []string{d.home.target, d.backup.target} {
		if e := os.Remove(replicaPath(d.s, id, target)); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	_, e := d.s.db.Exec("DELETE FROM storage_copies WHERE device_id=? AND record_id=? AND format=? AND sha256=?", id.Device, id.Record, id.Format, id.SHA)
	return e
}
func (d *dualStore) openRange(ctx context.Context, id uploadIdentity, start, end int64) (io.ReadCloser, error) {
	a, b, _, e := d.roles()
	if e != nil {
		return nil, e
	}
	for _, v := range []storageDestination{a, b} {
		ok, e := d.receipt(v.target, id)
		if e != nil {
			return nil, e
		}
		if !ok {
			continue
		}
		if reader, ok := v.remote.(remoteRangeReader); ok {
			r, e := reader.openRange(ctx, id, start, end)
			if e == nil {
				return r, nil
			}
		}
	}
	return nil, errors.New("verified audio replica unavailable")
}
func (d *dualStore) safeToEvict(id uploadIdentity) bool {
	a, b, _, e := d.roles()
	if e != nil {
		return false
	}
	for _, v := range []storageDestination{a, b} {
		ok, e := d.receipt(v.target, id)
		if e != nil || !ok {
			continue
		}
		if local, ok := v.remote.(*localAudioStore); ok && !local.available(id) {
			continue
		}
		return true
	}
	return false
}

// Called on each background step; persistent counters prevent spurious role
// changes on a single transient error or process restart.
func (d *dualStore) health(ctx context.Context) error {
	if time.Now().Before(d.nextProbe) {
		return nil
	}
	d.nextProbe = time.Now().Add(60 * time.Second)
	a, b, warning, e := d.roles()
	if e != nil {
		return e
	}
	probe := func(v storageDestination) error {
		c, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		return v.probe(c)
	}
	if probe(a) == nil {
		if warning == "active_unavailable" {
			warning = ""
		}
		if warning == "primary_failed" || warning == "repairing" || warning == "ready_to_switch_back" {
			if probe(b) != nil {
				warning = "primary_failed"
			} else {
				warning = "repairing"
			}
		}
		if warning == "repairing" {
			n, e := d.missing(b.target)
			if e != nil {
				return e
			}
			m, e := d.missing(a.target)
			if e != nil {
				return e
			}
			if n == 0 && m == 0 {
				warning = "ready_to_switch_back"
			}
		}
		_, e = d.s.db.Exec("UPDATE storage_roles SET failures=0,warning=? WHERE id=1 AND active=?", warning, a.target)
		return e
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, e = d.s.db.Exec("UPDATE storage_roles SET failures=failures+1,warning='active_unavailable' WHERE id=1 AND active=?", a.target); e != nil {
		return e
	}
	var n int
	if e = d.s.db.QueryRow("SELECT failures FROM storage_roles WHERE id=1").Scan(&n); e != nil {
		return e
	}
	if n >= 3 && probe(b) == nil {
		tx, er := d.s.db.Begin()
		if er != nil {
			return er
		}
		defer tx.Rollback()
		if _, e = tx.Exec("UPDATE storage_roles SET active=?,failures=0,warning='primary_failed' WHERE id=1 AND active=?", b.target, a.target); e != nil {
			return e
		}
		if _, e = tx.Exec("UPDATE remote_assets SET next_at=0 WHERE state='retry' AND EXISTS(SELECT 1 FROM record_library l WHERE l.device_id=remote_assets.device_id AND l.record_id=remote_assets.record_id AND l.cloud_deleted=0)"); e != nil {
			return e
		}
		return tx.Commit()
	}
	return e
}
func (d *dualStore) missing(target string) (int, error) {
	var n int
	e := d.s.db.QueryRow(`SELECT count(*) FROM remote_assets a JOIN record_library l USING(device_id,record_id)
 WHERE a.state='verified' AND l.cloud_deleted=0 AND NOT EXISTS(
 SELECT 1 FROM storage_copies c WHERE c.target=? AND c.device_id=a.device_id AND c.record_id=a.record_id
 AND c.format=a.format AND c.sha256=a.sha256 AND c.verified=1)`, target).Scan(&n)
	return n, e
}
func (d *dualStore) replicate(ctx context.Context) (bool, error) {
	d.copyMu.Lock()
	defer d.copyMu.Unlock()
	a, b, _, e := d.roles()
	if e != nil {
		return false, e
	}
	// Normally copy active -> standby. During recovery, records that had not
	// reached the promoted store before failover are repaired in reverse.
	for _, pair := range [][2]storageDestination{{a, b}, {b, a}} {
		src, dst := pair[0], pair[1]
		id := uploadIdentity{Protocol: 1}
		e = d.s.db.QueryRow(`SELECT a.device_id,a.record_id,a.format,a.sha256,u.size FROM remote_assets a
 JOIN uploads u USING(device_id,record_id,format,sha256) JOIN record_library l USING(device_id,record_id)
 JOIN storage_copies c USING(device_id,record_id,format,sha256)
 LEFT JOIN storage_copies x ON x.target=? AND x.device_id=a.device_id AND x.record_id=a.record_id AND x.format=a.format AND x.sha256=a.sha256
 WHERE a.state='verified' AND l.cloud_deleted=0 AND c.target=? AND c.verified=1
 AND COALESCE(x.verified,0)=0 AND COALESCE(x.next_at,0)<=?
 ORDER BY CASE a.format WHEN 'mp3' THEN 0 ELSE 1 END,a.device_id,a.record_id LIMIT 1`, dst.target, src.target, time.Now().Unix()).Scan(&id.Device, &id.Record, &id.Format, &id.SHA, &id.Bytes)
		if errors.Is(e, sql.ErrNoRows) {
			continue
		}
		if e != nil {
			return false, e
		}
		e = d.copy(ctx, src, dst, id)
		if e != nil {
			if er := d.recordCopy(dst.target, id, false); er != nil {
				return false, er
			}
			return true, nil
		}
		return true, d.recordCopy(dst.target, id, true)
	}
	return false, nil
}
func replicaPath(s *store, id uploadIdentity, target string) string {
	return filepath.Join(s.root, "objects", ".replica-part-"+hashHex([]byte(target+"\x00"+id.Device+"\x00"+id.Record+"\x00"+id.Format+"\x00"+id.SHA)))
}

// Persist range bytes in a private deterministic spool. A failed network
// request is truncated back to its last complete range; on restart the
// remaining ranges are downloaded, then the complete digest is verified.
func (d *dualStore) copy(ctx context.Context, src, dst storageDestination, id uploadIdentity) error {
	path := replicaPath(d.s, id, dst.target)
	release, e := d.s.reserveWork(path, id.Bytes)
	if e != nil {
		return e
	}
	defer release()
	reader, ok := src.remote.(remoteRangeReader)
	if !ok {
		return errors.New("storage source lacks range support")
	}
	f, e := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return errors.New("unsafe replica spool")
	}
	const chunk int64 = 4 << 20
	offset := st.Size()
	if offset > id.Bytes {
		if e = f.Truncate(0); e != nil {
			return e
		}
		offset = 0
	}
	// Only complete chunks (or a complete file) survive a process crash.
	if offset != id.Bytes && offset%chunk != 0 {
		offset -= offset % chunk
		if e = f.Truncate(offset); e != nil {
			return e
		}
	}
	if _, e = f.Seek(offset, io.SeekStart); e != nil {
		return e
	}
	for offset < id.Bytes {
		end := offset + chunk
		if end > id.Bytes {
			end = id.Bytes
		}
		r, e := reader.openRange(ctx, id, offset, end-1)
		if e != nil {
			return e
		}
		n, e := io.Copy(f, io.LimitReader(r, end-offset+1))
		ce := r.Close()
		if e != nil || ce != nil || n != end-offset {
			_ = f.Truncate(offset)
			_ = f.Sync()
			return errors.New("replica range interrupted")
		}
		if e = f.Sync(); e != nil {
			return e
		}
		offset = end
	}
	if e = f.Close(); e != nil {
		return e
	}
	if !verifyObject(path, id.Bytes, id.SHA) {
		_ = os.Remove(path)
		return errors.New("replica source checksum mismatch")
	}
	var deleted int64
	if e = d.s.db.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?", id.Device, id.Record).Scan(&deleted); e != nil || deleted != 0 {
		_ = os.Remove(path)
		return errors.New("record deleted")
	}
	if e = dst.remote.persist(ctx, id, path); e != nil {
		return e
	}
	return os.Remove(path)
}
func seedDual(tx *sql.Tx, home, backup string) error {
	if home == "" || backup == "" || home == backup {
		return errors.New("invalid storage targets")
	}
	if _, e := tx.Exec("INSERT OR IGNORE INTO storage_roles(id,active) VALUES(1,?)", home); e != nil {
		return e
	}
	_, e := tx.Exec(`INSERT OR IGNORE INTO storage_copies(target,device_id,record_id,format,sha256,verified)
 SELECT ?,device_id,record_id,format,sha256,1 FROM remote_assets WHERE state='verified'`, home)
	return e
}
