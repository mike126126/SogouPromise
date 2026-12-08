package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestSummaryV4CompactQuotesAndIndependentValidation(t *testing.T) {
	lines := []summaryLine{{ID: 1, Text: "真正的原话"}, {ID: 2, Text: "第二个原句"}}
	task := summaryV3Task{summarySpan{0, 2}, 12}
	for _, raw := range []string{`{"quotes":[1,"2"],"todos":[]}`, `{"quotes":[{"id":1},{"id":"2","text":"第二个原句"}],"todos":[]}`} {
		out, mask, _ := decodeSummaryV4Partial(raw, lines, task)
		if mask != 12 || len(out["quotes"]) != 2 || out["quotes"][0].Text != lines[0].Text || out["quotes"][1].Text != lines[1].Text {
			t.Fatalf("wrong result: %v %d", out, mask)
		}
	}
	for _, raw := range []string{`{"quotes":[3],"todos":[]}`, `{"quotes":[{"id":1,"text":"伪造原话"}],"todos":[]}`, `{"quotes":null,"todos":[]}`} {
		_, mask, _ := decodeSummaryV4Partial(raw, lines, task)
		if mask != 8 {
			t.Fatalf("false coverage: %d", mask)
		}
	}
	for _, raw := range []string{`{"quotes":[]}`, `{"quotes":[],"todos":null}`, `{"quotes":[],"todos":[{"id":3,"text":"做事"}]}`} {
		_, mask, _ := decodeSummaryV4Partial(raw, lines, task)
		if mask != 4 {
			t.Fatalf("false coverage: %d", mask)
		}
	}
}

type v4RecoveryAI struct {
	longTextTestAI
	mu      sync.Mutex
	covered summaryCoverage
	calls   int
}

