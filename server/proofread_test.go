package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type proofreadingFixtureAI struct {
	requests []proofreadSpan
	fail     func(proofreadSpan, int) (string, error, bool)
}

func (*proofreadingFixtureAI) transcribe(context.Context, string, int64) (string, error) {
	panic("must not retranscribe")
}
func (*proofreadingFixtureAI) chat(context.Context, string, string, string) (string, error) {
	panic("must use explicit instruction")
}
func (a *proofreadingFixtureAI) chatInstruction(_ context.Context, instruction, source string) (string, error) {
	if instruction == indexedProofreadPrompt {
		var rows []numberedProofreadLine
		if e := json.Unmarshal([]byte(source), &rows); e != nil || len(rows) == 0 {
			return "", fmt.Errorf("invalid request")
		}
		p := proofreadSpan{rows[0].ID - 1, rows[len(rows)-1].ID}
		a.requests = append(a.requests, p)
		if a.fail != nil {
			if v, e, handled := a.fail(p, len(a.requests)); handled {
				return v, e
			}
		}
		for i := range rows {
			rows[i].Text += "。"
		}
		raw, e := json.Marshal(rows)
		return string(raw), e
	}
	if strings.HasPrefix(instruction, summaryV5ContextPrompt) {
		return `{"scene":"unknown","anchors":[]}`, nil
	}
	if strings.HasPrefix(instruction, summaryV3Rules) || strings.HasPrefix(instruction, summaryV5Rules) {
		return mockSummaryV3(instruction, source, "测试主题")
	}
	if strings.HasPrefix(instruction, summaryV2Rules) {
		rows, e := decodeSummaryTestInput(source)
		if e != nil || len(rows) == 0 {
			return "", fmt.Errorf("invalid summary input")
		}
		if strings.Contains(instruction, summaryV2Modules[2].prompt) || strings.Contains(instruction, summaryV2Modules[3].prompt) {
			return "[]", nil
		}
		raw, e := json.Marshal([]summaryItem{{ID: rows[0].ID, Title: "测试主题", Text: "测试总结"}})
		return string(raw), e
	}
	if strings.HasPrefix(instruction, evidencePrompt) || strings.HasPrefix(instruction, reducePrompt) {
		return "已保留事实和关键观点。", nil
	}
	if strings.HasPrefix(instruction, finalPrompt) {
		return "# 智能总结\n测试总结", nil
	}
	if strings.Contains(instruction, "简短、具体的中文标题") {
		return "测试智能标题", nil
	}
	return "", fmt.Errorf("unexpected instruction")
}
func makeProofreadParts(n int) []pwaTranscriptSegment {
	parts := make([]pwaTranscriptSegment, n)
	for i := range parts {
		start := float64(i) * 2.1
		parts[i] = pwaTranscriptSegment{Start: &start, Speaker: fmt.Sprintf("说话人 %d", i%3+1), Text: fmt.Sprintf("这是原始逐字稿第%d段内容", i+1)}
	}
	return parts
}
func putTimedProofreadFixture(t *testing.T, s *store, d, r, model string, parts []pwaTranscriptSegment, state, reason string, attempts int) {
	t.Helper()
	lines := make([]string, len(parts))
	for i, v := range parts {
		lines[i] = v.Text
	}
	putCompletedASR(t, s, d, r, strings.Join(lines, "\n"))
	raw, _ := json.Marshal(parts)
	if _, e := s.db.Exec("INSERT INTO ai_timed_segments VALUES(?,?,1,?)", d, r, string(raw)); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,state,attempts,model,error) VALUES(?,?,'proofread',?,?,?,?)", d, r, state, attempts, model, reason); e != nil {
		t.Fatal(e)
	}
}
func putOldProofreadStep(t *testing.T, s *store, d, r, model string, parts []pwaTranscriptSegment, p proofreadSpan, result string) {
	t.Helper()
	// Reproduce 0.14.2 exactly, independent of the new helper.
	raw, _ := json.Marshal(p.strings(parts))
	sha := hashHex([]byte("逐条校对 JSON 字符串数组。仅输出 JSON 字符串数组，数量、顺序完全一致；禁止合并、删除、扩写或补写。\x00" + string(raw)))
	if _, e := s.db.Exec("INSERT INTO ai_text_steps VALUES(?,?,'proofread','','timed-proofread',?,?,?,?)", d, r, p.start, sha, model, result); e != nil {
		t.Fatal(e)
	}
}
func proofreadJobState(t *testing.T, s *store) (state, reason string, attempts int) {
	t.Helper()
	if e := s.db.QueryRow("SELECT state,error,attempts FROM ai_jobs WHERE kind='proofread'").Scan(&state, &reason, &attempts); e != nil {
		t.Fatal(e)
	}
	return
}
func runProofreadFixture(t *testing.T, b *stageB) {
	t.Helper()
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatalf("AI worker: %v %v", ok, e)
	}
}
func assertProofreadProgress(t *testing.T, s *store, d, r, model, state string, done, total int) {
	t.Helper()
	p, e := s.proofreadProgress(d, r, model, state)
	if e != nil || p == nil || p.Completed != done || p.Total != total || p.Unit != "segments" {
		t.Fatalf("progress: %+v %v; want %d/%d", p, e, done, total)
	}
}

