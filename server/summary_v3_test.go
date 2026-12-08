package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func mockSummaryV3(prompt, source, title string) (string, error) {
	rows, e := decodeSummaryTestInput(source)
	if e != nil || len(rows) == 0 {
		return "", fmt.Errorf("invalid compact source")
	}
	out := summaryV3Result{}
	for m, k := range summaryV2Modules {
		if !strings.Contains(prompt, "\n"+k.name+":") {
			continue
		}
		if m == 3 {
			out[k.name] = []summaryItem{}
			continue
		}
		out[k.name] = []summaryItem{{ID: rows[0].ID, Title: title, Text: rows[0].Text}}
	}
	b, e := json.Marshal(out)
	return string(b), e
}
func summaryV3Fixture(t *testing.T, n int) (*store, *productionTest, *stageB, string, string, []summaryLine) {
	t.Helper()
	s, p, b, _, d, r, _ := setupTextFixture(t)
	parts := makeProofreadParts(n)
	texts := make([]string, n)
	for i := range parts {
		parts[i].Text = fmt.Sprintf("访问第%04d段内容。", i)
		texts[i] = parts[i].Text
	}
	source := strings.Join(texts, "\n")
	putCompletedASR(t, s, d, r, source)
	if _, e := s.db.Exec("INSERT INTO ai_jobs(device_id,record_id,kind,state,result,model) VALUES(?,?,'proofread','done',?,'chat')", d, r, source); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(parts)
	if _, e := s.db.Exec("INSERT INTO ai_timed_segments VALUES(?,?,2,?)", d, r, string(raw)); e != nil {
		t.Fatal(e)
	}
	if e := b.discoverLocked(); e != nil {
		t.Fatal(e)
	}
	// These fixtures exercise the previous engine and its paid checkpoints.
	if _, e := s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='general'", summaryV4Prefix+summaryV2Themes["general"]); e != nil {
		t.Fatal(e)
	}
	lines, e := summaryLines(s.db, d, r, 2, source)
	if e != nil {
		t.Fatal(e)
	}
	return s, p, b, d, r, lines
}

type concurrentSummaryFixture struct {
	longTextTestAI
	lock                sync.Mutex
	calls, active, peak int
	failFirst           bool
	rateFirst           bool
	seen                map[string]int
	allowedMask         int
}