func (a *v4RecoveryAI) chatInstruction(ctx context.Context, prompt, input string) (string, error) {
	if !strings.HasPrefix(prompt, summaryV3Rules) {
		return a.longTextTestAI.chatInstruction(ctx, prompt, input)
	}
	rows, e := decodeSummaryTestInput(input)
	if e != nil || len(rows) == 0 {
		return "", fmt.Errorf("empty input")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls++
	out := map[string]any{}
	for m, k := range summaryV2Modules {
		if !strings.Contains(prompt, "\n"+k.name+":") {
			continue
		}
		if m < 2 {
			return "", fmt.Errorf("repeated completed overview or chapters")
		}
		for _, r := range rows {
			if a.covered.covered[m][r.ID-1] {
				return "", fmt.Errorf("repeated completed source %d module %d", r.ID, m)
			}
			a.covered.covered[m][r.ID-1] = true
		}
		if m == 2 {
			out[k.name] = []int{rows[0].ID}
		} else {
			out[k.name] = []summaryItem{}
		}
	}
	raw, e := json.Marshal(out)
	return string(raw), e
}

// Reproduce the real 1:50:02 recording's 67.5% checkpoint topology with
// synthetic text only. No private transcript or real provider credentials.
func TestSummaryV4Resume7500WithoutRecursiveSplits(t *testing.T) {
	s, p, b, d, r, lines := summaryV3Fixture(t, 2776)
	defer s.close()
	in, e := loadSummaryInput(s.db, d, r, "general")
	if e != nil {
		t.Fatal(e)
	}
	profile := summaryV2Prefix + summaryProfile(in.Instruction)
	if _, e = s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='general'", profile); e != nil {
		t.Fatal(e)
	}
	save := func(phase string, span summarySpan, prompt, raw string) {
		t.Helper()
		sha := hashHex([]byte(prompt + "\x00" + summaryInputJSON(lines, span)))
		if _, e = s.db.Exec("INSERT INTO ai_text_steps(device_id,record_id,kind,template,phase,ordinal,input_sha,model,result) VALUES(?,?,'summary','general',?,?,?,'chat',?)", d, r, phase, span.start, sha, raw); e != nil {
			t.Fatal(e)
		}
	}
	v2 := func(m, start, n int, split bool) {
		t.Helper()
		span := summarySpan{start, start + n}
		phase := summaryPhase(m, span)
		raw := "[]"
		if split {
			phase += "-split"
			raw = "split"
		} else if m < 2 {
			data, _ := json.Marshal([]summaryItem{{ID: start + 1, Title: "已完成主题", Text: "已完成历史内容"}})
			raw = string(data)
		}
		save(phase, span, summaryInstruction(profile, m), raw)
	}
	for _, plan := range summaryV2Plan(lines) {
		if plan.module < 2 {
			v2(plan.module, plan.span.start, plan.span.end-plan.span.start, false)
		}
	}
	// Original V2 quote leaves cover [0,656); their split ancestors are
	// identical to the real report, including the unfinished [656,700) leaf.
	for _, span := range [][2]int{{0, 700}, {0, 350}, {0, 175}, {87, 88}, {175, 175}, {175, 87}, {218, 44}, {262, 88}, {262, 44}, {306, 44}, {350, 350}, {350, 175}, {437, 88}, {437, 44}, {437, 22}, {525, 175}, {525, 87}, {525, 43}, {568, 44}, {612, 88}, {656, 44}} {
		v2(2, span[0], span[1], true)
	}
	for _, span := range [][2]int{{0, 87}, {87, 44}, {131, 44}, {175, 43}, {218, 22}, {240, 22}, {262, 22}, {284, 22}, {306, 22}, {328, 22}, {350, 87}, {437, 11}, {448, 11}, {459, 22}, {481, 44}, {525, 21}, {546, 22}, {568, 22}, {590, 22}, {612, 44}} {
		v2(2, span[0], span[1], false)
	}
	v3 := func(mask, start, n int, raw string, split bool) {
		task := summaryV3Task{summarySpan{start, start + n}, mask}
		phase := summaryV3Phase(task)
		if split {
			phase += "-split"
		}
		save(phase, task.span, summaryV3Instruction(profile, mask), raw)
	}
	for _, n := range []int{656, 328, 164, 82, 41, 20, 10, 5, 2} {
		v3(8, 0, n, "split", true)
	}
	v3(12, 656, 911, `{"todos":[]}`, false)
	for _, n := range []int{911, 455, 227, 113, 56, 28} {
		v3(4, 656, n, "split", true)
	}
	v3(12, 1567, 892, "split", true)
	v3(12, 1567, 446, "split", true)
	v3(12, 1567, 223, `{"todos":[]}`, false)
	for _, n := range []int{223, 111, 55} {
		v3(4, 1567, n, "split", true)
	}
	v3(12, 2459, 317, "split", true)
	v3(12, 2459, 158, "split", true)
	v3(12, 2459, 79, `{"quotes":[],"todos":[]}`, false)
	v3(12, 2538, 79, "split", true)
	v3(12, 2538, 39, "split", true)
	if _, e = s.db.Exec("UPDATE ai_jobs SET state='blocked',attempts=6,model='chat',error='ai_summary_output_invalid' WHERE kind='summary'"); e != nil {
		t.Fatal(e)
	}
	j := getJob(t, p, d, r, "general")
	if got := j["progress"].(map[string]any)["completed"]; got != float64(7500) {
		t.Fatalf("incorrect resumed coverage: %v", got)
	}
	steps, e := s.summaryCheckpoints(d, r, "general")
	if e != nil {
		t.Fatal(e)
	}
	c, e := summaryV4Coverage(lines, profile, "chat", steps)
	if e != nil {
		t.Fatal(e)
	}
	plan := summaryV3Plan(lines, c)
	if len(plan) > 6 {
		t.Fatalf("unexpected request count %d", len(plan))
	}
	a := &v4RecoveryAI{covered: c}
	b.ai = a
	p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "retry", "summary", "general"}, "", true, nil, 200)
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	j = getJob(t, p, d, r, "general")
	if j["state"] != "done" || !strings.Contains(j["result"].(string), "已完成历史内容") || a.calls != len(plan) {
		t.Fatalf("recovery failed: %v calls %d", j["state"], a.calls)
	}
	after, e := s.summaryCheckpoints(d, r, "general")
	if e != nil {
		t.Fatal(e)
	}
	for k, v := range steps {
		if after[k] != v {
			t.Fatalf("old checkpoint changed: %v", k)
		}
	}
	for k := range after {
		if strings.HasPrefix(k.phase, "summary-v4-") && strings.HasSuffix(k.phase, "-split") {
			t.Fatal("new recursive split")
		}
	}
	t.Logf("recovered 7500/11104 with %d mock requests; legacy checkpoints retained", a.calls)
}
