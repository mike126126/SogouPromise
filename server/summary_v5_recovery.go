package main

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"strings"
	"unicode/utf8"
)

// Separate namespace: V5 checkpoints from 0.14.9 retain their original
// prompt/input hashes. The revised schema is used only for uncovered work.
func summaryV5RecoveryPhase(p summaryV3Task) string {
	return fmt.Sprintf("summary-v5-r1-%d-%d", p.mask, p.span.end-p.span.start)
}

func summaryV5RecoveryInstruction(profile string, p summaryV3Task) string {
	var b strings.Builder
	b.WriteString(summaryV5Rules + "\n场景：" + summaryProfile(profile))
	fmt.Fprintf(&b, "\n本次原文编号为 %d 至 %d（闭区间）。只处理 rows，context 仅辅助核对，绝不能引用范围外编号。严格按下列 JSON 示例结构输出；示例的文字不是录音内容，不得照抄。正文不需要 id 或 end，服务器负责记录批次来源。章节只需真实起始 id（不要本批次序号、时间戳或序号范围字符串）。标题和正文为 JSON 字符串，换行使用 JSON 转义。不要附加外部说明。", p.span.start+1, p.span.end)
	schemas := []string{}
	for m, k := range summaryV2Modules {
		if p.mask&(1<<m) == 0 {
			continue
		}
		b.WriteString("\n" + k.name + ":")
		switch m {
		case 0:
			b.WriteString("按实际主题写深入、有层次的核心总结，保留重要事实、缘由、过程、案例、结论和不同观点；可用短段、列表、加粗和子标题，不逐句罗列。按主题自然分段，每项必须有 title 和 text。")
			schemas = append(schemas, `"overview":[{"title":"实际主题","text":"针对原文的详细总结"}]`)
		case 1:
			b.WriteString("按真实话题切换划分章节，每章给出起始原文行 id、具体标题 title 和详细 text；连续同题合并，覆盖本批范围重要讨论，不把每次插话切成小节。")
			schemas = append(schemas, fmt.Sprintf(`"chapters":[{"id":%d,"title":"实际主题","text":"本章节的详细概要"}]`, p.span.start+1))
		case 2:
			b.WriteString("只挑有独立价值的真实完整原话，同一说话人的连续1—12行，用真实 id、end 表示；无合适内容返回空数组，宁缺毋滥。服务器复制原文，不改写。")
			schemas = append(schemas, fmt.Sprintf(`"quotes":[{"id":%d,"end":%d}]`, p.span.start+1, p.span.start+1))
		case 3:
			b.WriteString("只提取真实未完成且明确约定的行动或双方认可的条件性跟进；注明原文明示的责任人、时间及条件，未知不写。status 只能为 confirmed 或 conditional；无则空数组。愿景、回忆、一般建议不是待办。")
			schemas = append(schemas, fmt.Sprintf(`"todos":[{"id":%d,"end":%d,"text":"实际约定的行动","status":"confirmed"}]`, p.span.start+1, p.span.start+1))
		}
	}
	b.WriteString("\n输出结构：{" + strings.Join(schemas, ",") + "}。每个请求的键必须出现；overview、chapters 不能为空；quotes、todos 可为空。")
	return b.String()
}

// Use the actual transmitted bytes, including shared evidence, rather than
// the older byte estimate. Retry with smaller bands after consecutive errors;
// never recursively fan out to individual rows. All original rows are read.
func summaryV5RecoveryPlan(lines []summaryLine, c summaryCoverage, ev *summaryV5Evidence, attempts int) []summaryV3Task {
	n := len(lines)
	if n == 0 {
		return nil
	}
	maxRows := []int{520, 350, 240, 120}[min(3, max(0, attempts))]
	maxBytes := []int{32000, 26000, 22000, 18000}[min(3, max(0, attempts))]
	var plan []summaryV3Task
	short := len(summaryV5Input(lines, summarySpan{0, n}, ev)) <= summaryShortBytes && n <= maxRows
	maskAt := func(i, modules int) int { return c.missing(i) & modules }
	groups := []int{1, 14}
	if short {
		groups = []int{15}
	}
	for _, modules := range groups {
		for start := 0; start < n; {
			mask := maskAt(start, modules)
			if mask == 0 {
				start++
				continue
			}
			end := start + 1
			for end < n && maskAt(end, modules) == mask {
				end++
			}
			for start < end {
				lo, hi := start+1, min(start+maxRows, end)
				for lo < hi {
					mid := lo + (hi-lo+1)/2
					if len(summaryV5Input(lines, summarySpan{start, mid}, ev)) <= maxBytes {
						lo = mid
					} else {
						hi = mid - 1
					}
				}
				plan = append(plan, summaryV3Task{summarySpan{start, lo}, mask})
				start = lo
			}
		}
	}
	return plan
}

