package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

const summaryV3Prefix = "SOGOU_SUMMARY_V3\n"
const summaryV3Rules = "原文一次阅读，多维整理。"
const summaryParallelism = 4
const summaryShortBytes = 24000
const summaryChunkBytes = 36000
const summaryFullBytes = 165000

type summaryV3Task struct {
	span summarySpan
	mask int
}
type summaryV3Result map[string][]summaryItem
type summaryCoverage struct {
	items   [4][]summaryItem
	covered [4][]bool
}

func newSummaryCoverage(n int) summaryCoverage {
	var c summaryCoverage
	for i := range c.covered {
		c.covered[i] = make([]bool, n)
	}
	return c
}
func summaryHasSourceEngine(profile string) bool {
	return strings.HasPrefix(profile, summaryV2Prefix) || strings.HasPrefix(profile, summaryV3Prefix) || strings.HasPrefix(profile, summaryV4Prefix) || strings.HasPrefix(profile, summaryV5Prefix)
}
func summaryProfile(profile string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(profile, summaryV2Prefix), summaryV3Prefix), summaryV4Prefix), summaryV5Prefix)
}
func summaryV3Instruction(profile string, mask int) string {
	var p strings.Builder
	p.WriteString(summaryV3Rules)
	p.WriteString(strings.ReplaceAll(summaryV2Rules, "仅返回 JSON 数组，每个对象为", "每个条目的格式为"))
	p.WriteString("\n场景规则：" + summaryProfile(profile) + "\n仅返回一个JSON对象，必须包含下列指定的键，每个键的值是条目数组，禁止其他键；无金句或待办时返回空数组，不要省略键。")
	for m, v := range summaryV2Modules {
		if mask&(1<<m) != 0 {
			p.WriteString("\n" + v.name + ":" + v.prompt)
		}
	}
	return p.String()
}
func summaryV3Phase(p summaryV3Task) string {
	return fmt.Sprintf("summary-v3-%d-%d", p.mask, p.span.end-p.span.start)
}

// Save independently valid modules from a complete JSON response. An
// invalid quote must not force the provider to regenerate valid chapters.
func decodeSummaryV3Partial(raw string, lines []summaryLine, p summaryV3Task) (summaryV3Result, int) {
	var result map[string]json.RawMessage
	if len(raw) > 256<<10 || json.Unmarshal([]byte(trimProofreadJSON(raw)), &result) != nil || result == nil {
		return nil, 0
	}
	out := summaryV3Result{}
	mask := 0
	known := 0
	for m, v := range summaryV2Modules {
		if p.mask&(1<<m) == 0 {
			continue
		}
		value, ok := result[v.name]
		if !ok {
			continue
		}
		known++
		items, ok := decodeSummaryItems(string(value), lines, p.span, m)
		if ok {
			out[v.name] = items
			mask |= 1 << m
		}
	}
	if known != len(result) {
		return nil, 0
	}
	return out, mask
}
func decodeSummaryV3(raw string, lines []summaryLine, p summaryV3Task) (summaryV3Result, bool) {
	out, mask := decodeSummaryV3Partial(raw, lines, p)
	return out, mask == p.mask
}
func (c *summaryCoverage) add(p summaryV3Task, v summaryV3Result) {
	for m, k := range summaryV2Modules {
		if p.mask&(1<<m) == 0 {
			continue
		}
		c.items[m] = append(c.items[m], v[k.name]...)
		for i := p.span.start; i < p.span.end; i++ {
			c.covered[m][i] = true
		}
	}
}
func (c summaryCoverage) count() int {
	n := 0
	for _, set := range c.covered {
		for _, v := range set {
			if v {
				n++
			}
		}
	}
	return n
}
func (c summaryCoverage) missing(i int) int {
	mask := 0
	for m, set := range c.covered {
		if !set[i] {
			mask |= 1 << m
		}
	}
	return mask
}

type summaryV3CheckpointMap map[proofreadStepKey]proofreadSavedStep

