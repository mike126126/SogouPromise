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

type v5RescueFaultAI struct {
	longTextTestAI
	mu                sync.Mutex
	calls             []summaryV3Task
	primary, contexts int
	// Fail large chapters until recovery uses smaller windows. Other
	// modules remain healthy; a network failure can interrupt the attempt.
	fault string
}

func (a *v5RescueFaultAI) chatInstruction(ctx context.Context, prompt, input string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if strings.HasPrefix(prompt, summaryV5ContextPrompt) {
		a.contexts++
		if a.fault == "quota" {
			return "", &providerError{"ai_insufficient_balance", true}
		}
		return "malformed context", nil
	}
	if strings.HasPrefix(prompt, summaryV5Rules) {
		a.primary++
		return "{broken", nil
	}
	if !strings.HasPrefix(prompt, summaryV5RescuePrefix) {
		return "", fmt.Errorf("unexpected prompt")
	}
	rows, e := decodeSummaryTestInput(input)
	if e != nil || len(rows) == 0 {
		return "", fmt.Errorf("missing source")
	}
	mask := 0
	for i, k := range summaryV2Modules {
		if strings.Contains(prompt, "\n"+k.name+":") {
			mask |= 1 << i
		}
	}
	a.calls = append(a.calls, summaryV3Task{summarySpan{rows[0].ID - 1, rows[len(rows)-1].ID}, mask})
	switch a.fault {
	case "persistent":
		return "{}", nil
	case "quota":
		return "", &providerError{"ai_insufficient_balance", true}
	case "network":
		return "", &providerError{"ai_network_error", false}
	}
	switch mask {
	case 1:
		return "## 本段的实际主题\n\n完整整理录音中提供的原始事实。", nil
	case 2:
		if len(rows) > 160 {
			return "{bad chapter format", nil
		}
		return "## 真实讨论内容\n\n按原始录音的这一时间窗口整理。", nil
	case 4:
		return "NONE", nil
	case 8:
		return "[待确认] 整理后补充照片资料。", nil
	}
	return "", fmt.Errorf("unexpected mask: %d", mask)
}