func TestProofreadLegacyIncidentRecovery(t *testing.T) {
	for _, tc := range []struct {
		n, valid   int
		brokenJSON bool
	}{{2776, 34, false}, {98, 3, true}} {
		t.Run(fmt.Sprint(tc.n), func(t *testing.T) {
			s, p, b, _, d, r, _ := setupTextFixture(t)
			defer s.close()
			ai := &proofreadingFixtureAI{}
			b.ai = ai
			parts := makeProofreadParts(tc.n)
			putTimedProofreadFixture(t, s, d, r, b.chatModel, parts, "blocked", "ai_proofread_alignment_invalid", 2)
			spans := timedProofreadSpans(parts)
			for i := 0; i <= tc.valid; i++ {
				span := spans[i]
				lines := span.strings(parts)
				for j := range lines {
					lines[j] += "（已有校对）"
				}
				if i == tc.valid && !tc.brokenJSON {
					lines = lines[:len(lines)-1]
				}
				raw, _ := json.Marshal(lines)
				if i == tc.valid && tc.brokenJSON {
					raw = []byte("不是 JSON")
				}
				putOldProofreadStep(t, s, d, r, b.chatModel, parts, span, string(raw))
			}
			original := tc.valid * 32
			assertProofreadProgress(t, s, d, r, b.chatModel, "blocked", original, tc.n)
			_, raw := p.request("GET", "/v1/admin/records/processing?device_id="+d+"&record_id="+r, nil, "", true, nil, 200)
			var response struct {
				Jobs []struct {
					Kind     string
					Progress *proofreadProgress
				}
			}
			if e := json.Unmarshal(raw, &response); e != nil {
				t.Fatal(e)
			}
			found := false
			for _, job := range response.Jobs {
				if job.Kind == "proofread" && job.Progress != nil && job.Progress.Completed == original && job.Progress.Total == tc.n {
					found = true
				}
			}
			if !found {
				t.Fatal("API did not expose real validated progress")
			}
			runProofreadFixture(t, b)
			if state, errorCode, _ := proofreadJobState(t, s); state != "done" || errorCode != "" {
				t.Fatalf("recovery failed %s %s", state, errorCode)
			}
			if len(ai.requests) != len(spans)-tc.valid || ai.requests[0].start != original {
				t.Fatalf("successful legacy checkpoints rerun: %v", ai.requests)
			}
			assertProofreadProgress(t, s, d, r, b.chatModel, "done", tc.n, tc.n)
			var saved, source string
			if e := s.db.QueryRow("SELECT segments FROM ai_timed_segments WHERE revision=2").Scan(&saved); e != nil {
				t.Fatal(e)
			}
			if e := s.db.QueryRow("SELECT segments FROM ai_timed_segments WHERE revision=1").Scan(&source); e != nil {
				t.Fatal(e)
			}
			originalRaw, _ := json.Marshal(parts)
			if source != string(originalRaw) {
				t.Fatal("original transcript changed")
			}
			var out []pwaTranscriptSegment
			if e := json.Unmarshal([]byte(saved), &out); e != nil || len(out) != len(parts) {
				t.Fatal("missing corrected segments")
			}
			for i, v := range out {
				want := parts[i].Text + "。"
				if i < original {
					want = parts[i].Text + "（已有校对）"
				}
				if v.Text != want || v.Speaker != parts[i].Speaker || *v.Start != *parts[i].Start {
					t.Fatalf("segment %d lost alignment or legacy output", i)
				}
			}
			// Automatic summary and title are still gated on proofread completion.
			runProofreadFixture(t, b)
			runProofreadFixture(t, b)
			var n int
			if e := s.db.QueryRow("SELECT count(*) FROM ai_jobs WHERE state='done'").Scan(&n); e != nil || n != 4 {
				t.Fatalf("ASR/proofread/summary/title chain: %d %v", n, e)
			}
			if ok, e := b.aiStep(context.Background()); ok || e != nil {
				t.Fatalf("completed jobs reran: %v %v", ok, e)
			}
		})
	}
}