// Format-only normalization. Accept unambiguous string IDs and common field
// aliases; preserve content verbatim. Never guess missing chapter anchors,
// infer a local/global offset, or silently drop invalid substantive items.
func summaryV5RecoveryString(v map[string]json.RawMessage, keys ...string) (string, bool) {
	var out string
	found := false
	for _, k := range keys {
		raw, ok := v[k]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) != nil || strings.TrimSpace(s) == "" {
			return "", false
		}
		if found && out != s {
			return "", false
		}
		out, found = s, true
	}
	return out, found
}
func summaryV5RecoveryID(v map[string]json.RawMessage, keys ...string) (int, bool) {
	n := 0
	for _, k := range keys {
		raw, ok := v[k]
		if !ok {
			continue
		}
		id, valid := summaryV4ID(raw)
		if !valid || n != 0 && n != id {
			return 0, false
		}
		n = id
	}
	return n, n > 0
}

func decodeSummaryV5RecoveryModule(raw json.RawMessage, lines []summaryLine, p summarySpan, m int) ([]summaryV5Item, string) {
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || entries == nil {
		// A named module may be wrapped in an items object.
		var wrapper map[string]json.RawMessage
		if json.Unmarshal(raw, &wrapper) != nil || len(wrapper) != 1 || json.Unmarshal(wrapper["items"], &entries) != nil || entries == nil {
			return nil, "module_not_array"
		}
	}
	if len(entries) > 1024 || m < 2 && len(entries) == 0 {
		return nil, "module_item_count"
	}
	out := make([]summaryV5Item, 0, len(entries))
	for _, entry := range entries {
		var v map[string]json.RawMessage
		if m == 2 {
			if id, ok := summaryV4ID(entry); ok {
				out = append(out, summaryV5Item{ID: id, End: id})
				continue
			}
		}
		if json.Unmarshal(entry, &v) != nil || v == nil {
			return nil, "item_not_object"
		}
		item := summaryV5Item{}
		if m == 0 {
			// Overview items have no timestamp. The window is provenance,
			// not a fabricated model-selected quote or precise citation.
			item.ID, item.End = p.start+1, p.end
		} else {
			id, ok := summaryV5RecoveryID(v, "id", "start", "start_id")
			if !ok {
				return nil, "anchor_missing_or_invalid"
			}
			if id <= p.start || id > p.end {
				return nil, "anchor_outside_rows"
			}
			item.ID, item.End = id, id
			if end, ok := summaryV5RecoveryID(v, "end", "end_id"); ok && end >= id && end <= p.end {
				item.End = end
			} else if m != 1 && (v["end"] != nil || v["end_id"] != nil) {
				return nil, "end_invalid_or_outside_rows"
			}
			// Chapter end is optional, not used to create its audio link.
			// An invalid optional hint must not invalidate a verified start.
		}
		if m != 2 {
			var ok bool
			item.Text, ok = summaryV5RecoveryString(v, "text", "content", "summary")
			if !ok || len(item.Text) > 32000 {
				return nil, "text_missing_or_invalid"
			}
			if m < 2 {
				item.Title, ok = summaryV5RecoveryString(v, "title", "heading")
				if !ok || len(item.Title) > 600 {
					return nil, "title_missing_or_invalid"
				}
			}
			if m == 3 {
				if raw, exists := v["status"]; exists {
					if json.Unmarshal(raw, &item.Status) != nil || (item.Status != "confirmed" && item.Status != "conditional") {
						return nil, "status_invalid"
					}
				}
			}
		}
		out = append(out, item)
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, "canonical_encode"
	}
	// Reuse all strict V5 checks for canonical data, including source-backed
	// same-speaker quotes. Persist only the validated canonical structure.
	valid, ok := decodeSummaryV5Module(encoded, lines, p, m)
	if !ok {
		return nil, "source_validation_failed"
	}
	return valid, ""
}

func decodeSummaryV5Recovery(raw string, lines []summaryLine, p summaryV3Task) (summaryV5Result, int, []string) {
	var v map[string]json.RawMessage
	if len(raw) > 256<<10 || !utf8.ValidString(raw) {
		return nil, 0, []string{"response_too_large"}
	}
	clean := []byte(trimProofreadJSON(raw))
	if json.Unmarshal(clean, &v) != nil || v == nil {
		// Some compatible providers return just the array for one module.
		// Its meaning is unambiguous only if exactly one module was asked.
		var array []json.RawMessage
		if bits.OnesCount(uint(p.mask)) != 1 || json.Unmarshal(clean, &array) != nil || array == nil {
			return nil, 0, []string{"response_not_json_object"}
		}
		v = map[string]json.RawMessage{summaryV2Modules[bits.TrailingZeros(uint(p.mask))].name: clean}
	}
	out := summaryV5Result{}
	mask := 0
	var reasons []string
	for m, k := range summaryV2Modules {
		if p.mask&(1<<m) == 0 {
			continue
		}
		r, ok := v[k.name]
		if !ok {
			reasons = append(reasons, k.name+":missing")
			continue
		}
		items, reason := decodeSummaryV5RecoveryModule(r, lines, p.span, m)
		if reason != "" {
			reasons = append(reasons, k.name+":"+reason)
			continue
		}
		out[k.name] = items
		mask |= 1 << m
	}
	return out, mask, reasons
}
