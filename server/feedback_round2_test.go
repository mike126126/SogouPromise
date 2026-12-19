package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestFeedbackAudioDuration(t *testing.T) {
	p := t.TempDir() + "/audio.mp3"
	// Reservoir-dependent frames still contribute time; they need not be split.
	mp3 := append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, 4, 0, 0, 0, 0}, bytes.Repeat(syntheticMP3Frame(false), 100)...)
	if e := os.WriteFile(p, mp3, 0600); e != nil {
		t.Fatal(e)
	}
	if n := audioDuration(p, "mp3"); n < 2611 || n > 2613 {
		t.Fatalf("MP3 duration: %d", n)
	}
	wav := make([]byte, 44+32000)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], 16000)
	binary.LittleEndian.PutUint32(wav[28:], 32000)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], 32000)
	if e := os.WriteFile(p, wav, 0600); e != nil {
		t.Fatal(e)
	}
	if n := audioDuration(p, "wav"); n != 1000 {
		t.Fatalf("WAV duration: %d", n)
	}
}

type feedbackRoundTrip func(*http.Request) (*http.Response, error)

func (f feedbackRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestFeedbackTencentLongAudioAndTimestamps(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	if e = adminFromStdinForFeedback(s); e != nil {
		t.Fatal(e)
	}
	p := openProductionTest(t, s)
	p.login(testPass)
	d, r := strings.Repeat("a", 32), strings.Repeat("d", 64)
	token := p.pair(d)
	p.request("POST", "/v3/sync/record", liveMetadata{d, r, 7, "2026:10:01 11:00:00"}, token, false, nil, 200)
	raw := bytes.Repeat(syntheticMP3Frame(false), 3)
	id := uploadIdentity{1, d, r, "mp3", int64(len(raw)), hashHex(raw)}
	p.upload(id, token, raw)
	if _, e = webKey(s, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO audio_metadata VALUES(?,?,?,?,?)", d, r, "mp3", id.SHA, 6602000); e != nil {
		t.Fatal(e)
	}
	calls := 0
	client := &http.Client{Transport: feedbackRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if !strings.HasPrefix(req.Header.Get("Authorization"), "TC3-HMAC-SHA256 Credential=") {
			t.Fatal("unsigned Tencent request")
		}
		var v map[string]any
		if e := json.NewDecoder(req.Body).Decode(&v); e != nil {
			t.Fatal(e)
		}
		reply := ""
		switch req.Header.Get("X-TC-Action") {
		case "CreateRecTask":
			data, ok := v["Data"].(string)
			if v["EngineModelType"] != "16k_zh" || v["ResTextFormat"] != float64(3) || v["SourceType"] != float64(1) || v["DataLen"] != float64(len(raw)) || !ok || data != base64.StdEncoding.EncodeToString(raw) || v["Url"] != nil {
				t.Fatal("incorrect inline recognition request")
			}
			reply = `{"Response":{"Data":{"TaskId":123}}}`
		case "DescribeTaskStatus":
			if v["TaskId"] != float64(123) {
				t.Fatal(v)
			}
			reply = `{"Response":{"Data":{"Status":2,"AudioDuration":6602,"Result":"测试文字","ResultDetail":[{"FinalSentence":"测试文字","StartMs":6599000,"EndMs":6602000,"SpeakerId":1}]}}}`
		default:
			t.Fatal("wrong task action")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: make(http.Header)}, nil
	})}
	b := &stageB{s: s, tencent: &tencentASR{"fake-id", "fake-key", "https://test.invalid", client}}
	// A larger file still uses the scoped URL, without loading it into memory.
	longID := id
	longID.Bytes = 5_000_001
	payload, err := b.tencentTaskPayload(context.Background(), longID)
	link, ok := payload["Url"].(string)
	if err != nil || !ok || !strings.Contains(link, "token=") || payload["SourceType"] != 0 || payload["Data"] != nil {
		t.Fatal("incorrect long audio URL payload", err)
	}
	w := aiWork{device: d, record: r, id: id, kind: "asr"}
	if _, _, e = b.transcribeTencent(context.Background(), w); e != errASRPending {
		t.Fatalf("submit %v", e)
	}
	result, parts, e := b.transcribeTencent(context.Background(), w)
	if e != nil || result != "测试文字" || len(parts) != 1 || parts[0].Start == nil || *parts[0].Start != 6599 || parts[0].Speaker != "说话人 2" || calls != 2 {
		t.Fatalf("response %s %#v %v calls %d", result, parts, e, calls)
	}
}
func adminFromStdinForFeedback(s *store) error {
	salt, e := randomHex(16)
	if e != nil {
		return e
	}
	pass, e := passwordHash(testPass, salt)
	if e != nil {
		return e
	}
	_, e = s.db.Exec("INSERT INTO admin(id,username,salt,password_hash) VALUES(1,?,?,?)", testUser, salt, pass)
	return e
}
func TestFeedbackExplicitDeletePreservesCompletedReceipt(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	if e = adminFromStdinForFeedback(s); e != nil {
		t.Fatal(e)
	}
	p := openProductionTest(t, s)
	p.login(testPass)
	d, r1, r2 := strings.Repeat("a", 32), strings.Repeat("1", 64), strings.Repeat("2", 64)
	token := p.pair(d)
	for _, r := range []string{r1, r2} {
		p.request("POST", "/v3/sync/record", liveMetadata{d, r, 7, "2026:12:07 11:00:00"}, token, false, nil, 200)
	}
	raw := []byte("complete verified receipt")
	p.upload(uploadIdentity{1, d, r2, "mp3", int64(len(raw)), hashHex(raw)}, token, raw)
	for _, r := range []string{r1, r2} {
		v := p.record(d, r)
		_, b := p.request("POST", "/v3/device/library/report", libraryReport{d, r, v.Revision, "absent", true}, token, false, nil, 200)
		v = decodeStageA[libraryRecord](t, b)
		if (r == r1) != (v.CloudDeleted != 0) || v.Local != "absent" {
			t.Fatalf("bad explicit delete result %+v", v)
		}
	}
}

