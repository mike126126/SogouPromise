package main

import (
	"sort"
	"strings"
	"time"
)

type deviceLibraryStatusRequest struct {
	Device       string   `json:"device_id"`
	Protocol     int      `json:"protocol"`
	Capabilities []string `json:"capabilities"`
	StorageUsed  int      `json:"storage_used_percent"`
}
type deviceLibraryStatusView struct {
	BackupOriginal bool     `json:"backup_original"`
	Device         string   `json:"device_id"`
	Protocol       int      `json:"protocol"`
	Capabilities   []string `json:"capabilities"`
	StorageUsed    int      `json:"storage_used_percent"`
	StorageAlert   string   `json:"storage_alert"`
	Reported       int64    `json:"reported_at"`
}

func (s *store) saveDeviceLibraryStatus(req deviceLibraryStatusRequest) (deviceLibraryStatusView, error) {
	var v deviceLibraryStatusView
	if req.Protocol != 1 || req.StorageUsed < -1 || req.StorageUsed > 100 || len(req.Capabilities) > 4 {
		return v, liberr(400, "invalid_device_status", "Invalid Agent protocol or storage usage.")
	}
	seen := map[string]bool{}
	for _, c := range req.Capabilities {
		if c != "rename" && c != "delete_local" && c != "delete_both" && c != "restore_local" || seen[c] {
			return v, liberr(400, "invalid_capability", "Invalid or duplicate file operation capability.")
		}
		seen[c] = true
	}
	sort.Strings(req.Capabilities)
	now := time.Now().Unix()
	_, e := s.db.Exec(`INSERT INTO device_library_status(device_id,capabilities,storage_used,reported)
    VALUES(?,?,?,?) ON CONFLICT(device_id) DO UPDATE SET capabilities=excluded.capabilities,storage_used=excluded.storage_used,reported=excluded.reported`, req.Device, strings.Join(req.Capabilities, ","), req.StorageUsed, now)
	if e != nil {
		return v, e
	}
	// If a new Agent no longer supports certain operations (e.g. downgrade),
	// leave existing commands pending for explicit resolution, never auto-apply.
	return statusView(req.Device, strings.Join(req.Capabilities, ","), req.StorageUsed, now), nil
}
func statusView(device, caps string, used int, reported int64) deviceLibraryStatusView {
	v := deviceLibraryStatusView{Device: device, StorageUsed: used, Reported: reported, Capabilities: []string{}, StorageAlert: "unknown"}
	if reported != 0 {
		v.Protocol = 1
	}
	if caps != "" {
		v.Capabilities = strings.Split(caps, ",")
	}
	switch {
	case used >= 90:
		v.StorageAlert = "critical"
	case used >= 80:
		v.StorageAlert = "warning"
	case used >= 0:
		v.StorageAlert = "normal"
	}
	return v
}
func (s *store) listDeviceLibraryStatus(device string) ([]deviceLibraryStatusView, error) {
	q := `SELECT d.id,coalesce(l.capabilities,''),coalesce(l.storage_used,-1),coalesce(l.reported,0)
    FROM devices d LEFT JOIN device_library_status l ON d.id=l.device_id`
	args := []any{}
	if device != "" {
		q += " WHERE d.id=?"
		args = append(args, device)
	}
	q += " ORDER BY d.created DESC,d.id"
	rows, e := s.db.Query(q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []deviceLibraryStatusView{}
	for rows.Next() {
		var d, caps string
		var used int
		var at int64
		if e = rows.Scan(&d, &caps, &used, &at); e != nil {
			return nil, e
		}
		out = append(out, statusView(d, caps, used, at))
	}
	return out, rows.Err()
}
func (s *store) categories(device string) ([]string, error) {
	q := "SELECT DISTINCT category FROM record_library WHERE cloud_deleted=0 AND category<>''"
	args := []any{}
	if device != "" {
		q += " AND device_id=?"
		args = append(args, device)
	}
	q += " ORDER BY category"
	rows, e := s.db.Query(q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if e = rows.Scan(&v); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
