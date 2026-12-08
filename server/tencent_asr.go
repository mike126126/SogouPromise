package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const tencentModel = "tencent/16k_zh"
const tencentSchema = `CREATE TABLE IF NOT EXISTS tencent_tasks (
 device_id TEXT NOT NULL,record_id TEXT NOT NULL,task_id INTEGER NOT NULL,submitted INTEGER NOT NULL,
 PRIMARY KEY(device_id,record_id),FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS ai_timed_segments (
 device_id TEXT NOT NULL,record_id TEXT NOT NULL,revision INTEGER NOT NULL,segments TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,revision),FOREIGN KEY(device_id,record_id) REFERENCES record_library(device_id,record_id) ON DELETE CASCADE);`

type tencentASR struct {
	id, key, origin string
	client          *http.Client
}
type tencentResponse struct {
	Response struct {
		Error     *struct{ Code, Message string }
		RequestId string
		Data      struct {
			TaskId        int64
			Status        *int
			AudioDuration float64
			ErrorMsg      string
			Result        string
			ResultDetail  []struct {
				FinalSentence             string
				StartMs, EndMs, SpeakerId *int64
			}
		}
	}
}

func mac(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}

// Keep the provider's diagnostic separate from the stable job error code.
// Never log the request body, audio link, credentials, or transcript.
var tencentDiagnosticURL = regexp.MustCompile(`(?i)https?[^\s"'<>]*`)
var tencentDiagnosticOpaque = regexp.MustCompile(`[A-Za-z0-9_+/%=-]{24,}`)
var tencentDiagnosticID = regexp.MustCompile(`^[0-9a-fA-F-]{1,64}$`)
var tencentDiagnosticCode = regexp.MustCompile(`^[A-Za-z0-9_.]{1,128}$`)

func (t *tencentASR) errorDiagnostic(action string, out tencentResponse) string {
	v := out.Response.Error
	var msg, code string
	if v != nil {
		msg, code = v.Message, v.Code
	} else if action == "DescribeTaskStatus" && out.Response.Data.Status != nil && *out.Response.Data.Status == 3 {
		msg, code = out.Response.Data.ErrorMsg, "task_failed"
	} else {
		return ""
	}
	for _, secret := range []string{t.id, t.key} {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "[redacted]")
			msg = strings.ReplaceAll(msg, url.QueryEscape(secret), "[redacted]")
		}
	}
	msg = tencentDiagnosticURL.ReplaceAllString(msg, "[URL redacted]")
	msg = tencentDiagnosticOpaque.ReplaceAllString(msg, "[redacted]")
	if len([]rune(msg)) > 500 {
		msg = string([]rune(msg)[:500]) + "…"
	}
	rid := out.Response.RequestId
	if !tencentDiagnosticID.MatchString(rid) {
		rid = "(unavailable)"
	}
	if !tencentDiagnosticCode.MatchString(code) {
		code = "(invalid code)"
	}
	return fmt.Sprintf("Tencent ASR action=%s code=%s request_id=%s message=%q", action, code, rid, msg)
}

