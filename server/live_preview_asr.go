package main

import (
	"bytes"
 "context"
 "errors"
 "log"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"
)

const liveASRModel = "FunAudioLLM/SenseVoiceSmall"

var previewSlots = make(chan struct{}, 2)
var previewRate = struct {
	sync.Mutex
	times map[string]time.Time
}{times: map[string]time.Time{}}

func (t *webRuntime) liveASR(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("X-E1-Device")
	t.s.mu.Lock()
	authorized := validHex(id, 16) && t.s.deviceOK(r, id)
	cfg := t.cfg
	t.s.mu.Unlock()
	if !authorized {
		http.Error(w, "device unauthorized", 401)
		return
	}
	if r.Method == "GET" {
		writeJSON(w, map[string]any{"enabled": cfg.LiveEnabled && cfg.AIKey != "", "model": liveASRModel})
		return
	}
	if r.Method != "POST" || !cfg.LiveEnabled || cfg.AIKey == "" {
		http.Error(w, "实时转写未启用", 403)
		return
	}
	previewRate.Lock()
	now := time.Now()
	if now.Sub(previewRate.times[id]) < 5*time.Second {
		previewRate.Unlock()
		http.Error(w, "请求过快", 429)
		return
	}
	for k, v := range previewRate.times {
		if now.Sub(v) > time.Minute {
			delete(previewRate.times, k)
		}
	}
	previewRate.times[id] = now
	previewRate.Unlock()
	select {
	case previewSlots <- struct{}{}:
		defer func() { <-previewSlots }()
	default:
		http.Error(w, "实时转写繁忙", 429)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<10))
	if e != nil || len(raw) < 44 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		http.Error(w, "invalid preview WAV", 400)
		return
	}
	var payload bytes.Buffer
	mw := multipart.NewWriter(&payload)
	_ = mw.WriteField("model", liveASRModel)
	f, e := mw.CreateFormFile("file", "preview.wav")
	if e != nil {
		http.Error(w, "preview unavailable", 500)
		return
	}
	_, _ = f.Write(raw)
	_ = mw.Close()
	client := &siliconClient{key: cfg.AIKey, asrModel: liveASRModel, http: providerClient(), base: "https://api.siliconflow.cn/v1"}
	var result struct{ Text *string }
	ctx,cancel:=context.WithTimeout(r.Context(),22*time.Second);defer cancel()
 e = client.call(ctx, "/audio/transcriptions", mw.FormDataContentType(), &payload, int64(payload.Len()), &result)
	if e != nil || result.Text == nil {
		status:=503
  var pe *providerError
  if errors.As(e,&pe){log.Printf("Live ASR error code=%s",pe.code);switch pe.code{case "ai_key_or_permission_invalid":status=403;case "ai_insufficient_balance":status=402;case "ai_rate_limited":status=429;case "ai_model_unavailable":status=404;case "ai_input_rejected_check_model_or_audio_limits":status=422}}
  http.Error(w,"实时转写失败",status)
		return
	}
	writeJSON(w, map[string]string{"text": strings.TrimSpace(*result.Text)})
}