func (s *store) summaryCheckpoints(d, r, t string) (summaryV3CheckpointMap, error) {
	rows, e := s.db.Query("SELECT phase,ordinal,input_sha,model,result FROM ai_text_steps WHERE device_id=? AND record_id=? AND kind='summary' AND template=? AND (phase LIKE 'summary-v2-%' OR phase LIKE 'summary-v3-%' OR phase LIKE 'summary-v4-%' OR phase LIKE 'summary-v5-%')", d, r, t)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	steps := summaryV3CheckpointMap{}
	for rows.Next() {
		var k proofreadStepKey
		var v proofreadSavedStep
		if e = rows.Scan(&k.phase, &k.ordinal, &v.sha, &v.model, &v.result); e != nil {
			return nil, e
		}
		steps[k] = v
	}
	return steps, rows.Err()
}
func (steps summaryV3CheckpointMap) match(phase string, span summarySpan, model, prompt, input string) (string, bool, error) {
	v, ok := steps[proofreadStepKey{phase, span.start}]
	if !ok {
		return "", false, nil
	}
	if v.model != model || v.sha != hashHex([]byte(prompt+"\x00"+input)) {
		return "", false, &providerError{"ai_text_plan_or_model_changed", true}
	}
	return v.result, true, nil
}

// Existing V2 work never changes while V3 runs. This makes the new plan
// deterministic across retries/restarts without changing old prompt hashes.
func summaryV2Coverage(lines []summaryLine, profile, model string, steps summaryV3CheckpointMap) (summaryCoverage, error) {
	c := newSummaryCoverage(len(lines))
	if !strings.HasPrefix(profile, summaryV2Prefix) {
		return c, nil
	}
	var walk func(int, summarySpan) error
	walk = func(m int, p summarySpan) error {
		phase, prompt, input := summaryPhase(m, p), summaryInstruction(profile, m), summaryInputJSON(lines, p)
		if raw, ok, e := steps.match(phase, p, model, prompt, input); e != nil {
			return e
		} else if ok {
			items, valid := decodeSummaryItems(raw, lines, p, m)
			if !valid {
				return &providerError{"ai_summary_checkpoint_invalid", true}
			}
			c.add(summaryV3Task{p, 1 << m}, summaryV3Result{summaryV2Modules[m].name: items})
			return nil
		}
		if raw, ok, e := steps.match(phase+"-split", p, model, prompt, input); e != nil {
			return e
		} else if ok {
			if raw != "split" || p.end-p.start < 2 {
				return &providerError{"ai_summary_checkpoint_invalid", true}
			}
			mid := p.start + (p.end-p.start)/2
			if e = walk(m, summarySpan{p.start, mid}); e != nil {
				return e
			}
			return walk(m, summarySpan{mid, p.end})
		}
		return nil
	}
	for _, p := range summaryV2Plan(lines) {
		if e := walk(p.module, p.span); e != nil {
			return c, e
		}
	}
	return c, nil
}

// Short content: one request. Long content: at most one full overview
// plus one combined extraction per ~36KiB. No word or row is discarded.
// Existing V2 coverage is reused, including partial quote/todo batches.
func summaryV3Plan(lines []summaryLine, c summaryCoverage) []summaryV3Task {
	n := len(lines)
	if n == 0 {
		return nil
	}
	full := summarySpan{0, n}
	size := len(summaryInputJSON(lines, full))
	same := c.missing(0)
	uniform := true
	for i := 1; i < n; i++ {
		if c.missing(i) != same {
			uniform = false
			break
		}
	}
	if uniform && size <= summaryShortBytes {
		if same == 0 {
			return nil
		}
		return []summaryV3Task{{full, same}}
	}
	var plan []summaryV3Task
	overview := size <= summaryFullBytes
	for i := 0; i < n && overview; i++ {
		if c.covered[0][i] {
			overview = false
		}
	}
	if overview {
		plan = append(plan, summaryV3Task{full, 1})
	}
	maskAt := func(i int) int {
		v := c.missing(i)
		if overview {
			v &^= 1
		}
		return v
	}
	for start := 0; start < n; {
		mask := maskAt(start)
		if mask == 0 {
			start++
			continue
		}
		end := start + 1
		// Binary-searching is unnecessary: first group adjacent uncovered rows
		// with the same requested modules, then find the largest bounded span.
		for end < n && maskAt(end) == mask {
			end++
		}
		for start < end {
			lo, hi := start+1, end
			for lo < hi {
				mid := lo + (hi-lo+1)/2
				if len(summaryInputJSON(lines, summarySpan{start, mid})) <= summaryChunkBytes {
					lo = mid
				} else {
					hi = mid - 1
				}
			}
			plan = append(plan, summaryV3Task{summarySpan{start, lo}, mask})
			start = lo
		}
	}
	return plan
}
func summaryV3Saved(lines []summaryLine, profile, model string, steps summaryV3CheckpointMap, p summaryV3Task, c *summaryCoverage) error {
	phase, prompt, input := summaryV3Phase(p), summaryV3Instruction(profile, p.mask), summaryInputJSON(lines, p.span)
	if raw, ok, e := steps.match(phase, p.span, model, prompt, input); e != nil {
		return e
	} else if ok {
		v, mask := decodeSummaryV3Partial(raw, lines, p)
		if mask == 0 {
			return &providerError{"ai_summary_checkpoint_invalid", true}
		}
		c.add(summaryV3Task{p.span, mask}, v)
		if mask != p.mask {
			return summaryV3Saved(lines, profile, model, steps, summaryV3Task{p.span, p.mask &^ mask}, c)
		}
		return nil
	}
	if raw, ok, e := steps.match(phase+"-split", p.span, model, prompt, input); e != nil {
		return e
	} else if ok {
		if raw != "split" || p.span.end-p.span.start < 2 {
			return &providerError{"ai_summary_checkpoint_invalid", true}
		}
		mid := p.span.start + (p.span.end-p.span.start)/2
		if e = summaryV3Saved(lines, profile, model, steps, summaryV3Task{summarySpan{p.span.start, mid}, p.mask}, c); e != nil {
			return e
		}
		return summaryV3Saved(lines, profile, model, steps, summaryV3Task{summarySpan{mid, p.span.end}, p.mask}, c)
	}
	return nil
}

