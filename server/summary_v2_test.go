package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func decodeSummaryTestInput(source string) ([]summaryLine, error) {
	var p struct {
		Speakers []string             `json:"speakers"`
		Rows     [][3]json.RawMessage `json:"rows"`
	}
	if e := json.Unmarshal([]byte(source), &p); e != nil {
		return nil, e
	}
	var out []summaryLine
	for _, r := range p.Rows {
		var v summaryLine
		var speaker int
		if json.Unmarshal(r[0], &v.ID) != nil || json.Unmarshal(r[1], &speaker) != nil || speaker < 0 || speaker >= len(p.Speakers) || json.Unmarshal(r[2], &v.Text) != nil {
			return nil, fmt.Errorf("invalid compact row")
		}
		v.Speaker = p.Speakers[speaker]
		out = append(out, v)
	}
	return out, nil
}

func TestSummaryV2FullCoverageAndEvidence(t *testing.T) {
	lines := make([]summaryLine, 2776)
	for i := range lines {
		seconds := float64(i) * 2.3
		lines[i] = summaryLine{ID: i + 1, Speaker: fmt.Sprintf("说话人 %d", i%3+1), Text: fmt.Sprintf("原文第%d段：描述真实事件和观点。", i+1), Start: &seconds}
	}
	plan := summaryV2Plan(lines)
	coverage := [4]int{}
	for _, p := range plan {
		if p.span.start != coverage[p.module] || len(summaryInputJSON(lines, p.span)) > 165000 {
			t.Fatal("source gap or oversized payload")
		}
		coverage[p.module] = p.span.end
	}
	for _, n := range coverage {
		if n != len(lines) {
			t.Fatal("module lost original input")
		}
	}
	// The real long recording has 2776 segments and roughly 29k Chinese
	// characters; the compact speaker dictionary keeps the full overview viable.
	short := make([]summaryLine, len(lines))
	for i, v := range lines {
		short[i] = v
		short[i].Text = fmt.Sprintf("访问第%04d段内容。", i)
	}
	full := summaryV2Plan(short)[0]
	if full.module != 0 || full.span.end != len(short) {
		t.Fatal("full interview overview was unnecessarily split")
	}
	decoded, e := decodeSummaryTestInput(summaryInputJSON(short, full.span))
	if e != nil || len(decoded) != len(short) {
		t.Fatal("compact input lost source")
	}
	for i, v := range decoded {
		if v.ID != short[i].ID || v.Speaker != short[i].Speaker || v.Text != short[i].Text {
			t.Fatal("compact source changed")
		}
	}
	span := summarySpan{0, 2}
	if _, ok := decodeSummaryItems(`[{"id":1,"title":"","text":"虚构的原文"}]`, lines, span, 2); ok {
		t.Fatal("invented quotation accepted")
	}
	if _, ok := decodeSummaryItems(`[{"id":3,"title":"主题","text":"越界"}]`, lines, span, 1); ok {
		t.Fatal("invalid source reference accepted")
	}
	if _, ok := decodeSummaryItems("[]", lines, span, 1); ok {
		t.Fatal("empty chapters accepted")
	}
	if _, ok := decodeSummaryItems("[]", lines, span, 3); !ok {
		t.Fatal("valid no-task result rejected")
	}
	item := summaryItem{ID: 2, Title: "主题", Text: lines[1].Text}
	result := renderSummaryV2(lines, [4][]summaryItem{{item}, {item}, {item}, {item, item}})
	if !strings.Contains(result, "[音频 00:00:02]") || strings.Count(result, "- "+item.Text) != 1 {
		t.Fatal("timestamp or dedup failed")
	}
	if len(summaryV2Themes) != len(builtinTemplateIDs) {
		t.Fatal("missing scene profile")
	}
	seen := map[string]bool{}
	for _, id := range builtinTemplateIDs {
		p := summaryV2Themes[id]
		if len(p) < 100 || seen[p] {
			t.Fatal("missing distinct profile", id)
		}
		seen[p] = true
	}
}
