package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

type commandPreflight struct {
	Operation libraryOperation `json:"operation"`
	Record    libraryRecord    `json:"record"`
}

// Only a currently bound device can inspect its own operation. The pending
// operation and record are read under the store mutex, never from client paths.
// This is a preflight, not a distributed lock or proof of current provider uptime.
func (s *store) commandPreflight(device, request string) (commandPreflight, error) {
	var out commandPreflight
	if !validHex(device, 16) || !validHex(request, 16) {
		return out, liberr(400, "invalid_identity", "Invalid command identity.")
	}
	op, e := s.getOperation(device, request)
	if e != nil {
		return out, recordMissing(e)
	}
	if op.Actor != "admin" || (op.Action != "rename" && op.Action != "delete_local" && op.Action != "delete_both" && op.Action != "restore_local") {
		return out, liberr(409, "invalid_command", "Not a device command.")
	}
	v, e := s.getLibrary(device, op.Record)
	if e != nil {
		return out, e
	}
	if op.State == "pending" {
		var caps string
		e = s.db.QueryRow("SELECT capabilities FROM device_library_status WHERE device_id=?", device).Scan(&caps)
		if errors.Is(e, sql.ErrNoRows) || (e == nil && !strings.Contains(","+caps+",", ","+op.Action+",")) {
			return out, liberr(409, "device_upgrade_required", "Command capability not available.")
		}
		if e != nil {
			return out, e
		}
		if v.Revision != op.Revision+1 {
			return out, liberr(409, "revision_conflict", "Command no longer matches recording revision.")
		}
		if op.Action != "rename" && (v.CloudDeleted != 0 || v.CloudState != "complete") {
			return out, liberr(409, "record_incomplete", "Cloud audio is not complete.")
		}
		if op.Action == "delete_local" {
			// Remain disabled until native E1 deletion/restore is verified.
			return out, liberr(409, "local_delete_not_enabled", "Native local deletion is not enabled.")
		}
	}
	return commandPreflight{op, v}, nil
}

func (a *api) deviceCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		libraryFail(w, liberr(405, "method_not_allowed", "Method not allowed."))
		return
	}
	device, request := r.URL.Query().Get("device_id"), r.URL.Query().Get("request_id")
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.deviceOK(r, device) {
		libraryFail(w, liberr(401, "device_required", "Device token invalid or revoked."))
		return
	}
	v, e := s.commandPreflight(device, request)
	if e != nil {
		libraryFail(w, e)
		return
	}
	writeJSON(w, v)
}
