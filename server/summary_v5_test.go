package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestSummaryV5TemplatesAndProviderBudget(t *testing.T) {
	if len(summaryV5Guides) != len(builtinTemplateIDs) {
		t.Fatal("missing template")
	}
	seen := map[string]bool{}
	for _, id := range builtinTemplateIDs {
		g := summaryV5Guides[id]
		if g == "" || seen[g] {
			t.Fatalf("no separate scenario guide: %s", id)
		}
		seen[g] = true
	}
	for _, p := range []string{summaryV5Prefix + strings.Repeat("a", 4000), summaryV5Prefix + summaryV2Themes["medical"] + "\n" + summaryV5Guides["medical"]} {
		if n := len(summaryV5Instruction(p, 15)); n > 8192 {
			t.Fatalf("provider instruction limit: %d", n)
		}
	}
}

func TestSummaryV5GroundedQuotesAndMarkdown(t *testing.T) {
	t0, t1, t2, t3 := 0.0, 20.0, 40.0, 60.0
	lines := []summaryLine{
		{ID: 1, Speaker: "甲", Text: "真正值得坚持的事情，", Start: &t0},
		{ID: 2, Speaker: "甲", Text: "不是一时的热情，而是长期的行动。", Start: &t1},
		{ID: 3, Speaker: "乙", Text: "嗯，那个，", Start: &t2},
		{ID: 4, Speaker: "乙", Text: "我们将在周五提供完整的项目文档。", Start: &t3},
		{ID: 5, Text: "无法确认说话人的第一段，"},
		{ID: 6, Text: "无法确认说话人的第二段。"},
	}
	raw := `{"overview":[{"id":1,"end":2,"title":"主题","text":"**核心观点**\n\n- 具体证据\n  - 次要细节\n# 金句精选\n[音频 00:10:00] <img>"}],"chapters":[{"id":1,"end":2,"title":"行动","text":"内容"}],"quotes":[{"id":1,"end":2,"text":"伪造金句"},{"id":1,"end":3},3,{"id":5,"end":6},4,4],"todos":[{"id":4,"end":4,"text":"乙周五提供项目文档","status":"confirmed"},{"id":4,"text":"乙周五提供项目文档","status":"confirmed"},{"id":4,"text":"如需额外资料再联系","status":"conditional"}]}`
	task := summaryV3Task{summarySpan{0, len(lines)}, 15}
	v, mask := decodeSummaryV5(raw, lines, task)
	if mask != 15 || len(v["quotes"]) != 3 {
		t.Fatalf("module or quote filtering: %d %+v", mask, v)
	}
	if v["quotes"][0].Text != lines[0].Text+" "+lines[1].Text {
		t.Fatal("not source quote")
	}
	if _, ok := summaryV5QuoteText(lines, 1, 3); ok {
		t.Fatal("mixed speakers")
	}
	if _, ok := summaryV5QuoteText(lines, 5, 6); ok {
		t.Fatal("unknown speaker joined")
	}
	c := summaryV5Coverage{coverage: newSummaryCoverage(len(lines))}
	c.add(task, v)
	result := renderSummaryV5(lines, c.items)
	for _, s := range []string{"**核心观点**\n\n- 具体证据\n  - 次要细节", "### 金句精选", "［音频 00:10:00]", "＜img＞", "> [音频 00:00:00] 真正值得坚持的事情， 不是一时的热情，而是长期的行动。", "- 待确认 · 如需额外资料再联系"} {
		if !strings.Contains(result, s) {
			t.Fatalf("lost content %q: %s", s, result)
		}
	}
	if strings.Contains(result, "伪造金句") || strings.Contains(result, "[音频 00:10:00]") || strings.Count(result, "- 乙周五提供项目文档") != 1 || strings.Count(result, "> [音频") != 2 {
		t.Fatalf("bad final output: %s", result)
	}
	_, mask = decodeSummaryV5(`{"quotes":[{"id":123,"end":123}],"todos":[]}`, lines, task)
	if mask != 8 {
		t.Fatal("out of source evidence accepted or valid module lost")
	}
}
func TestSummaryV5StableSpeakerAndEvidence(t *testing.T) {
	lines := []summaryLine{{ID: 1, Speaker: "提问者", Text: "我毕业于甲学院。"}, {ID: 2, Speaker: "受访者", Text: "我毕业于乙大学。"}, {ID: 3, Speaker: "受访者", Text: "报名13人，实际参加11人。"}}
	c, ok := decodeSummaryV5Context(`{"scene":"interview","anchors":[{"id":1,"end":2,"kind":"role"},{"id":3,"end":3,"kind":"number"},{"id":99,"end":100,"kind":"case"}]}`, summarySpan{0, 3})
	if !ok || len(c.Anchors) != 2 {
		t.Fatal("invalid evidence accepted")
	}
	ev := summaryV5EvidenceFor(lines, []summaryV5Context{c})
	raw := summaryV5Input(lines, summarySpan{1, 3}, ev)
	got, e := decodeSummaryTestInput(raw)
	if e != nil || len(got) != 2 || got[0].Speaker != "受访者" || got[1].Text != lines[2].Text {
		t.Fatalf("speaker/input changed: %+v %v", got, e)
	}
	for _, x := range []string{"甲学院", "乙大学", "报名13人，实际参加11人"} {
		if !strings.Contains(raw, x) {
			t.Fatalf("evidence missing %s", x)
		}
	}
}