func (t *tencentASR) call(ctx context.Context, action string, payload any) (tencentResponse, error) {
	var out tencentResponse
	raw, e := json.Marshal(payload)
	if e != nil {
		return out, e
	}
	now := time.Now().UTC()
	date := now.Format("2006-01-02")
	stamp := strconv.FormatInt(now.Unix(), 10)
	host := "asr.tencentcloudapi.com"
	canonical := "POST\n/\n\ncontent-type:application/json; charset=utf-8\nhost:" + host + "\n\ncontent-type;host\n" + hashHex(raw)
	scope := date + "/asr/tc3_request"
	toSign := "TC3-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hashHex([]byte(canonical))
	secret := mac(mac(mac([]byte("TC3"+t.key), date), "asr"), "tc3_request")
	auth := "TC3-HMAC-SHA256 Credential=" + t.id + "/" + scope + ", SignedHeaders=content-type;host, Signature=" + hex.EncodeToString(mac(secret, toSign))
	req, e := http.NewRequestWithContext(ctx, "POST", "https://"+host+"/", bytes.NewReader(raw))
	if e != nil {
		return out, e
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", auth)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", "2019-06-14")
	req.Header.Set("X-TC-Timestamp", stamp)
	res, e := t.client.Do(req)
	if e != nil {
		return out, &providerError{"tencent_network_error", false}
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, (32<<20)+1))
	if e != nil || len(data) > 32<<20 || res.StatusCode != 200 || json.Unmarshal(data, &out) != nil {
		return out, &providerError{"tencent_response_invalid", false}
	}
	if v := out.Response.Error; v != nil {
		log.Print(t.errorDiagnostic(action, out))
		switch {
		case strings.HasPrefix(v.Code, "AuthFailure"):
			return out, &providerError{"ai_key_or_permission_invalid", true}
		case strings.Contains(v.Code, "LimitExceeded") || strings.Contains(v.Code, "RequestLimit"):
			return out, &providerError{"ai_rate_limited", false}
		case strings.Contains(v.Code, "Balance") || strings.Contains(v.Code, "Arrears") || strings.Contains(v.Code, "ResourceUnavailable"):
			return out, &providerError{"ai_insufficient_balance", true}
		default:
			return out, &providerError{"tencent_" + v.Code, true}
		}
	}
	if diagnostic := t.errorDiagnostic(action, out); diagnostic != "" {
		log.Print(diagnostic)
	}
	return out, nil
}
func asrToken(key []byte, id uploadIdentity, expiry int64) string {
	return hex.EncodeToString(mac(key, fmt.Sprintf("asr-audio-v1:%s:%s:%s:%s:%d", id.Device, id.Record, id.Format, id.SHA, expiry)))
}
func (b *stageB) tencentAudioURL(id uploadIdentity) (string, error) {
	key, e := webKey(b.s, false)
	if e != nil {
		return "", e
	}
	expiry := time.Now().Add(6 * time.Hour).Unix()
	q := url.Values{"device_id": {id.Device}, "record_id": {id.Record}, "format": {id.Format}, "sha": {id.SHA}, "expires": {strconv.FormatInt(expiry, 10)}, "token": {asrToken(key, id, expiry)}}
	return b.tencent.origin + "/v1/asr/audio?" + q.Encode(), nil
}
func (t *webRuntime) serveASRAudio(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "method not allowed", 405)
		return
	}
	q := r.URL.Query()
	id := uploadIdentity{Protocol: 1, Device: q.Get("device_id"), Record: q.Get("record_id"), Format: q.Get("format"), SHA: q.Get("sha")}
	expires, e := strconv.ParseInt(q.Get("expires"), 10, 64)
	key, ke := webKey(t.s, false)
	if e != nil || ke != nil || expires < time.Now().Unix() || expires > time.Now().Add(6*time.Hour).Unix() || !validHex(id.Device, 16) || !validHex(id.Record, 32) || !validHex(id.SHA, 32) || !hmac.Equal([]byte(q.Get("token")), []byte(asrToken(key, id, expires))) {
		http.Error(w, "invalid or expired audio link", 403)
		return
	}
	t.s.mu.Lock()
	e = t.s.db.QueryRow(`SELECT u.size FROM uploads u JOIN record_library l USING(device_id,record_id) JOIN remote_assets a USING(device_id,record_id,format,sha256)
 WHERE u.device_id=? AND u.record_id=? AND u.format=? AND u.sha256=? AND l.cloud_deleted=0 AND a.state='verified' AND EXISTS(SELECT 1 FROM ai_jobs j WHERE j.device_id=u.device_id AND j.record_id=u.record_id AND j.kind='asr' AND j.model='tencent/16k_zh' AND j.state IN ('running','retry'))`, id.Device, id.Record, id.Format, id.SHA).Scan(&id.Bytes)
	reader := t.s.remoteReader()
	t.s.mu.Unlock()
	if e != nil || reader == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", recordingContentType(id.Format))
	serveRemoteAudio(w, r, reader, id)
}

var errASRPending = errors.New("tencent_task_pending")