func (a *concurrentSummaryFixture) chatInstruction(ctx context.Context, prompt, input string) (string, error) {
	if !strings.HasPrefix(prompt, summaryV3Rules) {
		return a.longTextTestAI.chatInstruction(ctx, prompt, input)
	}
	rows, e := decodeSummaryTestInput(input)
	if e != nil || len(rows) == 0 {
		return "", fmt.Errorf("bad input")
	}
	mask := 0
	for i, k := range summaryV2Modules {
		if strings.Contains(prompt, "\n"+k.name+":") {
			mask |= 1 << i
		}
	}
	if a.allowedMask != 0 && mask&^a.allowedMask != 0 {
		return "", fmt.Errorf("paid work repeated")
	}
	a.lock.Lock()
	a.calls++
	a.active++
	if a.active > a.peak {
		a.peak = a.active
	}
	key := fmt.Sprintf("%d:%d:%d", mask, rows[0].ID, len(rows))
	a.seen[key]++
	fail, rate := a.failFirst, a.rateFirst
	a.failFirst = false
	a.rateFirst = false
	a.lock.Unlock()
	defer func() { a.lock.Lock(); a.active--; a.lock.Unlock() }()
	// Network latency fixture: tests measure orchestration, NOT provider speed.
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(45 * time.Millisecond):
	}
	if fail {
		return "", &providerResponseTimeout{&providerError{"ai_network_error", false}}
	}
	if rate {
		return "", rateLimitError("90")
	}
	return mockSummaryV3(prompt, input, "测试主题")
}
func TestSummaryV3BudgetCoverageAndParallelism(t *testing.T) {
	for _, n := range []int{98, 2776} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s, p, b, d, r, lines := summaryV3Fixture(t, n)
			defer s.close()
			plan := summaryV3Plan(lines, newSummaryCoverage(n))
			if n == 98 && len(plan) != 1 || n == 2776 && len(plan) > 6 {
				t.Fatalf("too many AI calls: %d", len(plan))
			}
			cov := newSummaryCoverage(n)
			for _, v := range plan {
				for i := v.span.start; i < v.span.end; i++ {
					if cov.missing(i)&v.mask != v.mask {
						t.Fatal("repeated source module")
					}
				}
				cov.add(v, summaryV3Result{})
			}
			if cov.count() != 4*n {
				t.Fatal("missing source")
			}
			a := &concurrentSummaryFixture{seen: map[string]int{}}
			b.ai = a
			start := time.Now()
			ok, e := b.aiStep(context.Background())
			elapsed := time.Since(start)
			if !ok || e != nil {
				t.Fatalf("run: %v %v", ok, e)
			}
			j := getJob(t, p, d, r, "general")
			if j["state"] != "done" {
				t.Fatalf("not done: %v", j)
			}
			if a.calls != len(plan) || a.peak != min(len(plan), summaryParallelism) {
				t.Fatalf("not parallel/budgeted: calls %d peak %d", a.calls, a.peak)
			}
			t.Logf("synthetic %d rows, %d requests, concurrency %d, wall %s", n, a.calls, a.peak, elapsed)
			if !p.record(d, r).SummaryDone {
				t.Fatal("library summary badge not complete")
			}
		})
	}
}
func TestSummaryV3ResumeFromOldPartial(t *testing.T) {
	s, p, b, d, r, lines := summaryV3Fixture(t, 2776)
	defer s.close()
	in, e := loadSummaryInput(s.db, d, r, "general")
	if e != nil {
		t.Fatal(e)
	}
	in.Instruction = summaryV2Prefix + summaryProfile(in.Instruction)
	if _, e = s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='general'", in.Instruction); e != nil {
		t.Fatal(e)
	}
	seed := func(m int, span summarySpan, marker bool) {
		t.Helper()
		phase := summaryPhase(m, span)
		var raw []byte
		if marker {
			phase += "-split"
			raw = []byte("split")
		} else {
			v := summaryItem{ID: lines[span.start].ID, Title: "历史断点", Text: "保留旧成果"}
			if m == 2 {
				v.Text = lines[span.start].Text
			}
			raw, _ = json.Marshal([]summaryItem{v})
		}
		sha := hashHex([]byte(summaryInstruction(in.Instruction, m) + "\x00" + summaryInputJSON(lines, span)))
		if _, e = s.db.Exec("INSERT INTO ai_text_steps(device_id,record_id,kind,template,phase,ordinal,input_sha,model,result) VALUES(?,?,'summary','general',?,?,?,'chat',?)", d, r, phase, span.start, sha, string(raw)); e != nil {
			t.Fatal(e)
		}
	}
	for _, v := range summaryV2Plan(lines) {
		if v.module < 2 {
			seed(v.module, v.span, false)
		}
	}
	seed(2, summarySpan{0, 700}, true)
	seed(2, summarySpan{0, 350}, true)
	seed(2, summarySpan{0, 175}, false)
	seed(2, summarySpan{175, 350}, false)
	if _, e = s.db.Exec("UPDATE ai_jobs SET state='blocked',attempts=6,model='chat',error='ai_network_error' WHERE kind='summary'"); e != nil {
		t.Fatal(e)
	}
	j := getJob(t, p, d, r, "general")
	if j["progress"].(map[string]any)["completed"] != float64(5902) {
		t.Fatalf("old progress: %v", j["progress"])
	}
	if p.record(d, r).SummaryDone {
		t.Fatal("blocked is not done")
	}
	a := &concurrentSummaryFixture{seen: map[string]int{}, failFirst: true, allowedMask: 12}
	b.ai = a
	retry := func() {
		p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "retry", "summary", "general"}, "", true, nil, 200)
	}
	retry()
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	j = getJob(t, p, d, r, "general")
	if j["state"] != "retry" || j["progress"].(map[string]any)["completed"].(float64) <= 5902 {
		t.Fatalf("parallel successes not retained: %v", j)
	}
	var splits int
	if e = s.db.QueryRow("SELECT count(*) FROM ai_text_steps WHERE phase LIKE 'summary-v3-%-split'").Scan(&splits); e != nil || splits != 0 {
		t.Fatalf("V4 must not recursively split: %d %v", splits, e)
	}
	b = &stageB{s: s, remote: b.remote, ai: a, asrModel: "asr", chatModel: "chat"}
	s.phaseB = b
	retry()
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	j = getJob(t, p, d, r, "general")
	if j["state"] != "done" || !strings.Contains(j["result"].(string), "保留旧成果") {
		t.Fatalf("resume failed: %v", j["state"])
	}
	repeated := 0
	for k, n := range a.seen {
		if n > 2 {
			t.Fatalf("unbounded repeated request: %s %d", k, n)
		}
		if n == 2 {
			repeated++
		}
	}
	if repeated != 1 {
		t.Fatalf("only timed-out span may be retried, repeated=%d", repeated)
	}
	var old int
	if e = s.db.QueryRow("SELECT count(*) FROM ai_text_steps WHERE phase LIKE 'summary-v2-%'").Scan(&old); e != nil || old != 9 {
		t.Fatalf("old steps changed: %d %v", old, e)
	}
	original := j["result"]
	p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "summary", "", "interview"}, "", true, nil, 200)
	a.allowedMask = 0
	for i := 0; i < 3; i++ {
		ok, e := b.aiStep(context.Background())
		if e != nil {
			t.Fatal(e)
		}
		if !ok {
			break
		}
	}
	if getJob(t, p, d, r, "interview")["state"] != "done" || getJob(t, p, d, r, "general")["result"] != original {
		t.Fatal("template history lost")
	}
}
func TestSummaryV3RateLimitStopsFutureWaves(t *testing.T) {
	s, p, b, d, r, _ := summaryV3Fixture(t, 2776)
	defer s.close()
	a := &concurrentSummaryFixture{seen: map[string]int{}, rateFirst: true}
	b.ai = a
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	j := getJob(t, p, d, r, "general")
	if j["state"] != "retry" || j["error"] != "ai_rate_limited" || a.calls > summaryParallelism {
		t.Fatalf("unbounded retry: %v, calls %d", j, a.calls)
	}
	if j["next_at"].(float64) < float64(time.Now().Unix()+80) {
		t.Fatal("Retry-After ignored")
	}
}
func TestSummaryV3RejectsMissingOrFakeEvidence(t *testing.T) {
	lines := []summaryLine{{ID: 1, Text: "真实原话"}}
	p := summaryV3Task{summarySpan{0, 1}, 12}
	for _, raw := range []string{`{"quotes":[]}`, `{"quotes":[{"id":1,"text":"假原话"}],"todos":[]}`, `{"quotes":[],"todos":[],"other":[]}`} {
		if _, ok := decodeSummaryV3(raw, lines, p); ok {
			t.Fatal("bad output accepted")
		}
	}
}