type summaryV3Validated struct {
	ai       instructionAI
	validate func(string) (string, bool)
}

func (a summaryV3Validated) chatInstruction(ctx context.Context, prompt, input string) (string, error) {
	var raw string
	var e error
	if ai, ok := a.ai.(interface {
		chatSummary(context.Context, string, string) (string, error)
	}); ok {
		raw, e = ai.chatSummary(ctx, prompt, input)
	} else {
		raw, e = a.ai.chatInstruction(ctx, prompt, input)
	}
	if e == nil {
		var ok bool
		raw, ok = a.validate(raw)
		if !ok {
			e = &providerError{"ai_summary_output_invalid", true}
		}
	}
	return raw, e
}
func (b *stageB) summaryV3Span(ctx context.Context, w aiWork, ai instructionAI, steps summaryV3CheckpointMap, p summaryV3Task) (summaryCoverage, error) {
	lines := w.summaryLines
	// Workers return only items, not shared mutable coverage.
	c := newSummaryCoverage(len(lines))
	phase, prompt, input := summaryV3Phase(p), summaryV3Instruction(w.instruction, p.mask), summaryInputJSON(lines, p.span)
	if raw, ok, e := steps.match(phase, p.span, b.chatModel, prompt, input); e != nil {
		return c, e
	} else if ok {
		v, mask := decodeSummaryV3Partial(raw, lines, p)
		if mask == 0 {
			return c, &providerError{"ai_summary_checkpoint_invalid", true}
		}
		c.add(summaryV3Task{p.span, mask}, v)
		if mask != p.mask {
			other, e := b.summaryV3Span(ctx, w, ai, steps, summaryV3Task{p.span, p.mask &^ mask})
			if e != nil {
				return c, e
			}
			c.merge(other)
		}
		return c, nil
	}
	split, has, e := steps.match(phase+"-split", p.span, b.chatModel, prompt, input)
	if e != nil {
		return c, e
	}
	if has && split != "split" {
		return c, &providerError{"ai_summary_checkpoint_invalid", true}
	}
	if !has {
		raw, e := b.textStep(ctx, w, summaryV3Validated{ai, func(v string) (string, bool) {
			valid, mask := decodeSummaryV3Partial(v, lines, p)
			if mask == 0 {
				return "", false
			}
			encoded, e := json.Marshal(valid)
			return string(encoded), e == nil
		}}, phase, p.span.start, prompt, input, 256<<10)
		if e == nil {
			v, mask := decodeSummaryV3Partial(raw, lines, p)
			if mask == 0 {
				return c, &providerError{"ai_summary_checkpoint_invalid", true}
			}
			c.add(summaryV3Task{p.span, mask}, v)
			if mask != p.mask {
				return c, &providerError{"ai_summary_output_invalid", false}
			}
			return c, nil
		}
		var timeout *providerResponseTimeout
		if ctx.Err() != nil || p.span.end-p.span.start < 2 || (!summarySplittable(e) && !errors.As(e, &timeout)) {
			return c, e
		}
		if _, err := b.textStep(ctx, w, summarySplitAI{}, phase+"-split", p.span.start, prompt, input, 16); err != nil {
			return c, err
		}
		// Timeout/network backoff remains bounded at the job level.
		if errors.As(e, &timeout) {
			return c, e
		}
		// Split on malformed/oversized output, but defer children to the
		// scheduler. A bad provider must not trigger an unbounded call storm.
		return c, &providerError{"ai_summary_output_invalid", false}
	}
	if p.span.end-p.span.start < 2 {
		return c, &providerError{"ai_summary_checkpoint_invalid", true}
	}
	mid := p.span.start + (p.span.end-p.span.start)/2
	for _, span := range []summarySpan{{p.span.start, mid}, {mid, p.span.end}} {
		child, e := b.summaryV3Span(ctx, w, ai, steps, summaryV3Task{span, p.mask})
		if e != nil {
			return c, e
		}
		c.merge(child)
	}
	return c, nil
}
func (c *summaryCoverage) merge(other summaryCoverage) {
	for m, list := range other.items {
		c.items[m] = append(c.items[m], list...)
		for i, v := range other.covered[m] {
			if v {
				c.covered[m][i] = true
			}
		}
	}
}
func summaryErrorPriority(e error) int {
	if e == nil {
		return 0
	}
	var p *providerError
	if errors.As(e, &p) {
		if p.code == "ai_insufficient_balance" || p.code == "ai_key_or_permission_invalid" {
			return 4
		}
		if p.code == "ai_rate_limited" {
			return 3
		}
		if p.permanent {
			return 2
		}
	}
	return 1
}
func (b *stageB) processSummaryV3(ctx context.Context, w aiWork, ai instructionAI) (string, error) {
	lines := w.summaryLines
	if len(lines) == 0 {
		return "", &providerError{"ai_text_input_invalid_or_too_large", true}
	}
	b.s.mu.Lock()
	steps, e := b.s.summaryCheckpoints(w.device, w.record, w.template)
	b.s.mu.Unlock()
	if e != nil {
		return "", e
	}
	c, e := summaryV2Coverage(lines, w.instruction, b.chatModel, steps)
	if e != nil {
		return "", e
	}
	plan := summaryV3Plan(lines, c)
	// A bounded batch is submitted in parallel; if any task fails, no further
	// batch is launched. In-flight successes are persisted individually.
	// Consecutive failed attempts reduce pressure on a constrained provider.
	parallelism := max(1, summaryParallelism-w.attempts)
	for i := 0; i < len(plan); i += parallelism {
		end := min(i+parallelism, len(plan))
		var wg sync.WaitGroup
		results := make([]summaryCoverage, end-i)
		errs := make([]error, end-i)
		for j := i; j < end; j++ {
			j := j
			wg.Add(1)
			go func() { defer wg.Done(); results[j-i], errs[j-i] = b.summaryV3Span(ctx, w, ai, steps, plan[j]) }()
		}
		wg.Wait()
		var failed error
		for j, v := range results {
			if errs[j] == nil {
				c.merge(v)
			} else if summaryErrorPriority(errs[j]) > summaryErrorPriority(failed) {
				failed = errs[j]
			} else if summaryErrorPriority(errs[j]) == 3 && summaryErrorPriority(failed) == 3 {
				var next, prior *providerRetryAfter
				if errors.As(errs[j], &next) && (!errors.As(failed, &prior) || next.until > prior.until) {
					failed = errs[j]
				}
			}
		}
		if failed != nil {
			return "", failed
		}
	}
	if c.count() != len(lines)*4 {
		return "", &providerError{"ai_summary_checkpoint_invalid", true}
	}
	result := renderSummaryV2(lines, c.items)
	if len(result) > maxTextResultBytes {
		return "", &providerError{"ai_text_result_too_large", true}
	}
	return result, nil
}
func (s *store) summaryV3Progress(device, record, template, model, state string, in summaryInput) (*proofreadProgress, error) {
	v, e := transcriptAt(s.db, device, record, in.TranscriptRevision)
	if e != nil {
		return nil, e
	}
	lines, e := summaryLines(s.db, device, record, in.TranscriptRevision, v.Text)
	if e != nil {
		return nil, e
	}
	steps, e := s.summaryCheckpoints(device, record, template)
	if e != nil {
		return nil, e
	}
	c, e := summaryV4Coverage(lines, in.Instruction, model, steps)
	if e != nil {
		return nil, e
	}
	return &proofreadProgress{Total: len(lines) * 4, Completed: c.count(), Unit: "summary_segments"}, nil
}