func TestSummaryV5RescueExact92Percent(t *testing.T) {
	s, p, b, d, r, lines := summaryV3Fixture(t, 2776)
	defer s.close()
	if _, e := s.db.Exec("UPDATE ai_jobs SET state='done',result='原有通用总结' WHERE kind='summary' AND template='general'"); e != nil {
		t.Fatal(e)
	}
	p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "summary", "", "client"}, "", true, nil, 200)
	profile := summaryV5Prefix + summaryV2Themes["client"] + "\n" + summaryV5Guides["client"]
	if _, e := s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='client'", profile); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("UPDATE ai_jobs SET state='retry',attempts=5,next_at=0,model='chat',error='ai_summary_output_invalid' WHERE kind='summary' AND template='client'"); e != nil {
		t.Fatal(e)
	}
	save := func(phase string, start int, prompt, input, result string) {
		t.Helper()
		if _, e := s.db.Exec("INSERT INTO ai_text_steps VALUES(?,?,'summary','client',?,?,?,'chat',?)", d, r, phase, start, hashHex([]byte(prompt+"\x00"+input)), result); e != nil {
			t.Fatal(e)
		}
	}
	full := summarySpan{0, len(lines)}
	raw := `{"scene":"interview","anchors":[{"id":1,"end":1,"kind":"role"}]}`
	c, ok := decodeSummaryV5Context(raw, full)
	if !ok {
		t.Fatal("fixture context")
	}
	save(summaryV5ContextPhase(full), 0, summaryV5ContextInstruction(2), summaryV5Input(lines, full, nil), raw)
	ev := summaryV5EvidenceFor(lines, []summaryV5Context{c})
	old := 0
	for m, k := range summaryV2Modules {
		for start := 0; start < len(lines); start += 520 {
			if m == 1 && start == 520 || m == 3 && start == 2080 {
				continue
			}
			task := summaryV3Task{summarySpan{start, min(start+520, len(lines))}, 1 << m}
			items := []summaryV5Item{}
			if m < 2 {
				items = append(items, summaryV5Item{ID: start + 1, End: task.span.end, Title: "旧成果", Text: "保留有效断点的正文。"})
			}
			raw, _ := json.Marshal(summaryV5Result{k.name: items})
			save(summaryV5RecoveryPhase(task), start, summaryV5RecoveryInstruction(profile, task), summaryV5Input(lines, task.span, ev), string(raw))
			old++
		}
	}
	before := getJob(t, p, d, r, "client")
	if got := before["progress"].(map[string]any)["completed"]; got != float64(12840) {
		t.Fatalf("coverage %v", got)
	}
	// Clicking retry must preserve the previous error so the old primary
	// protocol is not repeated. Recovery is also automatic without clicking.
	p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "retry", "summary", "client"}, "", true, nil, 200)
	a := &v5RescueFaultAI{}
	b.ai = a
	if ok, e := b.runAI(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	job := getJob(t, p, d, r, "client")
	if job["state"] != "done" || a.primary != 0 || a.contexts != 0 {
		t.Fatalf("recovery failed: %v %d %d", job["state"], a.primary, a.contexts)
	}
	if !strings.Contains(job["result"].(string), "保留有效断点") || !strings.Contains(job["result"].(string), "整理后补充照片资料") {
		t.Fatal("old or newly recovered content lost")
	}
	if got := getJob(t, p, d, r, "general")["result"]; got != "原有通用总结" {
		t.Fatal("other template changed")
	}
	var preserved int
	if e := s.db.QueryRow("SELECT count(*) FROM ai_text_steps WHERE template='client' AND phase LIKE 'summary-v5-r1-%'").Scan(&preserved); e != nil || preserved != old {
		t.Fatal("old checkpoint lost", preserved, e)
	}
	for _, call := range a.calls {
		if !(call.mask == 2 && call.span.start >= 520 && call.span.end <= 1040 || call.mask == 8 && call.span.start >= 2080 && call.span.end <= 2600) {
			t.Fatal("already saved area regenerated", call)
		}
	}
	if len(a.calls) != 8 {
		t.Fatalf("expected 4 initial calls and 4 smaller recovery calls, got %d", len(a.calls))
	}
	t.Logf("12840/13880 -> completed; retained %d valid R1 checkpoints, %d calls only on missing ranges", old, len(a.calls))
}

func TestSummaryV5RescueFaultsAndRestart(t *testing.T) {
	for _, fault := range []string{"persistent", "network", "quota"} {
		t.Run(fault, func(t *testing.T) {
			s, p, b, d, r, _ := summaryV3Fixture(t, 98)
			defer s.close()
			if _, e := s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='general'", summaryV5Prefix+summaryV2Themes["general"]); e != nil {
				t.Fatal(e)
			}
			a := &v5RescueFaultAI{fault: fault}
			b.ai = a
			if ok, e := b.runAI(context.Background()); !ok || e != nil {
				t.Fatal(ok, e)
			}
			j := getJob(t, p, d, r, "general")
			if fault == "quota" {
				if j["state"] != "blocked" || j["error"] != "ai_insufficient_balance" {
					t.Fatalf("quota misclassified: %v", j)
				}
				return
			}
			if j["state"] != "retry" || a.primary != 1 {
				t.Fatalf("unexpected retry: %v", j)
			}
			if fault == "persistent" {
				// Escalation is bounded; after exhausting repeated no-progress
				// attempts the task is blocked, never reported as complete.
				for i := 0; i < 5 && getJob(t, p, d, r, "general")["state"] != "blocked"; i++ {
					if _, e := s.db.Exec("UPDATE ai_jobs SET next_at=0 WHERE kind='summary'"); e != nil {
						t.Fatal(e)
					}
					if ok, e := b.runAI(context.Background()); !ok || e != nil {
						t.Fatal(ok, e)
					}
				}
				if j = getJob(t, p, d, r, "general"); j["state"] != "blocked" || a.primary != 1 || len(a.calls) > 32 {
					t.Fatalf("unbounded or fake result: %v calls=%d", j, len(a.calls))
				}
				p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "retry", "summary", "general"}, "", true, nil, 200)
			} else {
				if _, e := s.db.Exec("UPDATE ai_jobs SET next_at=0 WHERE kind='summary'"); e != nil {
					t.Fatal(e)
				}
			}
			// Recreate the worker (no in-memory route). It resumes exactly from DB.
			a2 := &v5RescueFaultAI{}
			worker := *b
			worker.ai = a2
			s.phaseB = &worker
			if ok, e := worker.runAI(context.Background()); !ok || e != nil {
				t.Fatal(ok, e)
			}
			if j = getJob(t, p, d, r, "general"); j["state"] != "done" || a2.primary != 0 {
				t.Fatalf("durable route failed: %v", j)
			}
		})
	}
}

