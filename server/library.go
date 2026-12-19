package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Record identity is scoped to the device. Never use a title or a client path
// as an object key. Preserve v2 live_records and existing upload receipts.
const librarySchema = `
CREATE TABLE IF NOT EXISTS record_library (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL,
 name TEXT NOT NULL, category TEXT NOT NULL DEFAULT '',
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>0),
 local_state TEXT NOT NULL DEFAULT 'unknown' CHECK(local_state IN ('unknown','present','absent')),
 cloud_deleted INTEGER NOT NULL DEFAULT 0, cleanup_pending INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(device_id,record_id),
 FOREIGN KEY(device_id,record_id) REFERENCES live_records(device_id,record_id)
);
INSERT OR IGNORE INTO record_library(device_id,record_id,name)
 SELECT device_id,record_id,created FROM live_records;
CREATE TABLE IF NOT EXISTS library_operations (
 device_id TEXT NOT NULL, request_id TEXT NOT NULL, record_id TEXT NOT NULL,
 action TEXT NOT NULL, name TEXT NOT NULL DEFAULT '', category TEXT NOT NULL DEFAULT '',
 expected_revision INTEGER NOT NULL, actor TEXT NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('pending','applied','failed')),
 error TEXT NOT NULL DEFAULT '', created INTEGER NOT NULL, finished INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(device_id,request_id),
 FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS library_one_pending
 ON library_operations(device_id,record_id) WHERE state='pending';
CREATE INDEX IF NOT EXISTS library_poll ON library_operations(device_id,state,created);
CREATE INDEX IF NOT EXISTS library_record_created ON live_records(created,device_id,record_id);
CREATE TABLE IF NOT EXISTS device_library_status (
 device_id TEXT PRIMARY KEY REFERENCES devices(id),
 capabilities TEXT NOT NULL, storage_used INTEGER NOT NULL CHECK(storage_used BETWEEN -1 AND 100),
 reported INTEGER NOT NULL
);
`

type libraryError struct {
	status        int
	code, message string
}