type partialSummaryAI struct {
	longTextTestAI
	masks []int
}

func (a *partialSummaryAI) chatInstruction(ctx context.Context, prompt, input string) (string, error) {
	if !strings.HasPrefix(prompt, summaryV3Rules) {
		return a.longTextTestAI.chatInstruction(ctx, prompt, input)
	}
	mask := 0
	for m, k := range summaryV2Modules {
		if strings.Contains(prompt, "\n"+k.name+":") {
			mask |= 1 << m
		}
	}
	a.masks = append(a.masks, mask)
	raw, e := mockSummaryV3(prompt, input, "测试主题")
	if len(a.masks) == 1 {
		var v summaryV3Result
		_ = json.Unmarshal([]byte(raw), &v)
		v["quotes"] = []summaryItem{{ID: 1, Text: "假原话"}}
		b, _ := json.Marshal(v)
		return string(b), nil
	}
	return raw, e
}
func TestSummaryV3PartialResultsRetryOnlyInvalidModule(t *testing.T) {
	s, p, b, d, r, _ := summaryV3Fixture(t, 98)
	defer s.close()
	a := &partialSummaryAI{}
	b.ai = a
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	j := getJob(t, p, d, r, "general")
	if j["state"] != "retry" || j["progress"].(map[string]any)["completed"] != float64(294) {
		t.Fatalf("valid modules lost: %v", j)
	}
	p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "retry", "summary", "general"}, "", true, nil, 200)
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if j = getJob(t, p, d, r, "general"); j["state"] != "done" || strings.Contains(j["result"].(string), "假原话") {
		t.Fatalf("invalid quote published: %v", j)
	}
	if len(a.masks) != 2 || a.masks[0] != 15 || a.masks[1] != 4 {
		t.Fatalf("repeated valid modules: %v", a.masks)
	}
}