func TestSummaryV5RescueFormats(t *testing.T) {
	lines := []summaryLine{{ID: 1, Speaker: "甲", Text: "真正值得坚持的是长期行动。"}, {ID: 2, Speaker: "甲", Text: "周五提供附件。"}}
	cases := []struct {
		mask  int
		raw   string
		valid bool
	}{
		{1, "## 标题\n\n真实且完整的主题内容。", true}, {1, "{}", false}, {1, "NONE", false}, {1, "## 无正文", false}, {1, "抱歉，我无法生成总结。", false}, {1, `"NONE"`, false},
		{2, "实质章节内容与具体事实。", true}, {2, "[]", false}, {2, "## 无正文", false},
		{4, "1-2", true}, {4, "NONE", true}, {4, "3", false}, {4, "两个金句", false}, {4, "", false}, {4, "未发现明确待办事项", false},
		{8, "[待确认] 周五提供附件", true}, {8, "confirmed: 周五提供附件", true}, {8, "NONE", true}, {8, "周五提供附件", false}, {8, "{}", false},
	}
	for _, tc := range cases {
		_, mask, reason := decodeSummaryV5Rescue(tc.raw, lines, summaryV3Task{summarySpan{0, 2}, tc.mask})
		if (mask == tc.mask) != tc.valid {
			t.Errorf("mask=%d raw=%q accepted=%d reason=%s", tc.mask, tc.raw, mask, reason)
		}
	}
}
func TestSummaryV5ContextFormatRecovery(t *testing.T) {
	s, p, b, d, r, _ := summaryV3Fixture(t, 2776)
	defer s.close()
	if _, e := s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='general'", summaryV5Prefix+summaryV2Themes["general"]); e != nil {
		t.Fatal(e)
	}
	a := &v5RescueFaultAI{fault: "network"}
	b.ai = a
	if ok, e := b.runAI(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if j := getJob(t, p, d, r, "general"); j["state"] != "retry" || a.contexts != 1 {
		t.Fatal("context recovery failed", j)
	}
	var saved int
	if e := s.db.QueryRow("SELECT count(*) FROM ai_text_steps WHERE phase LIKE 'summary-v5-context-local-%'").Scan(&saved); e != nil || saved != 1 {
		t.Fatal("local context not saved", saved, e)
	}
	// Must retain context on later retry; a raw context failure cannot
	// invalidate existing module hashes or spin the context call.
	if _, e := s.db.Exec("UPDATE ai_jobs SET next_at=? WHERE kind='summary'", time.Now().Unix()-1); e != nil {
		t.Fatal(e)
	}
	a2 := &v5RescueFaultAI{fault: "network"}
	b.ai = a2
	if ok, e := b.runAI(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if a2.contexts != 0 || a2.primary != 0 {
		t.Fatal("saved context or route regenerated")
	}
}