func (e *libraryError) Error() string               { return e.message }
func liberr(status int, code, message string) error { return &libraryError{status, code, message} }
func libraryFail(w http.ResponseWriter, err error) {
	var e *libraryError
	if !errors.As(err, &e) {
		e = &libraryError{503, "storage_unavailable", "Database or file storage is unavailable; retry later."}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.status)
	writeJSON(w, map[string]string{"code": e.code, "message": e.message})
}
func recordMissing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return liberr(404, "record_not_found", "Recording not found.")
	}
	return err
}
func validLabel(v string, max int, empty bool) bool {
	if !utf8.ValidString(v) || len(v) > max || strings.TrimSpace(v) != v || (!empty && v == "") {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func (a *api) registerRecord(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", 405)
		return
	}
	var m struct {
		liveMetadata
		Name    string `json:"name,omitempty"`
		Primary string `json:"primary_format,omitempty"`
	}
	if readJSON(w, r, &m) != nil || !validHex(m.Device, 16) || !validHex(m.Record, 32) || m.Type < 0 || m.Type > 32 || len(m.Created) == 0 || len(m.Created) > 128 {
		http.Error(w, "invalid record metadata", 400)
		return
	}
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.deviceOK(r, m.Device) {
		http.Error(w, "device token invalid or revoked", 401)
		return
	}
	android, modelErr := androidModel(s.db, m.Device)
	if modelErr != nil {
		libraryFail(w, modelErr)
		return
	}
	if android {
		http.Error(w, "Android recording admission required", 409)
		return
	}
	tx, e := s.db.Begin()
	if e != nil {
		http.Error(w, "record storage unavailable", 503)
		return
	}
	defer tx.Rollback()
	fail := func() { http.Error(w, "record storage unavailable", 503) }
	if _, e = tx.Exec("INSERT OR IGNORE INTO live_records(device_id,record_id,record_type,created) VALUES(?,?,?,?)", m.Device, m.Record, m.Type, m.Created); e != nil {
		fail()
		return
	}
	var typ int
	var created string
	if e = tx.QueryRow("SELECT record_type,created FROM live_records WHERE device_id=? AND record_id=?", m.Device, m.Record).Scan(&typ, &created); e != nil {
		fail()
		return
	}
	if typ != m.Type || created != m.Created {
		http.Error(w, "record metadata changed", 409)
		return
	}
	if m.Primary != "" {
		if m.Primary != "mp3" && m.Primary != "wav" {
			http.Error(w, "invalid primary format", 400)
			return
		}
		if _, e = tx.Exec("INSERT OR IGNORE INTO record_primary(device_id,record_id,format) VALUES(?,?,?)", m.Device, m.Record, m.Primary); e != nil {
			fail()
			return
		}
		var f string
		if e = tx.QueryRow("SELECT format FROM record_primary WHERE device_id=? AND record_id=?", m.Device, m.Record).Scan(&f); e != nil || f != m.Primary {
			http.Error(w, "primary format changed", 409)
			return
		}
	}
	name := m.Created
	if validLabel(m.Name, 256, false) {
		name = m.Name
	}
	if _, e = tx.Exec("INSERT OR IGNORE INTO record_library(device_id,record_id,name) VALUES(?,?,?)", m.Device, m.Record, name); e != nil {
		fail()
		return
	}
	if name != m.Created {
		if _, e = tx.Exec("UPDATE record_library SET name=?,revision=revision+1 WHERE device_id=? AND record_id=? AND name=? AND cloud_deleted=0", name, m.Device, m.Record, m.Created); e != nil {
			fail()
			return
		}
	}
	var deleted int64
	if e = tx.QueryRow("SELECT cloud_deleted FROM record_library WHERE device_id=? AND record_id=?", m.Device, m.Record).Scan(&deleted); e != nil {
		fail()
		return
	}
	if deleted != 0 {
		http.Error(w, "record cloud copy explicitly deleted; do not re-register", 410)
		return
	}
	if e = tx.Commit(); e != nil {
		fail()
		return
	}
	writeJSON(w, map[string]string{"record_id": m.Record})
}

// Called inside the same mutex as the upload status/chunk/commit transaction.
// Different devices may use the same record_id; different digests for a single
// original asset are refused, not treated as additional recordings.
func (a *api) admitProductionUpload(w http.ResponseWriter, id uploadIdentity) bool {
	if !a.admitAndroidAsset(w, id) {
		return false
	}
	var typ int
	var deleted int64
	e := a.s.db.QueryRow(`SELECT r.record_type,l.cloud_deleted FROM live_records r JOIN record_library l USING(device_id,record_id)
 WHERE r.device_id=? AND r.record_id=?`, id.Device, id.Record).Scan(&typ, &deleted)
	if errors.Is(e, sql.ErrNoRows) {
		http.Error(w, "record not admitted or invalid format", 403)
		return false
	}
	if e != nil {
		http.Error(w, "storage unavailable", 503)
		return false
	}
	var primary string
	if e = safePrimaryFormat(a.s, id, &primary); e != nil {
		http.Error(w, "storage unavailable", 503)
		return false
	}
	var companion int
	if primary == "wav" && id.Format == "mp3" {
		if e = a.s.db.QueryRow("SELECT count(*) FROM android_companions WHERE device_id=? AND record_id=? AND format='mp3' AND size=? AND sha256=?", id.Device, id.Record, id.Bytes, id.SHA).Scan(&companion); e != nil {
			http.Error(w, "storage unavailable", 503)
			return false
		}
	}
	if (primary == "wav" && id.Format != "wav" && companion == 0) || typ == 7 && id.Format == "wav" && primary == "" {
		http.Error(w, "record not admitted or invalid format", 403)
		return false
	}
	if deleted != 0 {
		http.Error(w, "record cloud copy explicitly deleted; do not re-upload", 410)
		return false
	}
	var n int
	e = a.s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=? AND format=? AND sha256<>?", id.Device, id.Record, id.Format, id.SHA).Scan(&n)
	if e != nil {
		http.Error(w, "storage unavailable", 503)
		return false
	}
	if n != 0 {
		http.Error(w, "asset identity conflict", 409)
		return false
	}
	return true
}

type libraryAsset struct {
	Format         string `json:"format"`
	Size           int64  `json:"size"`
	SHA            string `json:"sha256"`
	Offset         int64  `json:"offset"`
	Verified       bool   `json:"verified"`
	RemoteVerified bool   `json:"remote_verified"`
}
type libraryRecord struct {
	Device             string         `json:"device_id"`
	Record             string         `json:"record_id"`
	Type               int            `json:"record_type"`
	Created            string         `json:"created"`
	Name               string         `json:"name"`
	Category           string         `json:"category"`
	Revision           int64          `json:"revision"`
	Local              string         `json:"local_state"`
	CloudDeleted       int64          `json:"cloud_deleted_at"`
	CleanupPending     bool           `json:"cleanup_pending"`
	Assets             []libraryAsset `json:"assets"`
	CloudState         string         `json:"cloud_state"`
	LocalDeleteAllowed bool           `json:"local_delete_allowed"`
	DurationMS         int64          `json:"duration_ms"`
	ASRState           string         `json:"asr_state"`
	ProofState         string         `json:"proof_state"`
	SummaryDone        bool           `json:"summary_done"`
	SummaryState       string         `json:"summary_state"`
	DisplayTitle       string         `json:"display_title,omitempty"`
	Source             string         `json:"source,omitempty"`
	OriginalFilename   string         `json:"original_filename,omitempty"`
}

const librarySelect = `SELECT r.device_id,r.record_id,r.record_type,r.created,l.name,l.category,l.revision,l.local_state,l.cloud_deleted,l.cleanup_pending
 FROM live_records r JOIN record_library l USING(device_id,record_id)`

type scanner interface{ Scan(...any) error }

func scanLibrary(row scanner) (libraryRecord, error) {
	var v libraryRecord
	e := row.Scan(&v.Device, &v.Record, &v.Type, &v.Created, &v.Name, &v.Category, &v.Revision, &v.Local, &v.CloudDeleted, &v.CleanupPending)
	return v, e
}

// No storage URL, path, device token, or upload receipt is returned to clients.
func (s *store) fillAssets(v *libraryRecord) error {
	v.Assets = []libraryAsset{}
	if v.Device == importNamespace {
		v.Source = "import"
		if e := s.db.QueryRow("SELECT original_filename FROM manual_imports WHERE record_id=?", v.Record).Scan(&v.OriginalFilename); e != nil {
			return e
		}
	}
	// A manual rename always takes precedence. Keep original name and identity.
	if e := s.db.QueryRow(`SELECT COALESCE((SELECT result FROM ai_jobs j WHERE j.device_id=? AND j.record_id=? AND j.kind='title' AND j.state='done' AND NOT EXISTS(SELECT 1 FROM library_operations o WHERE o.device_id=j.device_id AND o.record_id=j.record_id AND o.action='rename' AND o.state='applied')),'' )`, v.Device, v.Record).Scan(&v.DisplayTitle); e != nil {
		return e
	}
	if e := s.db.QueryRow(`SELECT COALESCE((SELECT duration_ms FROM audio_metadata WHERE device_id=? AND record_id=? ORDER BY duration_ms DESC,format LIMIT 1),0),COALESCE((SELECT state FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr' AND template=''),''),COALESCE((SELECT state FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='proofread' AND template=''),''),EXISTS(SELECT 1 FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='summary' AND state='done' AND length(trim(result))>0),
 COALESCE((SELECT state FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='summary'
  AND (state IN ('running','queued','retry','blocked') OR (state='done' AND length(trim(result))>0))
  ORDER BY CASE state WHEN 'running' THEN 1 WHEN 'queued' THEN 2 WHEN 'retry' THEN 3 WHEN 'done' THEN 4 ELSE 5 END LIMIT 1),'')`, v.Device, v.Record, v.Device, v.Record, v.Device, v.Record, v.Device, v.Record, v.Device, v.Record).Scan(&v.DurationMS, &v.ASRState, &v.ProofState, &v.SummaryDone, &v.SummaryState); e != nil {
		return e
	}
	if v.CloudDeleted != 0 {
		v.CloudState = "deleted"
		return nil
	}
	var primary string
	if e := s.db.QueryRow("SELECT COALESCE((SELECT format FROM record_primary WHERE device_id=? AND record_id=?),'mp3')", v.Device, v.Record).Scan(&primary); e != nil {
		return e
	}
	rows, e := s.db.Query("SELECT u.format,u.size,u.sha256,u.offset,u.receipt<>'',COALESCE(a.state,'')='verified' FROM uploads u LEFT JOIN remote_assets a USING(device_id,record_id,format,sha256) WHERE u.device_id=? AND u.record_id=? ORDER BY u.format", v.Device, v.Record)
	if e != nil {
		return e
	}
	defer rows.Close()
	primaryReady := false
	for rows.Next() {
		var a libraryAsset
		if e = rows.Scan(&a.Format, &a.Size, &a.SHA, &a.Offset, &a.Verified, &a.RemoteVerified); e != nil {
			return e
		}
		if s.remoteReader() != nil {
			if d, ok := s.phaseB.remote.(*localAudioStore); ok && a.RemoteVerified {
				a.RemoteVerified = d.available(uploadIdentity{1, v.Device, v.Record, a.Format, a.Size, a.SHA})
			}
			a.Verified = a.Verified && a.RemoteVerified && a.Offset == a.Size
		} else if a.Verified {
			st, err := os.Lstat(s.objectPath(uploadIdentity{1, v.Device, v.Record, a.Format, a.Size, a.SHA}))
			a.Verified = err == nil && st.Mode().IsRegular() && st.Size() == a.Size && a.Offset == a.Size
		}
		primaryReady = primaryReady || (a.Format == primary && a.Verified)
		v.Assets = append(v.Assets, a)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	v.CloudState = "uploading"
	if primaryReady {
		v.CloudState = "complete"
	}
	// Until the E1 command executor is implemented and accepted, never
	// authorize device-local deletion, even with a verified remote copy.
	v.LocalDeleteAllowed = false
	return nil
}
func (s *store) getLibrary(device, record string) (libraryRecord, error) {
	v, e := scanLibrary(s.db.QueryRow(librarySelect+" WHERE r.device_id=? AND r.record_id=?", device, record))
	if e != nil {
		return v, recordMissing(e)
	}
	e = s.fillAssets(&v)
	return v, e
}

func numberParam(r *http.Request, k string, def, min, max int) (int, error) {
	v := r.URL.Query().Get(k)
	if v == "" {
		return def, nil
	}
	x, e := strconv.Atoi(v)
	if e != nil || x < min || x > max {
		return 0, liberr(400, "invalid_pagination", "Invalid pagination parameter.")
	}
	return x, nil
}
func (s *store) listLibrary(r *http.Request, device string, admin bool) (any, error) {
	limit, e := numberParam(r, "limit", 20, 1, 100)
	if e != nil {
		return nil, e
	}
	offset, e := numberParam(r, "offset", 0, 0, 1000000)
	if e != nil {
		return nil, e
	}
	q := r.URL.Query()
	if len(q.Get("q")) > 256 || len(q.Get("category")) > 128 {
		return nil, liberr(400, "invalid_filter", "Search or category is too long.")
	}
	where := " WHERE 1=1"
	args := []any{}
	if device != "" {
		where += " AND r.device_id=?"
		args = append(args, device)
	}
	if q.Get("include_deleted") != "1" {
		where += " AND l.cloud_deleted=0"
	}
	if q.Has("category") {
		where += " AND l.category=?"
		args = append(args, q.Get("category"))
	}
	if search := q.Get("q"); search != "" {
		where += " AND (instr(lower(l.name||' '||r.created||' '||l.category),lower(?))>0"
		args = append(args, search)
		if admin {
			where += " OR EXISTS(SELECT 1 FROM ai_jobs j WHERE j.device_id=r.device_id AND j.record_id=r.record_id AND j.state='done' AND instr(lower(j.result),lower(?))>0) OR EXISTS(SELECT 1 FROM transcript_edits e WHERE e.device_id=r.device_id AND e.record_id=r.record_id AND e.revision=(SELECT max(revision) FROM transcript_edits v WHERE v.device_id=e.device_id AND v.record_id=e.record_id) AND instr(lower(e.text),lower(?))>0) OR (r.device_id='00000000000000000000000000000000' AND EXISTS(SELECT 1 FROM manual_imports m WHERE m.record_id=r.record_id AND instr(lower(m.original_filename),lower(?))>0))"
			args = append(args, search, search, search)
		}
		where += ")"
	}
	if !admin && device == "" {
		return nil, liberr(401, "device_required", "Device authentication required.")
	}
	var total int64
	e = s.db.QueryRow("SELECT count(*) FROM live_records r JOIN record_library l USING(device_id,record_id)"+where, args...).Scan(&total)
	if e != nil {
		return nil, e
	}
	args = append(args, limit, offset)
	rows, e := s.db.Query(librarySelect+where+" ORDER BY r.created DESC,r.device_id,r.record_id LIMIT ? OFFSET ?", args...)
	if e != nil {
		return nil, e
	}
	entries := []libraryRecord{}
	for rows.Next() {
		v, e := scanLibrary(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		entries = append(entries, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	for i := range entries {
		if e = s.fillAssets(&entries[i]); e != nil {
			return nil, e
		}
	}
	return map[string]any{"items": entries, "total": total, "limit": limit, "offset": offset}, nil
}

type libraryAction struct {
	Device   string `json:"device_id"`
	Record   string `json:"record_id"`
	Request  string `json:"request_id"`
	Action   string `json:"action"`
	Name     string `json:"name,omitempty"`
	Category string `json:"category,omitempty"`
	Revision int64  `json:"expected_revision"`
}
type libraryOperation struct {
	libraryAction
	Actor    string `json:"actor"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Created  int64  `json:"created_at"`
	Finished int64  `json:"finished_at,omitempty"`
}

const operationSelect = `SELECT device_id,record_id,request_id,action,name,category,expected_revision,actor,state,error,created,finished FROM library_operations`

func scanOperation(row scanner) (libraryOperation, error) {
	var v libraryOperation
	e := row.Scan(&v.Device, &v.Record, &v.Request, &v.Action, &v.Name, &v.Category, &v.Revision, &v.Actor, &v.State, &v.Error, &v.Created, &v.Finished)
	return v, e
}
func (s *store) getOperation(device, request string) (libraryOperation, error) {
	return scanOperation(s.db.QueryRow(operationSelect+" WHERE device_id=? AND request_id=?", device, request))
}
func (s *store) operations(device, record string, pending bool, limit, offset int) ([]libraryOperation, error) {
	q := operationSelect + " WHERE 1=1"
	args := []any{}
	if device != "" {
		q += " AND device_id=?"
		args = append(args, device)
	}
	if record != "" {
		q += " AND record_id=?"
		args = append(args, record)
	}
	if pending {
		q += " AND state='pending'"
	}
	q += " ORDER BY created,request_id LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, e := s.db.Query(q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []libraryOperation{}
	for rows.Next() {
		v, e := scanOperation(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func validateAction(a libraryAction, admin bool) error {
	if !validHex(a.Device, 16) || !validHex(a.Record, 32) || !validHex(a.Request, 16) || a.Revision < 1 {
		return liberr(400, "invalid_action", "Device, record, request ID or revision is invalid.")
	}
	switch a.Action {
	case "rename":
		if !validLabel(a.Name, 256, false) || a.Category != "" {
			return liberr(400, "invalid_name", "Invalid recording name.")
		}
	case "set_category":
		if !validLabel(a.Category, 128, true) || a.Name != "" {
			return liberr(400, "invalid_category", "Invalid category.")
		}
	case "delete_cloud", "delete_both", "delete_local", "restore_local":
		if a.Name != "" || a.Category != "" {
			return liberr(400, "invalid_action", "Unexpected metadata.")
		}
		if !admin && a.Action != "delete_cloud" {
			return liberr(400, "use_device_report", "Report local changes or acknowledge a command after applying it.")
		}
	default:
		return liberr(400, "invalid_action", "Unknown action.")
	}
	return nil
}

func (s *store) applyAction(a libraryAction, admin bool) (libraryOperation, error) {
	var zero libraryOperation
	if e := validateAction(a, admin); e != nil {
		return zero, e
	}
	actor := "device"
	if admin {
		actor = "admin"
	}
	if old, e := s.getOperation(a.Device, a.Request); e == nil {
		if old.libraryAction != a || old.Actor != actor {
			return zero, liberr(409, "request_id_conflict", "Request ID already used for another operation.")
		}
		if old.Action == "delete_cloud" {
			if e = s.cleanupRecord(a.Device, a.Record); e != nil {
				return zero, e
			}
		}
		return old, nil
	} else if !errors.Is(e, sql.ErrNoRows) {
		return zero, e
	}
	v, e := s.getLibrary(a.Device, a.Record)
	if e != nil {
		return zero, e
	}
	if v.Revision != a.Revision {
		return zero, liberr(409, "revision_conflict", "Recording changed; reload and try again.")
	}
	var pending int
	if e = s.db.QueryRow("SELECT count(*) FROM library_operations WHERE device_id=? AND record_id=? AND state='pending'", a.Device, a.Record).Scan(&pending); e != nil {
		return zero, e
	}
	if pending != 0 {
		return zero, liberr(409, "command_pending", "A device operation is already pending.")
	}
	if a.Action == "delete_local" {
		return zero, liberr(409, "remote_storage_not_verified", "Local-only deletion requires a verified private remote copy (Phase B).")
	}
	if v.CloudDeleted != 0 && a.Action != "rename" && a.Action != "set_category" {
		return zero, liberr(409, "cloud_deleted", "Cloud copy was deleted.")
	}
	if (a.Action == "delete_both" || a.Action == "restore_local") && v.CloudState != "complete" {
		return zero, liberr(409, "record_incomplete", "Wait for primary audio to be verified before this operation.")
	}
	state := "applied"
	now := time.Now().Unix()
	finished := now
	if v.Source == "import" && (a.Action == "delete_both" || a.Action == "restore_local") {
		return zero, liberr(409, "import_only", "This recording has no device copy.")
	}
	if admin && v.Source != "import" && (a.Action == "rename" || a.Action == "delete_both" || a.Action == "restore_local") {
		var active int
		if e = s.db.QueryRow("SELECT count(*) FROM devices WHERE id=? AND revoked=0", a.Device).Scan(&active); e != nil {
			return zero, e
		}
		if active == 0 {
			return zero, liberr(409, "device_unbound", "Bind the recording device before requesting local changes.")
		}
		var caps string
		e = s.db.QueryRow("SELECT capabilities FROM device_library_status WHERE device_id=?", a.Device).Scan(&caps)
		if errors.Is(e, sql.ErrNoRows) || (e == nil && !strings.Contains(","+caps+",", ","+a.Action+",")) {
			return zero, liberr(409, "device_upgrade_required", "This device has not advertised support for this file operation; update its Agent first.")
		}
		if e != nil {
			return zero, e
		}
		state = "pending"
		finished = 0
	}
	tx, e := s.db.Begin()
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`INSERT INTO library_operations(device_id,request_id,record_id,action,name,category,expected_revision,actor,state,created,finished)
 VALUES(?,?,?,?,?,?,?,?,?,?,?)`, a.Device, a.Request, a.Record, a.Action, a.Name, a.Category, a.Revision, actor, state, now, finished); e != nil {
		return zero, e
	}
	switch a.Action {
	case "rename":
		_, e = tx.Exec("UPDATE record_library SET name=?,revision=revision+1 WHERE device_id=? AND record_id=?", a.Name, a.Device, a.Record)
	case "set_category":
		_, e = tx.Exec("UPDATE record_library SET category=?,revision=revision+1 WHERE device_id=? AND record_id=?", a.Category, a.Device, a.Record)
	case "delete_cloud":
		_, e = tx.Exec("UPDATE record_library SET cloud_deleted=?,cleanup_pending=1,revision=revision+1 WHERE device_id=? AND record_id=?", now, a.Device, a.Record)
	default:
		_, e = tx.Exec("UPDATE record_library SET revision=revision+1 WHERE device_id=? AND record_id=?", a.Device, a.Record)
	}
	if e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	if a.Action == "delete_cloud" {
		if e = s.cleanupRecord(a.Device, a.Record); e != nil {
			return zero, e
		}
	}
	return s.getOperation(a.Device, a.Request)
}

type libraryAck struct {
	Device  string `json:"device_id"`
	Request string `json:"request_id"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
}

func (s *store) acknowledge(a libraryAck) (libraryOperation, error) {
	var zero libraryOperation
	if !validHex(a.Device, 16) || !validHex(a.Request, 16) || (a.State != "applied" && a.State != "failed") || !validLabel(a.Error, 256, true) || (a.State == "applied" && a.Error != "") || (a.State == "failed" && a.Error == "") {
		return zero, liberr(400, "invalid_ack", "Invalid command acknowledgement.")
	}
	op, e := s.getOperation(a.Device, a.Request)
	if e != nil {
		return zero, recordMissing(e)
	}
	if op.Actor != "admin" || (op.Action != "rename" && op.Action != "restore_local" && op.Action != "delete_local" && op.Action != "delete_both") {
		return zero, liberr(409, "invalid_command", "Operation does not require device acknowledgement.")
	}
	if op.State != "pending" {
		if op.State != a.State || op.Error != a.Error {
			return zero, liberr(409, "ack_conflict", "Command already has a different outcome.")
		}
		if op.Action == "delete_both" && op.State == "applied" {
			if e = s.cleanupRecord(op.Device, op.Record); e != nil {
				return zero, e
			}
		}
		return op, nil
	}
	tx, e := s.db.Begin()
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	if _, e = tx.Exec("UPDATE library_operations SET state=?,error=?,finished=? WHERE device_id=? AND request_id=?", a.State, a.Error, now, a.Device, a.Request); e != nil {
		return zero, e
	}
	if a.State == "applied" {
		switch op.Action {
		case "delete_both":
			_, e = tx.Exec("UPDATE record_library SET cloud_deleted=?,cleanup_pending=1,local_state='absent',revision=revision+1 WHERE device_id=? AND record_id=?", now, op.Device, op.Record)
		case "delete_local":
			_, e = tx.Exec("UPDATE record_library SET local_state='absent',revision=revision+1 WHERE device_id=? AND record_id=?", op.Device, op.Record)
		case "restore_local":
			_, e = tx.Exec("UPDATE record_library SET local_state='present',revision=revision+1 WHERE device_id=? AND record_id=?", op.Device, op.Record)
		default:
			_, e = tx.Exec("UPDATE record_library SET revision=revision+1 WHERE device_id=? AND record_id=?", op.Device, op.Record)
		}
	} else {
		_, e = tx.Exec("UPDATE record_library SET revision=revision+1 WHERE device_id=? AND record_id=?", op.Device, op.Record)
	}
	if e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	if op.Action == "delete_both" && a.State == "applied" {
		if e = s.cleanupRecord(op.Device, op.Record); e != nil {
			return zero, e
		}
	}
	return s.getOperation(a.Device, a.Request)
}

// Devices report observed local state, never grant themselves a cloud receipt.
// Repeated reports with the stale revision can succeed if already identical.
type libraryReport struct {
	Device         string `json:"device_id"`
	Record         string `json:"record_id"`
	Revision       int64  `json:"expected_revision"`
	Local          string `json:"local_state"`
	ExplicitDelete bool   `json:"explicit_delete,omitempty"`
}

func (s *store) reportLocal(a libraryReport) (libraryRecord, error) {
	var zero libraryRecord
	if !validHex(a.Record, 32) || a.Revision < 1 || (a.Local != "present" && a.Local != "absent" && a.Local != "unknown") {
		return zero, liberr(400, "invalid_report", "Invalid local state report.")
	}
	v, e := s.getLibrary(a.Device, a.Record)
	if e != nil {
		return zero, e
	}
	if v.Local == a.Local && (!a.ExplicitDelete || v.CloudDeleted != 0) {
		return v, nil
	}
	if v.Revision != a.Revision {
		return zero, liberr(409, "revision_conflict", "Reload recording state before reporting changes.")
	}
	var pending int
	if e = s.db.QueryRow("SELECT count(*) FROM library_operations WHERE device_id=? AND record_id=? AND state='pending'", a.Device, a.Record).Scan(&pending); e != nil {
		return zero, e
	}
	if pending != 0 {
		return zero, liberr(409, "command_pending", "Acknowledge pending command before reporting changes.")
	}
	// An explicit native deletion is different from an unexplained missing
	// file. Preserve any complete receipt (even one awaiting cloud transfer).
	if a.ExplicitDelete && a.Local == "absent" && v.CloudDeleted == 0 {
		var complete int
		if e = s.db.QueryRow("SELECT count(*) FROM uploads WHERE device_id=? AND record_id=? AND receipt<>''", a.Device, a.Record).Scan(&complete); e != nil {
			return zero, e
		}
		if complete == 0 {
			if _, e = s.db.Exec("UPDATE record_library SET local_state='absent',cloud_deleted=?,cleanup_pending=1,revision=revision+1 WHERE device_id=? AND record_id=?", time.Now().Unix(), a.Device, a.Record); e != nil {
				return zero, e
			}
			return s.getLibrary(a.Device, a.Record)
		}
	}
	if v.Local == a.Local {
		return v, nil
	}
	if _, e = s.db.Exec("UPDATE record_library SET local_state=?,revision=revision+1 WHERE device_id=? AND record_id=?", a.Local, a.Device, a.Record); e != nil {
		return zero, e
	}
	return s.getLibrary(a.Device, a.Record)
}

// Durable tombstone precedes unlink. Keep upload identities for audit/no
// resurrection. A crash between unlink and DB update is retried at startup.
func (s *store) cleanupRecord(device, record string) error {
	var pending int
	if e := s.db.QueryRow("SELECT cleanup_pending FROM record_library WHERE device_id=? AND record_id=? AND cloud_deleted<>0", device, record).Scan(&pending); e != nil {
		return e
	}
	if pending == 0 {
		return nil
	}
	var imagePending int
	if e := s.db.QueryRow("SELECT count(*) FROM image_record_links i JOIN image_documents d USING(device_id,document_id) WHERE i.device_id=? AND i.record_id=? AND d.state<>'deleted'", device, record).Scan(&imagePending); e != nil {
		return e
	}
	if imagePending > 0 {
		return nil
	}
	remotePending, err := s.remoteCleanupPending(device, record)
	if err != nil {
		return err
	}
	if remotePending {
		return nil // Stage B worker deletes remote keys before local cleanup.
	}
	rows, e := s.db.Query("SELECT format,size,sha256 FROM uploads WHERE device_id=? AND record_id=?", device, record)
	if e != nil {
		return e
	}
	ids := []uploadIdentity{}
	for rows.Next() {
		id := uploadIdentity{Protocol: 1, Device: device, Record: record}
		if e = rows.Scan(&id.Format, &id.Bytes, &id.SHA); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, id := range ids {
		if e = os.Remove(s.objectPath(id)); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	dir, e := os.Open(filepath.Join(s.root, "objects"))
	if e != nil {
		return e
	}
	e = dir.Sync()
	ce := dir.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM pwa_summary_todos WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM pwa_record_preferences WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM ai_timed_segments WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM tencent_tasks WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM ai_segments WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM pwa_transcript_annotations WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM transcript_edits WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM ai_jobs WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE uploads SET receipt='',offset=0 WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE record_library SET cleanup_pending=0 WHERE device_id=? AND record_id=?", device, record); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *store) finishCloudDeletes() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, e := s.db.Query("SELECT device_id,record_id FROM record_library WHERE cleanup_pending=1 AND cloud_deleted<>0")
	if e != nil {
		return e
	}
	ids := [][2]string{}
	for rows.Next() {
		var v [2]string
		if e = rows.Scan(&v[0], &v[1]); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, v := range ids {
		if e = s.cleanupRecord(v[0], v[1]); e != nil {
			return e
		}
	}
	return nil
}

func (s *store) openAudio(device, record, format string) (*os.File, libraryAsset, string, error) {
	var a libraryAsset
	if !allowedImportFormat(format) || (device != importNamespace && format != "mp3" && format != "wav") {
		return nil, a, "", liberr(400, "invalid_format", "Choose mp3 or wav.")
	}
	v, e := s.getLibrary(device, record)
	if e != nil {
		return nil, a, "", e
	}
	if v.CloudDeleted != 0 {
		return nil, a, "", liberr(410, "cloud_deleted", "Cloud copy was deleted.")
	}
	for _, asset := range v.Assets {
		if asset.Format == format {
			a = asset
			break
		}
	}
	if !a.Verified {
		return nil, a, "", liberr(409, "asset_not_verified", "Audio is not yet verified or storage is unavailable.")
	}
	f, e := os.Open(s.objectPath(uploadIdentity{1, device, record, format, a.Size, a.SHA}))
	if e != nil {
		return nil, a, "", e
	}
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() != a.Size {
		f.Close()
		return nil, a, "", liberr(503, "asset_unavailable", "Stored audio is unavailable.")
	}
	return f, a, v.Name, nil
}

// Library endpoints use query identifiers for GET and body identifiers for POST.
// Authentication and state-changing transactions share the store lock. Audio
// gets an open FD then releases the lock before potentially long streaming.
func (a *api) library(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	admin := strings.HasPrefix(r.URL.Path, "/v1/admin/")
	mut := r.Method == "POST"
	if r.Method != "GET" && r.Method != "HEAD" && !mut {
		libraryFail(w, liberr(405, "method_not_allowed", "Method not allowed."))
		return
	}
	// A slow unauthenticated client must not hold the database mutex.
	if mut {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		if err != nil {
			libraryFail(w, liberr(400, "invalid_json", "Invalid or oversized JSON body."))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
	}
	s := a.s
	s.mu.Lock()
	locked := true
	defer func() {
		if locked {
			s.mu.Unlock()
		}
	}()
	fail := func(e error) { libraryFail(w, e) }
	if admin && !a.adminOK(r, mut) {
		code := 401
		if mut {
			code = 403
		}
		fail(liberr(code, "admin_required", "Login and CSRF token required."))
		return
	}
	q := r.URL.Query()
	device, record := q.Get("device_id"), q.Get("record_id")
	if !mut {
		if device != "" && !validHex(device, 16) || record != "" && !validHex(record, 32) {
			fail(liberr(400, "invalid_identity", "Invalid device or record ID."))
			return
		}
		if !admin && !s.deviceOK(r, device) {
			fail(liberr(401, "device_required", "Device token invalid or revoked."))
			return
		}
	}
	result := func(v any, e error) {
		if e != nil {
			fail(e)
			return
		}
		writeJSON(w, v)
	}
	badMethod := func() { fail(liberr(405, "method_not_allowed", "Method not allowed.")) }
	badBody := func() { fail(liberr(400, "invalid_json", "Invalid JSON body.")) }
	deviceAuth := func(id string) bool {
		if admin {
			return true
		}
		if !s.deviceOK(r, id) {
			fail(liberr(401, "device_required", "Device token invalid or revoked."))
			return false
		}
		return true
	}
	switch r.URL.Path {
	case "/v1/admin/records", "/v3/device/library":
		if r.Method != "GET" {
			badMethod()
			return
		}
		v, e := s.listLibrary(r, device, admin)
		result(v, e)
	case "/v1/admin/record", "/v3/device/library/record":
		if r.Method != "GET" {
			badMethod()
			return
		}
		v, e := s.getLibrary(device, record)
		result(v, e)
	case "/v1/admin/records/audio", "/v3/device/library/audio":
		if r.Method != "GET" && r.Method != "HEAD" {
			badMethod()
			return
		}
		var f *os.File
		var asset libraryAsset
		var name string
		var e error
		reader := s.remoteReader()
		if reader != nil {
			v, err := s.getLibrary(device, record)
			if err != nil {
				fail(err)
				return
			}
			if v.CloudDeleted != 0 {
				fail(liberr(410, "cloud_deleted", "Cloud copy was deleted."))
				return
			}
			format := q.Get("format")
			if !allowedImportFormat(format) || (device != importNamespace && format != "mp3" && format != "wav") {
				fail(liberr(400, "invalid_format", "Choose mp3 or wav."))
				return
			}
			for _, item := range v.Assets {
				if item.Format == format {
					asset = item
					break
				}
			}
			if !asset.Verified || !asset.RemoteVerified {
				fail(liberr(409, "asset_not_verified", "Wait for server storage verification."))
				return
			}
			name = v.Name
		} else {
			f, asset, name, e = s.openAudio(device, record, q.Get("format"))
			if e != nil {
				fail(e)
				return
			}
			defer f.Close()
		}
		s.mu.Unlock()
		locked = false
		contentType := recordingContentType(asset.Format)
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("ETag", fmt.Sprintf("%q", asset.SHA))
		w.Header().Set("X-Content-SHA256", asset.SHA)
		if q.Get("download") == "1" {
			name = strings.Map(func(r rune) rune {
				if r == '/' || r == '\\' || unicode.IsControl(r) {
					return '_'
				}
				return r
			}, name)
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "." + asset.Format}))
		}
		if reader != nil {
			serveRemoteAudio(w, r, reader, uploadIdentity{1, device, record, asset.Format, asset.Size, asset.SHA})
			return
		}
		// Bound slow clients by resetting the write deadline per chunk.
		localReader := &deadlineReadSeeker{ReadSeeker: f, response: http.NewResponseController(w)}
		http.ServeContent(w, r, "audio."+asset.Format, time.Time{}, localReader)
	case "/v1/admin/records/action", "/v3/device/library/action":
		if !mut {
			badMethod()
			return
		}
		var req libraryAction
		if readJSON(w, r, &req) != nil {
			badBody()
			return
		}
		if !deviceAuth(req.Device) {
			return
		}
		v, e := s.applyAction(req, admin)
		result(v, e)
	case "/v1/admin/records/categories":
		if r.Method != "GET" {
			badMethod()
			return
		}
		v, e := s.categories(device)
		result(map[string]any{"items": v}, e)
	case "/v1/admin/devices/library-status":
		if r.Method != "GET" {
			badMethod()
			return
		}
		v, e := s.listDeviceLibraryStatus(device)
		result(map[string]any{"items": v}, e)
	case "/v3/device/library/status":
		if !mut {
			badMethod()
			return
		}
		var req deviceLibraryStatusRequest
		if readJSON(w, r, &req) != nil {
			badBody()
			return
		}
		if !deviceAuth(req.Device) {
			return
		}
		v, e := s.saveDeviceLibraryStatus(req)
		if e == nil {
			e = s.db.QueryRow("SELECT COALESCE((SELECT backup_original FROM sync_settings WHERE id=1),0)").Scan(&v.BackupOriginal)
		}
		result(v, e)
	case "/v1/admin/records/commands", "/v3/device/library/commands":
		if r.Method != "GET" {
			badMethod()
			return
		}
		limit, e := numberParam(r, "limit", 20, 1, 100)
		if e != nil {
			fail(e)
			return
		}
		offset, e := numberParam(r, "offset", 0, 0, 1000000)
		if e != nil {
			fail(e)
			return
		}
		v, e := s.operations(device, record, !admin || q.Get("pending") == "1", limit, offset)
		result(map[string]any{"items": v}, e)
	case "/v3/device/library/ack":
		if !mut {
			badMethod()
			return
		}
		var req libraryAck
		if readJSON(w, r, &req) != nil {
			badBody()
			return
		}
		if !deviceAuth(req.Device) {
			return
		}
		v, e := s.acknowledge(req)
		result(v, e)
	case "/v3/device/library/report":
		if !mut {
			badMethod()
			return
		}
		var req libraryReport
		if readJSON(w, r, &req) != nil {
			badBody()
			return
		}
		if !deviceAuth(req.Device) {
			return
		}
		v, e := s.reportLocal(req)
		result(v, e)
	default:
		http.NotFound(w, r)
	}
}

type deadlineReadSeeker struct {
	io.ReadSeeker
	response *http.ResponseController
}

func (d *deadlineReadSeeker) Read(p []byte) (int, error) {
	_ = d.response.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return d.ReadSeeker.Read(p)
}

// Revoke queued work with the binding. A subsequent enrollment must not pick up
// stale destructive instructions from the previous binding.
func cancelLibraryCommands(tx *sql.Tx, device string) error {
	if _, err := tx.Exec(`UPDATE record_library SET revision=revision+1 WHERE device_id=? AND record_id IN
 (SELECT record_id FROM library_operations WHERE device_id=? AND state='pending')`, device, device); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM device_library_status WHERE device_id=?", device); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE library_operations SET state='failed',error='device unbound',finished=? WHERE device_id=? AND state='pending'", time.Now().Unix(), device)
	return err
}