type v5FixtureAI struct {
	longTextTestAI
	mu5             sync.Mutex
	contexts, calls int
	failFirst       bool
}

func (a *v5FixtureAI) chatInstruction(ctx context.Context, prompt, input string) (string, error) {
	if strings.HasPrefix(prompt, summaryV5ContextPrompt) {
		a.mu5.Lock()
		a.contexts++
		a.mu5.Unlock()
		return `{"scene":"interview","anchors":[{"id":1,"end":1,"kind":"role"}],"followups":[{"id":1,"end":1,"text":"待补充项目附件","status":"conditional"}]}`, nil
	}
	if !strings.HasPrefix(prompt, summaryV5Rules) && !strings.HasPrefix(prompt, summaryV5RescuePrefix) {
		if strings.Contains(prompt, "简短、具体的中文标题") {
			return "测试标题", nil
		}
		return a.longTextTestAI.chatInstruction(ctx, prompt, input)
	}
	rows, e := decodeSummaryTestInput(input)
	if e != nil || len(rows) == 0 {
		return "", fmt.Errorf("bad source")
	}
	if !strings.Contains(input, `"context":`) {
		return "", fmt.Errorf("missing shared evidence")
	}
	a.mu5.Lock()
	a.calls++
	fail := a.failFirst && strings.Contains(prompt, "\ntodos:")
	if fail {
		a.failFirst = false
	}
	a.mu5.Unlock()
	result := summaryV5Result{}
	for m, k := range summaryV2Modules {
		if !strings.Contains(prompt, "\n"+k.name+":") {
			continue
		}
		if fail && m == 3 {
			continue
		}
		if m >= 2 {
			result[k.name] = []summaryV5Item{}
			continue
		}
		result[k.name] = []summaryV5Item{{ID: rows[0].ID, End: rows[len(rows)-1].ID, Title: "详细主题", Text: "**事实**\n\n- 具体例子"}}
	}
	raw, e := json.Marshal(result)
	return string(raw), e
}
func TestSummaryV5SharedContextAndResume(t *testing.T) {
	s, p, b, d, r, lines := summaryV3Fixture(t, 2776)
	defer s.close()
	// Use the new immutable profile only for this new-generation fixture.
	if _, e := s.db.Exec("UPDATE summary_inputs SET instruction=? WHERE template='general'", summaryV5Prefix+summaryV2Themes["general"]+"\n"+summaryV5Guides["general"]); e != nil {
		t.Fatal(e)
	}
	a := &v5FixtureAI{}
	b.ai = a
	job := getJob(t, p, d, r, "general")
	if job["summary_engine"] != float64(5) {
		t.Fatal("V5 engine not reported")
	}
	expected := float64(len(lines) * 5)
	if job["progress"].(map[string]any)["total"] != expected {
		t.Fatal("context work not counted")
	}
	if ok, e := b.aiStep(context.Background()); !ok || e != nil {
		t.Fatal(ok, e)
	}
	job = getJob(t, p, d, r, "general")
	if job["state"] != "done" || a.contexts != 1 {
		t.Fatalf("generation failed: %v context calls %d", job["state"], a.contexts)
	}
	generalResult := job["result"]
	// Selecting another template must not erase the first summary and must use
	// the same raw evidence rather than treating the first summary as input.
	p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "summary", "", "client"}, "", true, nil, 200)
	for i := 0; i < 4; i++ {
		if getJob(t, p, d, r, "client")["state"] == "done" {
			break
		}
		if ok, e := b.aiStep(context.Background()); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	if getJob(t, p, d, r, "client")["state"] != "done" || a.contexts != 1 {
		t.Fatal("template-independent evidence was not reused")
	}
	if !strings.Contains(getJob(t, p, d, r, "client")["result"].(string), "待确认 · 待补充项目附件") || !strings.Contains(generalResult.(string), "待确认 · 待补充项目附件") {
		t.Fatal("shared follow-up lost across templates")
	}
	if getJob(t, p, d, r, "general")["result"] != generalResult {
		t.Fatal("previous template changed")
	}
	// A direct lookup of a different revision must not match any neutral
	// checkpoint, even when the same utterance bytes are present.
	w := aiWork{device: d, record: r, kind: "summary", template: "client", summaryLines: lines, transcriptRevision: 3}
	span := summaryV5ContextPlan(lines)[0]
	steps, e := s.summaryCheckpoints(d, r, "client")
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = steps.match(summaryV5ContextPhase(span), span, "chat", summaryV5ContextInstruction(w.transcriptRevision), summaryV5Input(lines, span, nil)); e == nil {
		t.Fatal("different revision reused checkpoint")
	}
	t.Logf("2776 rows: %d template requests across two summaries, 1 shared context request", a.calls)
	// One module fails. The same job recovers automatically without a
	// manual retry or repeating completed modules.
	a.failFirst = true
	p.request("POST", "/v1/admin/records/processing", processingRequest{d, r, "summary", "", "interview"}, "", true, nil, 200)
	for i := 0; i < 4; i++ {
		state := getJob(t, p, d, r, "interview")["state"]
		if state == "done" {
			break
		}
		if ok, e := b.aiStep(context.Background()); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	job = getJob(t, p, d, r, "interview")
	if job["state"] != "done" || a.contexts != 1 {
		t.Fatalf("automatic recovery failed: %v", job)
	}
	steps, e = s.summaryCheckpoints(d, r, "interview")
	if e != nil {
		t.Fatal(e)
	}
	rescued := 0
	for k := range steps {
		if strings.HasPrefix(k.phase, "summary-v5-r2-8-") {
			rescued++
		} else if strings.HasPrefix(k.phase, "summary-v5-r2-") && !strings.Contains(k.phase, "-route-") {
			t.Fatal("completed module was regenerated", k.phase)
		}
	}
	if rescued == 0 {
		t.Fatal("no durable recovery checkpoint")
	}

}

func TestSummaryV5LongQuoteBudgetAndChapterMerge(t *testing.T) {
	lines := make([]summaryLine, 250)
	var candidates []summaryV5Item
	for i := range lines {
		sec := float64(i * 25)
		lines[i] = summaryLine{ID: i + 1, Speaker: "甲", Text: fmt.Sprintf("这是值得保留的具体观点第%03d条，只有不断实践才能获得真实经验。", i), Start: &sec}
		candidates = append(candidates, summaryV5Item{ID: i + 1, End: i + 1, Text: lines[i].Text})
	}
	selected := summaryV5QuoteSelection(lines, candidates)
	if len(selected) > 24 || len(selected) < 10 || selected[0].ID > 50 || selected[len(selected)-1].ID < 200 {
		t.Fatalf("quote editorial coverage: %d", len(selected))
	}
	var items [4][]summaryV5Item
	items[1] = []summaryV5Item{{ID: 1, End: 3, Title: "同一主题", Text: "第一部分细节。"}, {ID: 4, End: 7, Title: "同一主题", Text: "第二部分细节。"}}
	result := renderSummaryV5(lines, items)
	if strings.Count(result, "同一主题") != 1 || !strings.Contains(result, "第一部分细节。\n\n第二部分细节。") {
		t.Fatal("chapter merging lost details")
	}
}
