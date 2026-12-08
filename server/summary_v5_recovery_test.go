package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestSummaryV5RecoveryNormalization(t *testing.T) {
	lines := []summaryLine{{ID: 1, Speaker: "甲", Text: "第一句。"}, {ID: 2, Speaker: "甲", Text: "实际案例。"}, {ID: 3, Speaker: "甲", Text: "应当保留的清晰完整原话。"}}
	p := summaryV3Task{summarySpan{1, 3}, 15}
	v, mask, reasons := decodeSummaryV5Recovery(`{"overview":[{"heading":"主题","content":"深入正文"}],"chapters":{"items":[{"start_id":"2","end":999,"title":"案例","summary":"案例概要"}]},"quotes":[{"id":"3","end":"3"}],"todos":[]}`, lines, p)
	if mask != 15 || len(reasons) != 0 || v["overview"][0].ID != 2 || v["overview"][0].End != 3 || v["chapters"][0].ID != 2 || v["chapters"][0].End != 2 || v["quotes"][0].Text != lines[2].Text {
		t.Fatalf("format-only repair failed: %+v %d %v", v, mask, reasons)
	}
	_, mask, reasons = decodeSummaryV5Recovery(`{"overview":[{"title":"主题","text":"内容"}],"chapters":[{"id":1,"title":"章","text":"不得接受越界时间戳"}],"quotes":[],"todos":[]}`, lines, p)
	if mask != 13 || len(reasons) != 1 || reasons[0] != "chapters:anchor_outside_rows" {
		t.Fatalf("bad source accepted or valid work discarded: %d %v", mask, reasons)
	}
	_, mask, _ = decodeSummaryV5Recovery(`{"overview":[{"title":"主题","text":"内容","summary":"冲突内容"}],"chapters":[{"title":"章","text":"缺少依据"}],"quotes":null,"todos":[]}`, lines, p)
	if mask != 8 {
		t.Fatalf("invalid module accepted: %d", mask)
	}
	_, mask, _ = decodeSummaryV5Recovery(`[{"title":"主题","text":"普通数组"}]`, lines, summaryV3Task{p.span, 1})
	if mask != 1 {
		t.Fatal("unambiguous single module array rejected")
	}
	_, mask, _ = decodeSummaryV5Recovery(`[{"title":"主题","text":"普通数组"}]`, lines, p)
	if mask != 0 {
		t.Fatal("ambiguous multi-module array accepted")
	}
}

type v5RecoveryFixture struct {
	longTextTestAI
	mu    sync.Mutex
	calls []summaryV3Task
}

