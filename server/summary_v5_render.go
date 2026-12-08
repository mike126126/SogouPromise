package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Only the service creates top-level section headings and audio links.
// Preserve useful Markdown paragraphs and lists, while preventing provider
// text from creating new sections, fake source links, or raw HTML.
func summaryV5Markdown(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\r", "\n")
	v = strings.NewReplacer("[音频 ", "［音频 ", "<", "＜", ">", "＞", "](", "］(", "![", "！［").Replace(v)
	rows := strings.Split(v, "\n")
	for i, row := range rows {
		trim := strings.TrimSpace(row)
		if strings.HasPrefix(trim, "#") {
			rows[i] = "### " + strings.TrimSpace(strings.TrimLeft(trim, "#"))
		}
		if strings.HasPrefix(trim, "\x60\x60\x60") || trim == "---" || trim == "===" {
			rows[i] = ""
		}
	}
	return strings.TrimSpace(strings.Join(rows, "\n"))
}
func summaryV5QuoteSelection(lines []summaryLine, list []summaryV5Item) []summaryV5Item {
	// Remove overlapping ranges and near-identical excerpts globally. Prefer
	// substantive complete passages, with representation across the recording.
	score := func(v summaryV5Item) int {
		n := utf8.RuneCountInString(summaryV5Key(v.Text))
		if n > 85 {
			return 170 - n
		}
		return n
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := score(list[i]), score(list[j])
		if a != b {
			return a > b
		}
		return list[i].ID < list[j].ID
	})
	var valid []summaryV5Item
	keys := []string{}
	for _, v := range list {
		body, ok := summaryV5QuoteText(lines, v.ID, v.End)
		if !ok || !summaryV5UsefulQuote(body) {
			continue
		}
		v.Text = body
		k := summaryV5Key(v.Text)
		duplicate := false
		for j, x := range valid {
			if v.ID <= x.End && v.End >= x.ID || k == keys[j] || strings.Contains(k, keys[j]) || strings.Contains(keys[j], k) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			valid = append(valid, v)
			keys = append(keys, k)
		}
	}
	// Adaptive editorial budget, not a required count. Prefer coverage over
	// dozens of adjacent excerpts. A short recording may have zero quotes.
	budget := min(24, max(4, len(lines)/120+4))
	if len(lines) > 1 && lines[0].Start != nil && lines[len(lines)-1].Start != nil {
		duration := *lines[len(lines)-1].Start - *lines[0].Start
		if duration > 0 {
			budget = min(24, max(4, int(duration/300)+2))
		}
	}
	if len(valid) <= budget {
		sort.SliceStable(valid, func(i, j int) bool { return valid[i].ID < valid[j].ID })
		return valid
	}
	buckets := make([][]summaryV5Item, budget)
	for _, v := range valid {
		k := min(budget-1, (v.ID-1)*budget/max(1, len(lines)))
		buckets[k] = append(buckets[k], v)
	}
	chosen := make([]summaryV5Item, 0, budget)
	for round := 0; len(chosen) < budget; round++ {
		found := false
		for _, bucket := range buckets {
			if round < len(bucket) {
				chosen = append(chosen, bucket[round])
				found = true
				if len(chosen) == budget {
					break
				}
			}
		}
		if !found {
			break
		}
	}
	sort.SliceStable(chosen, func(i, j int) bool { return chosen[i].ID < chosen[j].ID })
	return chosen
}
func renderSummaryV5(lines []summaryLine, items [4][]summaryV5Item) string {
	var out strings.Builder
	names := []string{"智能总结", "章节概要", "金句精选", "待办事项"}
	items[2] = summaryV5QuoteSelection(lines, items[2])
	// A resumed overview can contain older and newer windows. Preserve
	// chronological source order while retaining the model's order within
	// each window; never synthesize missing topics or remove distinct facts.
	sort.SliceStable(items[0], func(i, j int) bool { return items[0][i].ID < items[0][j].ID })
	// Merge adjacent chapters with the same real heading; keep their
	// non-identical details, source start and chronological order.
	sort.SliceStable(items[1], func(i, j int) bool { return items[1][i].ID < items[1][j].ID })
	merged := make([]summaryV5Item, 0, len(items[1]))
	for _, v := range items[1] {
		if len(merged) > 0 {
			prev := &merged[len(merged)-1]
			if v.ID <= prev.End+1 && summaryV5Key(prev.Title) == summaryV5Key(v.Title) {
				if summaryV5Key(prev.Text) != summaryV5Key(v.Text) {
					prev.Text += "\n\n" + v.Text
				}
				prev.End = max(prev.End, v.End)
				continue
			}
		}
		merged = append(merged, v)
	}
	items[1] = merged
	items[3] = summaryV5DedupTodos(items[3])
	for m, list := range items {
		if m > 0 {
			sort.SliceStable(list, func(i, j int) bool { return list[i].ID < list[j].ID })
		}
		fmt.Fprintf(&out, "# %s\n\n", names[m])
		seen := map[string]bool{}
		written := 0
		for _, v := range list {
			if v.ID < 1 || v.ID > len(lines) {
				continue
			}
			title := summarySingleLine(summaryV5Markdown(v.Title))
			title = strings.TrimSpace(strings.TrimLeft(title, "#"))
			switch title {
			case "智能总结", "章节概要", "金句精选", "原文金句", "待办事项":
				title += " · 内容"
			}
			body := summaryV5Markdown(v.Text)
			key := summaryV5Key(body)
			if m < 2 {
				key = summaryV5Key(title) + "\x00" + key
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			timestamp := summaryTime(lines[v.ID-1].Start)
			switch m {
			case 0:
				fmt.Fprintf(&out, "## %s\n\n%s\n\n", title, body)
			case 1:
				fmt.Fprintf(&out, "## %s%s\n\n%s\n\n", timestamp, title, body)
			case 2:
				// Preserve original words and punctuation, including line breaks.
				// Escape only marker syntax; don't use model-authored Markdown here.
				quote := strings.NewReplacer("[音频 ", "［音频 ", "<", "＜", ">", "＞", "\n", "\n> ").Replace(v.Text)
				fmt.Fprintf(&out, "> %s%s\n\n", timestamp, quote)
			case 3:
				body = summarySingleLine(body)
				if v.Status == "conditional" {
					body = "待确认 · " + body
				}
				fmt.Fprintf(&out, "- %s\n", body)
			}
			written++
		}
		if written == 0 {
			if m == 3 {
				out.WriteString("未发现明确待办事项。\n")
			} else if m == 2 {
				out.WriteString("未发现适合摘录的完整原文金句。\n")
			}
		}
		out.WriteString("\n")
	}
	return strings.TrimSpace(out.String())
}

// Only merge overlapping, near-identical tasks, not different actions or
// responsibilities in the same part of the transcript.
func summaryV5DedupTodos(list []summaryV5Item) []summaryV5Item {
	out := make([]summaryV5Item, 0, len(list))
	for _, v := range list {
		key := summaryV5Key(v.Text)
		dup := false
		for i, x := range out {
			other := summaryV5Key(x.Text)
			if key == other || (v.ID <= x.End && v.End >= x.ID && (strings.Contains(key, other) || strings.Contains(other, key))) {
				// Keep explicit conditions and richer wording rather than turning
				// a conditional agreement into an unconditional one.
				if len(key) > len(other) {
					out[i] = v
				}
				if x.Status == "conditional" || v.Status == "conditional" {
					out[i].Status = "conditional"
				}
				dup = true
				break
			}
		}
		if key != "" && !dup {
			out = append(out, v)
		}
	}
	return out
}