func (b *stageB) transcribeTencent(ctx context.Context, w aiWork) (string, []pwaTranscriptSegment, error) {
	if w.id.Bytes > 1_000_000_000 {
		return "", nil, &providerError{"tencent_audio_exceeds_1gb_limit", true}
	}
	var duration int64
	_ = b.s.db.QueryRow("SELECT duration_ms FROM audio_metadata WHERE device_id=? AND record_id=? AND format=? AND sha256=?", w.id.Device, w.id.Record, w.id.Format, w.id.SHA).Scan(&duration)
	if duration > 5*60*60*1000 {
		return "", nil, &providerError{"tencent_audio_exceeds_5h_limit", true}
	}
	if b.tencent == nil {
		return "", nil, &providerError{"tencent_credentials_required", true}
	}
	var task, submitted int64
	e := b.s.db.QueryRow("SELECT task_id,submitted FROM tencent_tasks WHERE device_id=? AND record_id=?", w.device, w.record).Scan(&task, &submitted)
	if errors.Is(e, sql.ErrNoRows) {
		// A durable intent prevents automatic duplicate paid requests after an
		// ambiguous network failure or a crash between submission and receipt.
		link, err := b.asrDeliveryURL(ctx, w.id)
		if err != nil {
			return "", nil, err
		}
		_, err = b.s.db.Exec("INSERT INTO tencent_tasks VALUES(?,?,0,?)", w.device, w.record, time.Now().Unix())
		if err != nil {
			return "", nil, err
		}
		result, err := b.tencent.call(ctx, "CreateRecTask", map[string]any{"EngineModelType": "16k_zh", "ChannelNum": 1, "ResTextFormat": 3, "SourceType": 0, "Url": link, "SpeakerDiarization": 1})
		if err != nil {
			if result.Response.Error != nil {
				_, _ = b.s.db.Exec("DELETE FROM tencent_tasks WHERE device_id=? AND record_id=? AND task_id=0", w.device, w.record)
			}
			return "", nil, err
		}
		task = result.Response.Data.TaskId
		if task <= 0 {
			return "", nil, &providerError{"tencent_submit_unconfirmed", true}
		}
		_, err = b.s.db.Exec("UPDATE tencent_tasks SET task_id=? WHERE device_id=? AND record_id=?", task, w.device, w.record)
		if err != nil {
			return "", nil, err
		}
		return "", nil, errASRPending
	}
	if e != nil {
		return "", nil, e
	}
	if task == 0 {
		return "", nil, &providerError{"tencent_submit_unconfirmed", true}
	}
	if time.Now().Unix()-submitted > 86400 {
		return "", nil, &providerError{"tencent_task_expired", true}
	}
	res, e := b.tencent.call(ctx, "DescribeTaskStatus", map[string]any{"TaskId": task})
	if e != nil {
		return "", nil, e
	}
	d := res.Response.Data
	if d.Status == nil {
		return "", nil, &providerError{"tencent_response_invalid", false}
	}
	switch *d.Status {
	case 0, 1:
		return "", nil, errASRPending
	case 3:
		return "", nil, &providerError{"tencent_recognition_failed", true}
	case 2:
	default:
		return "", nil, &providerError{"tencent_response_invalid", false}
	}
	var parts []pwaTranscriptSegment
	var lines []string
	for _, v := range d.ResultDetail {
		if strings.TrimSpace(v.FinalSentence) == "" {
			continue
		}
		if v.StartMs == nil || v.EndMs == nil || *v.StartMs < 0 || *v.EndMs < *v.StartMs {
			return "", nil, &providerError{"tencent_timestamp_invalid", true}
		}
		start := float64(*v.StartMs) / 1000
		speaker := ""
		if v.SpeakerId != nil && *v.SpeakerId >= 0 {
			speaker = fmt.Sprintf("说话人 %d", *v.SpeakerId+1)
		}
		parts = append(parts, pwaTranscriptSegment{Start: &start, Speaker: speaker, Text: strings.TrimSpace(v.FinalSentence)})
		lines = append(lines, strings.TrimSpace(v.FinalSentence))
	}
	if d.AudioDuration > 0 {
		_, _ = b.s.db.Exec("INSERT OR REPLACE INTO audio_metadata VALUES(?,?,?,?,?)", w.id.Device, w.id.Record, w.id.Format, w.id.SHA, int64(d.AudioDuration*1000))
	}
	if len(parts) == 0 {
		if strings.TrimSpace(d.Result) != "" {
			return "", nil, &providerError{"tencent_timestamp_missing", true}
		}
		return "", nil, &providerError{"ai_empty_transcript", true}
	}
	return strings.Join(lines, "\n"), parts, nil
}