func (a *v5RecoveryFixture) chatInstruction(ctx context.Context, prompt, input string) (string, error) {
	if strings.HasPrefix(prompt, summaryV5ContextPrompt) {
		return "", fmt.Errorf("existing context regenerated")
	}
	if !strings.HasPrefix(prompt, summaryV5Rules) && !strings.HasPrefix(prompt, summaryV5RescuePrefix) {
		return a.longTextTestAI.chatInstruction(ctx, prompt, input)
	}
	rows, e := decodeSummaryTestInput(input)
	if e != nil || len(rows) == 0 || len(rows) > 520 || len(input) > 32000 {
		return "", fmt.Errorf("oversized or missing source")
	}
	mask := 0
	out := map[string]any{}
	for m, k := range summaryV2Modules {
		if !strings.Contains(prompt, "\n"+k.name+":") {
			continue
		}
		mask |= 1 << m
		if m >= 2 {
			return "", fmt.Errorf("regenerated completed %s", k.name)
		}
		if m == 0 {
			out[k.name] = []map[string]any{{"title": fmt.Sprintf("主题%d", rows[0].ID), "text": "保留完整事实与实例。"}}
		} else {
			out[k.name] = []map[string]any{{"id": fmt.Sprint(rows[0].ID), "title": "章节", "text": "按实际讨论整理。"}}
		}
	}
	a.mu.Lock()
	a.calls = append(a.calls, summaryV3Task{summarySpan{rows[0].ID - 1, rows[len(rows)-1].ID}, mask})
	a.mu.Unlock()
	raw, e := json.Marshal(out)
	return string(raw), e
}
func TestSummaryV5RecoveryResumeProductionShape(t *testing.T) {
	s, p, b, d, r, lines := summaryV3Fixture(t, 2776)
	defer s.close()
	profile := summaryV5Prefix + summaryV2Themes["general"] + "\n" + summaryV5Guides["general"]
	if _, e := s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='general'", profile); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("UPDATE ai_jobs SET state='retry',attempts=0,next_at=0,model='chat',error='ai_summary_output_invalid' WHERE kind='summary' AND template='general'"); e != nil {
		t.Fatal(e)
	}
	save := func(phase string, start int, prompt, input, result string) {
		t.Helper()
		if _, e := s.db.Exec("INSERT INTO ai_text_steps VALUES(?,?,'summary','general',?,?,?,'chat',?)", d, r, phase, start, hashHex([]byte(prompt+"\x00"+input)), result); e != nil {
			t.Fatal(e)
		}
	}
	full := summarySpan{0, len(lines)}
	contextRaw := `{"scene":"interview","anchors":[{"id":1,"end":1,"kind":"role"}]}`
	c, valid := decodeSummaryV5Context(contextRaw, full)
	if !valid {
		t.Fatal("bad fixture context")
	}
	save(summaryV5ContextPhase(full), 0, summaryV5ContextInstruction(2), summaryV5Input(lines, full, nil), contextRaw)
	ev := summaryV5EvidenceFor(lines, []summaryV5Context{c})
	for _, batch := range []struct{ start, n, mask, accepted int }{{0, 920, 14, 12}, {0, 920, 2, 2}, {920, 907, 14, 8}, {920, 907, 6, 4}, {1827, 875, 14, 12}, {2702, 74, 14, 12}, {2702, 74, 2, 2}} {
		task := summaryV3Task{summarySpan{batch.start, batch.start + batch.n}, batch.mask}
		v := summaryV5Result{}
		for m, k := range summaryV2Modules {
			if batch.accepted&(1<<m) == 0 {
				continue
			}
			v[k.name] = []summaryV5Item{}
			if m == 1 {
				v[k.name] = []summaryV5Item{{ID: batch.start + 1, End: batch.start + batch.n, Title: "旧章节", Text: "既有有效成果。"}}
			}
		}
		raw, _ := json.Marshal(v)
		save(summaryV5Phase(task), batch.start, summaryV5Instruction(profile, batch.mask), summaryV5Input(lines, task.span, ev), string(raw))
	}
	before := getJob(t, p, d, r, "general")
	if got := before["progress"].(map[string]any)["completed"]; got != float64(9322) {
		t.Fatalf("legacy coverage not preserved: %v", got)
	}
	a := &v5RecoveryFixture{}
	b.ai = a
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	job := getJob(t, p, d, r, "general")
	if job["state"] != "done" {
		t.Fatalf("recovery not completed: %v", job)
	}
	if !strings.Contains(job["result"].(string), "既有有效成果") || !strings.Contains(job["result"].(string), "保留完整事实") {
		t.Fatal("old/new output lost")
	}
	covered := newSummaryCoverage(len(lines))
	for _, task := range a.calls {
		for m := 0; m < 4; m++ {
			if task.mask&(1<<m) == 0 {
				continue
			}
			for i := task.span.start; i < task.span.end; i++ {
				if covered.covered[m][i] || m == 1 && (i < 920 || i >= 2702) {
					t.Fatal("valid range requested again")
				}
				covered.covered[m][i] = true
			}
		}
	}
	if got := covered.count(); got != 5478-920 {
		t.Fatalf("unexpected recovery coverage: %d", got)
	}
	t.Logf("recovered exactly %d missing units in %d bounded calls", covered.count(), len(a.calls))
}
func TestSummaryV5RecoveryRetryPlanAndBudget(t *testing.T) {
	lines := make([]summaryLine, 2776)
	for i := range lines {
		lines[i] = summaryLine{ID: i + 1, Text: "原文逐字稿", Speaker: "甲"}
	}
	for attempt, limit := range []int{520, 350, 240, 120, 120, 120} {
		c := newSummaryCoverage(len(lines))
		plan := summaryV5RecoveryPlan(lines, c, nil, attempt)
		for _, p := range plan {
			if p.span.end-p.span.start > limit {
				t.Fatal("retry did not shrink")
			}
			if n := len(summaryV5RecoveryInstruction(summaryV5Prefix+strings.Repeat("a", 4000), p)); n > 8192 {
				t.Fatalf("prompt exceeds budget: %d", n)
			}
			c.add(p, summaryV3Result{})
		}
		if c.count() != len(lines)*4 {
			t.Fatal("lost raw rows")
		}
	}
}