func TestProofreadAdaptiveSplitAndNetworkResume(t *testing.T) {
	s, _, b, _, d, r, _ := setupTextFixture(t)
	defer s.close()
	parts := makeProofreadParts(32)
	putTimedProofreadFixture(t, s, d, r, b.chatModel, parts, "retry", "ai_network_error", 5)
	ai := &proofreadingFixtureAI{}
	ai.fail = func(span proofreadSpan, _ int) (string, error, bool) {
		if span.end-span.start == 32 {
			return "[]", nil, true
		}
		if span.start == 16 {
			return "", &providerError{"ai_network_error", false}, true
		}
		return "", nil, false
	}
	b.ai = ai
	runProofreadFixture(t, b)
	if state, reason, attempts := proofreadJobState(t, s); state != "retry" || reason != "ai_network_error" || attempts != 1 {
		t.Fatalf("failure budget failed: %s %s %d", state, reason, attempts)
	}
	assertProofreadProgress(t, s, d, r, b.chatModel, "retry", 16, 32)
	var bad int
	if e := s.db.QueryRow("SELECT count(*) FROM ai_text_steps WHERE result='[]'").Scan(&bad); e != nil || bad != 0 {
		t.Fatal("invalid provider output persisted")
	}
	// Resuming with a new worker must not call the failed 32-row span or
	// already successful left child, even across service restarts.
	if _, e := s.db.Exec("UPDATE ai_jobs SET next_at=0 WHERE kind='proofread'"); e != nil {
		t.Fatal(e)
	}
	ai.fail = nil
	ai.requests = nil
	b = &stageB{s: s, ai: ai, remote: b.remote, chatModel: b.chatModel, asrModel: b.asrModel}
	s.phaseB = b
	runProofreadFixture(t, b)
	if len(ai.requests) != 1 || ai.requests[0] != (proofreadSpan{16, 32}) {
		t.Fatalf("split plan not resumed: %+v", ai.requests)
	}
	if state, reason, _ := proofreadJobState(t, s); state != "done" || reason != "" {
		t.Fatalf("resume: %s %s", state, reason)
	}
	assertProofreadProgress(t, s, d, r, b.chatModel, "done", 32, 32)
}
func TestProofreadInvalidSingleBoundedAndNoFakeSuccess(t *testing.T) {
	s, _, b, _, d, r, _ := setupTextFixture(t)
	defer s.close()
	parts := makeProofreadParts(1)
	putTimedProofreadFixture(t, s, d, r, b.chatModel, parts, "retry", "ai_network_error", 5)
	ai := &proofreadingFixtureAI{fail: func(proofreadSpan, int) (string, error, bool) {
		return "[{\"id\":2,\"text\":\"错误编号\"}]", nil, true
	}}
	b.ai = ai
	runProofreadFixture(t, b)
	if state, reason, n := proofreadJobState(t, s); state != "blocked" || reason != "ai_proofread_output_invalid" || n != 6 {
		t.Fatalf("unbounded retry: %s %s %d", state, reason, n)
	}
	if len(ai.requests) != proofreadFormatAttempts {
		t.Fatal("format retry not bounded")
	}
	assertProofreadProgress(t, s, d, r, b.chatModel, "blocked", 0, 1)
	var n int
	if e := s.db.QueryRow("SELECT count(*) FROM ai_text_steps").Scan(&n); e != nil || n != 0 {
		t.Fatal("invalid response cached")
	}
	if ok, e := b.aiStep(context.Background()); ok || e != nil {
		t.Fatal("new exhausted task auto requeued")
	}
}
func TestProofreadCheckpointModelMismatchNeverDiscarded(t *testing.T) {
	s, _, b, _, d, r, _ := setupTextFixture(t)
	defer s.close()
	parts := makeProofreadParts(2)
	putTimedProofreadFixture(t, s, d, r, b.chatModel, parts, "queued", "", 0)
	putOldProofreadStep(t, s, d, r, "different-model", parts, proofreadSpan{0, 2}, "bad")
	ai := &proofreadingFixtureAI{}
	b.ai = ai
	runProofreadFixture(t, b)
	if state, reason, _ := proofreadJobState(t, s); state != "blocked" || reason != "ai_text_plan_or_model_changed" {
		t.Fatalf("model mismatch: %s %s", state, reason)
	}
	if len(ai.requests) != 0 {
		t.Fatal("model changed silently")
	}
	var n int
	if e := s.db.QueryRow("SELECT count(*) FROM ai_text_steps").Scan(&n); e != nil || n != 1 {
		t.Fatal("unmatched checkpoint deleted")
	}
}
func TestProofreadIndexedStrictFormats(t *testing.T) {
	p := proofreadSpan{3, 5}
	for _, v := range []string{
		"[]", "[{\"id\":4,\"text\":\"x\"}]", "[{\"id\":5,\"text\":\"x\"},{\"id\":4,\"text\":\"y\"}]", "[{\"id\":4,\"text\":\"x\"},{\"id\":4,\"text\":\"y\"}]", "[{\"id\":4,\"text\":\"x\"},{\"id\":5,\"text\":\" \"}]", "[{\"id\":4,\"text\":\"x\"},{\"id\":5,\"text\":null}]", "[{\"id\":4,\"text\":\"x\"},{\"id\":5,\"text\":\"y\"}]junk",
	} {
		if _, ok := decodeIndexedProofread(v, p); ok {
			t.Fatalf("accepted invalid output: %s", v)
		}
	}
	if v, ok := decodeIndexedProofread("\x60\x60\x60json\n[{\"id\":4,\"text\":\"甲\"},{\"id\":5,\"text\":\"乙\"}]\n\x60\x60\x60", p); !ok || strings.Join(v, "") != "甲乙" {
		t.Fatal("valid fenced JSON rejected")
	}
}
func TestProofreadSiliconFlowOptionsAndCompatibility(t *testing.T) {
	var requests []map[string]any
	reject := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		requests = append(requests, req)
		if reject && req["enable_thinking"] != nil {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"校对结果"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	c := &siliconClient{key: "fixture-key", chatModel: "Qwen/Qwen3.5-4B", http: srv.Client(), base: srv.URL}
	if _, e := c.chatProofread(context.Background(), indexedProofreadPrompt, "测试"); e != nil {
		t.Fatal(e)
	}
	if requests[0]["enable_thinking"] != false || requests[0]["model"] != c.chatModel || requests[0]["max_tokens"] != float64(8192) {
		t.Fatal("incorrect optimized parameters")
	}
	if _, e := c.chatInstruction(context.Background(), finalPrompt, "测试"); e != nil {
		t.Fatal(e)
	}
	if _, ok := requests[1]["enable_thinking"]; ok {
		t.Fatal("summary parameters changed")
	}
	reject = true
	if _, e := c.chatProofread(context.Background(), indexedProofreadPrompt, "测试"); e != nil {
		t.Fatal(e)
	}
	if len(requests) != 4 || requests[2]["enable_thinking"] != false || requests[3]["enable_thinking"] != nil {
		t.Fatal("compatibility fallback absent")
	}
	if _, e := c.chatProofread(context.Background(), indexedProofreadPrompt, "测试"); e != nil || len(requests) != 5 || requests[4]["enable_thinking"] != nil {
		t.Fatal("rejected options reused in same task")
	}
	other := *c
	other.chatModel = "other-configured-model"
	other.proofreadOptionsRejected = false
	if _, e := other.chatProofread(context.Background(), indexedProofreadPrompt, "测试"); e != nil || requests[5]["enable_thinking"] != nil || requests[5]["model"] != other.chatModel {
		t.Fatal("unknown model options changed")
	}
}

func TestProofreadRateLimitHonorsRetryAfter(t *testing.T) {
	s, _, b, _, d, r, _ := setupTextFixture(t)
	defer s.close()
	putTimedProofreadFixture(t, s, d, r, b.chatModel, makeProofreadParts(2), "queued", "", 0)
	limit := rateLimitError("180")
	ai := &proofreadingFixtureAI{fail: func(proofreadSpan, int) (string, error, bool) { return "", limit, true }}
	b.ai = ai
	runProofreadFixture(t, b)
	if state, reason, n := proofreadJobState(t, s); state != "retry" || reason != "ai_rate_limited" || n != 1 {
		t.Fatalf("rate limit: %s %s %d", state, reason, n)
	}
	var next int64
	if e := s.db.QueryRow("SELECT next_at FROM ai_jobs WHERE kind='proofread'").Scan(&next); e != nil || next < limit.until {
		t.Fatal("Retry-After ignored", e)
	}
	if ok, e := b.aiStep(context.Background()); ok || e != nil || len(ai.requests) != 1 {
		t.Fatal("retried before rate limit expired")
	}
}

func TestProofreadRecursiveSplitToSingle(t *testing.T) {
	s, _, b, _, d, r, _ := setupTextFixture(t)
	defer s.close()
	putTimedProofreadFixture(t, s, d, r, b.chatModel, makeProofreadParts(8), "queued", "", 0)
	ai := &proofreadingFixtureAI{fail: func(p proofreadSpan, _ int) (string, error, bool) {
		if p.end-p.start > 1 {
			return "invalid", nil, true
		}
		return "", nil, false
	}}
	b.ai = ai
	runProofreadFixture(t, b)
	if state, reason, _ := proofreadJobState(t, s); state != "done" || reason != "" {
		t.Fatalf("recursive split failed: %s %s", state, reason)
	}
	if len(ai.requests) != 8+7*proofreadFormatAttempts {
		t.Fatalf("unexpected requests: %d", len(ai.requests))
	}
	assertProofreadProgress(t, s, d, r, b.chatModel, "done", 8, 8)
	// Independent progress calculation must also see the durable leaf tree
	// before the final job completion flag.
	assertProofreadProgress(t, s, d, r, b.chatModel, "running", 8, 8)
}