func TestTencentErrorDiagnosticRedactsCredentialsAndAudioLink(t *testing.T) {
	c := &tencentASR{id: "test-account-id", key: "test-secret-key"}
	var response tencentResponse
	signed := "https://example.invalid/v1/asr/audio?token=" + strings.Repeat("a", 64)
	raw, err := json.Marshal(map[string]any{"Response": map[string]any{
		"Error":     map[string]string{"Code": "InvalidParameter", "Message": "Invalid Url; " + signed + " " + c.id + " " + c.key + " token " + strings.Repeat("b", 64) + "\n"},
		"RequestId": "12345678-1234-1234-1234-123456789abc",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	diagnostic := c.errorDiagnostic("CreateRecTask", response)
	for _, v := range []string{signed, c.id, c.key, strings.Repeat("a", 64), strings.Repeat("b", 64), "\n"} {
		if strings.Contains(diagnostic, v) {
			t.Fatal("sensitive or unescaped diagnostic content")
		}
	}
	for _, v := range []string{"CreateRecTask", "InvalidParameter", "Invalid Url", response.Response.RequestId} {
		if !strings.Contains(diagnostic, v) {
			t.Fatalf("missing diagnostic field: %s", v)
		}
	}
}

func TestTencentFailedTaskDiagnostic(t *testing.T) {
	var response tencentResponse
	if err := json.Unmarshal([]byte(`{"Response":{"RequestId":"12345678-1234-1234-1234-123456789abc","Data":{"Status":3,"ErrorMsg":"Failed to download audio file!"}}}`), &response); err != nil {
		t.Fatal(err)
	}
	c := &tencentASR{id: "test-id", key: "test-key"}
	got := c.errorDiagnostic("DescribeTaskStatus", response)
	for _, v := range []string{"task_failed", "Failed to download audio file!", response.Response.RequestId} {
		if !strings.Contains(got, v) {
			t.Fatalf("missing diagnostic: %s", v)
		}
	}
	status := 2
	response.Response.Data.Status = &status
	if got := c.errorDiagnostic("DescribeTaskStatus", response); got != "" {
		t.Fatal("successful task must not log provider body")
	}
}
