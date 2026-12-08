package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Keep the original batch boundaries, input hash and canonical string-array
// checkpoint format. Upgrades must not invalidate already paid-for results.
const timedProofreadPrompt = "逐条校对 JSON 字符串数组。仅输出 JSON 字符串数组，数量、顺序完全一致；禁止合并、删除、扩写或补写。"
const indexedProofreadPrompt = "逐段校对 JSON 数组中的 text，只改正错别字和标点，保留原意和所有有意义的内容；每个 id 必须原样保留。仅输出形如 [{\"id\":1,\"text\":\"校对文字\"}] 的 JSON 数组，数量、id、顺序完全一致，不合并、不删减、不扩写、不输出解释。"
const timedProofreadPhase = "timed-proofread"
const proofreadOutputCap = 48000
const proofreadFormatAttempts = 2

type numberedProofreadLine struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}
type proofreadSpan struct{ start, end int }

func timedProofreadSpans(parts []pwaTranscriptSegment) []proofreadSpan {
	var spans []proofreadSpan
	for i := 0; i < len(parts); {
		end, size := i, 0
		for end < len(parts) && end-i < 32 && (size+len(parts[end].Text) <= 6000 || end == i) {
			size += len(parts[end].Text)
			end++
		}
		spans = append(spans, proofreadSpan{i, end})
		i = end
	}
	return spans
}

func (p proofreadSpan) strings(parts []pwaTranscriptSegment) []string {
	lines := make([]string, p.end-p.start)
	for n := range lines {
		lines[n] = parts[p.start+n].Text
	}
	return lines
}
func (p proofreadSpan) key(parts []pwaTranscriptSegment, root bool) (phase, sha string) {
	phase = timedProofreadPhase
	if !root {
		phase = "timed-proofread-part-" + strconv.Itoa(p.end-p.start)
	}
	raw, _ := json.Marshal(p.strings(parts))
	return phase, hashHex([]byte(timedProofreadPrompt + "\x00" + string(raw)))
}
func (p proofreadSpan) splitPhase() string {
	return "timed-proofread-split-" + strconv.Itoa(p.end-p.start)
}

func trimProofreadJSON(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "\x60\x60\x60json")
	v = strings.TrimPrefix(v, "\x60\x60\x60")
	v = strings.TrimSuffix(v, "\x60\x60\x60")
	return strings.TrimSpace(v)
}
func validProofreadOutput(v string) bool {
	return utf8.ValidString(v) && len(v) <= proofreadOutputCap && strings.TrimSpace(v) != ""
}
func decodeProofreadCheckpoint(raw string, n int) ([]string, bool) {
	var lines []string
	if !validProofreadOutput(raw) || json.Unmarshal([]byte(trimProofreadJSON(raw)), &lines) != nil || len(lines) != n || n == 0 {
		return nil, false
	}
	for i, v := range lines {
		lines[i] = strings.TrimSpace(v)
		if lines[i] == "" {
			return nil, false
		}
	}
	return lines, true
}
func decodeIndexedProofread(raw string, p proofreadSpan) ([]string, bool) {
	var rows []numberedProofreadLine
	if !validProofreadOutput(raw) || json.Unmarshal([]byte(trimProofreadJSON(raw)), &rows) != nil || len(rows) != p.end-p.start {
		return nil, false
	}
	lines := make([]string, len(rows))
	for i, row := range rows {
		if row.ID != p.start+i+1 || strings.TrimSpace(row.Text) == "" {
			return nil, false
		}
		lines[i] = strings.TrimSpace(row.Text)
	}
	return lines, true
}

// Only proofreading requests get optimized model parameters; summary/title
// and the two speech recognition paths retain their existing behavior.
type proofreadInstructionAI struct{ instructionAI }

func (a proofreadInstructionAI) chatInstruction(ctx context.Context, instruction, source string) (string, error) {
	if p, ok := a.instructionAI.(interface {
		chatProofread(context.Context, string, string) (string, error)
	}); ok {
		return p.chatProofread(ctx, instruction, source)
	}
	return a.instructionAI.chatInstruction(ctx, instruction, source)
}
func proofreadFormatError(e error) bool {
	var pe *providerError
	if !errors.As(e, &pe) {
		return false
	}
	switch pe.code {
	case "ai_incomplete_response_check_model_context", "ai_response_invalid", "ai_text_output_empty_or_too_large", "ai_proofread_output_invalid":
		return true
	}
	return false
}

func (b *stageB) activeProofread(w aiWork) error {
	var n int
	e := b.s.db.QueryRow(`SELECT count(*) FROM ai_jobs j JOIN record_library l USING(device_id,record_id)
	WHERE j.device_id=? AND j.record_id=? AND j.kind='proofread' AND j.template='' AND j.state='running' AND l.cloud_deleted=0`, w.device, w.record).Scan(&n)
	if e != nil {
		return e
	}
	if n != 1 {
		return &providerError{"recording_deleted_or_job_changed", true}
	}
	return nil
}

// The caller holds no lock while requesting the provider. A mismatched model
// or input hash is NOT safe to discard; only a malformed matching checkpoint
// (including the known legacy bug) can be removed.
func (b *stageB) readProofreadStep(w aiWork, phase string, start int, sha string, valid func(string) bool) (string, bool, error) {
	s := b.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := b.activeProofread(w); e != nil {
		return "", false, e
	}
	var prior, model, result string
	e := s.db.QueryRow(`SELECT input_sha,model,result FROM ai_text_steps
	WHERE device_id=? AND record_id=? AND kind='proofread' AND template='' AND phase=? AND ordinal=?`, w.device, w.record, phase, start).Scan(&prior, &model, &result)
	if errors.Is(e, sql.ErrNoRows) {
		return "", false, nil
	}
	if e != nil {
		return "", false, e
	}
	if prior != sha || model != b.chatModel {
		return "", false, &providerError{"ai_text_plan_or_model_changed", true}
	}
	if valid(result) {
		return result, true, nil
	}
	_, e = s.db.Exec(`DELETE FROM ai_text_steps WHERE device_id=? AND record_id=? AND kind='proofread'
	AND template='' AND phase=? AND ordinal=? AND input_sha=? AND model=?`, w.device, w.record, phase, start, sha, model)
	return "", false, e
}

func (b *stageB) saveProofreadStep(w aiWork, phase string, start int, sha, result string, completed bool) error {
	s := b.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := b.activeProofread(w); e != nil {
		return e
	}
	if e := s.dbWriteBudget(); e != nil {
		if isDiskPressure(e) {
			return &providerError{"ai_temporary_storage_pressure", false}
		}
		return e
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`INSERT INTO ai_text_steps(device_id,record_id,kind,template,phase,ordinal,input_sha,model,result)
	VALUES(?,?,'proofread','',?,?,?,?,?)`, w.device, w.record, phase, start, sha, b.chatModel, result); e != nil {
		return e
	}
	if completed {
		// attempts counts consecutive unsuccessful worker entries since genuine
		// progress. Cached reads never reset the counter; new validated work does.
		if _, e = tx.Exec(`UPDATE ai_jobs SET attempts=1,error='',next_at=0,updated_at=?
		WHERE device_id=? AND record_id=? AND kind='proofread' AND template='' AND state='running'`, time.Now().Unix(), w.device, w.record); e != nil {
			return e
		}
	}
	return tx.Commit()
}

func (b *stageB) proofreadSpan(ctx context.Context, w aiWork, ai instructionAI, parts []pwaTranscriptSegment, p proofreadSpan, root bool) ([]string, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	phase, sha := p.key(parts, root)
	n := p.end - p.start
	var lines []string
	_, found, e := b.readProofreadStep(w, phase, p.start, sha, func(v string) bool {
		var ok bool
		lines, ok = decodeProofreadCheckpoint(v, n)
		return ok
	})
	if e != nil {
		return nil, e
	}
	if found {
		return lines, nil
	}
	// A durable split marker prevents sending the failed larger request again
	// after a crash or temporary provider error in either child.
	_, split, e := b.readProofreadStep(w, p.splitPhase(), p.start, sha, func(v string) bool { return v == "split" && n > 1 })
	if e != nil {
		return nil, e
	}
	if !split {
		rows := make([]numberedProofreadLine, n)
		for i := range rows {
			rows[i] = numberedProofreadLine{p.start + i + 1, parts[p.start+i].Text}
		}
		raw, _ := json.Marshal(rows)
		for attempt := 0; attempt < proofreadFormatAttempts; attempt++ {
			if e := ctx.Err(); e != nil {
				return nil, e
			}
			// Check the job immediately before every provider call (including
			// format retries) to avoid new calls for a deleted recording.
			b.s.mu.Lock()
			e := b.activeProofread(w)
			b.s.mu.Unlock()
			if e != nil {
				return nil, e
			}
			v, e := ai.chatInstruction(ctx, indexedProofreadPrompt, string(raw))
			if e != nil && !proofreadFormatError(e) {
				return nil, e
			}
			if e == nil {
				if corrected, ok := decodeIndexedProofread(v, p); ok {
					saved, _ := json.Marshal(corrected)
					if _, ok = decodeProofreadCheckpoint(string(saved), n); ok {
						if e = b.saveProofreadStep(w, phase, p.start, sha, string(saved), true); e != nil {
							return nil, e
						}
						return corrected, nil
					}
				}
			}
		}
		if n == 1 {
			return nil, &providerError{"ai_proofread_output_invalid", false}
		}
		if e = b.saveProofreadStep(w, p.splitPhase(), p.start, sha, "split", false); e != nil {
			return nil, e
		}
	}
	mid := p.start + n/2
	left, e := b.proofreadSpan(ctx, w, ai, parts, proofreadSpan{p.start, mid}, false)
	if e != nil {
		return nil, e
	}
	right, e := b.proofreadSpan(ctx, w, ai, parts, proofreadSpan{mid, p.end}, false)
	if e != nil {
		return nil, e
	}
	// Child checkpoints are already durable. Do not duplicate their output
	// into parent rows; reconstruction visits the same deterministic tree.
	return append(left, right...), nil
}

func (b *stageB) proofreadTimed(ctx context.Context, w aiWork, parts []pwaTranscriptSegment) (string, []pwaTranscriptSegment, error) {
	ai, ok := b.ai.(instructionAI)
	if !ok {
		return "", nil, errors.New("timed proofreading unavailable")
	}
	if len(parts) == 0 {
		return "", nil, &providerError{"ai_text_input_invalid_or_too_large", true}
	}
	out := append([]pwaTranscriptSegment(nil), parts...)
	for _, span := range timedProofreadSpans(parts) {
		lines, e := b.proofreadSpan(ctx, w, proofreadInstructionAI{ai}, parts, span, true)
		if e != nil {
			return "", nil, e
		}
		for i, v := range lines {
			out[span.start+i].Text = v
		}
	}
	lines := make([]string, len(out))
	for i, v := range out {
		lines[i] = v.Text
	}
	return strings.Join(lines, "\n"), out, nil
}

// The untimed ASR path has no sentence identities. Preserve its previous
// lossless chunk boundaries while recovering invalid checkpoints and
// treating malformed/incomplete output as a retryable local failure.
func (b *stageB) plainProofreadStep(ctx context.Context, w aiWork, ai instructionAI, i int, input string) (string, error) {
	sha := hashHex([]byte(proofreadPrompt + "\x00" + input))
	valid := func(v string) bool { return utf8.ValidString(v) && len(v) <= 24000 && strings.TrimSpace(v) != "" }
	result, found, e := b.readProofreadStep(w, "proofread", i, sha, valid)
	if e != nil {
		return "", e
	}
	if found {
		return result, nil
	}
	for attempt := 0; attempt < proofreadFormatAttempts; attempt++ {
		if e = ctx.Err(); e != nil {
			return "", e
		}
		b.s.mu.Lock()
		e = b.activeProofread(w)
		b.s.mu.Unlock()
		if e != nil {
			return "", e
		}
		result, e = ai.chatInstruction(ctx, proofreadPrompt, input)
		if e != nil && !proofreadFormatError(e) {
			return "", e
		}
		if e == nil && valid(result) {
			if e = b.saveProofreadStep(w, "proofread", i, sha, result, true); e != nil {
				return "", e
			}
			return result, nil
		}
	}
	return "", &providerError{"ai_proofread_output_invalid", false}
}

// Count only content validated against the unchanged source and pinned model;
// split markers, corrupt legacy rows and duplicate parent/child coverage never
// contribute. This reads the same durable plan used by the worker.
type proofreadProgress struct {
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
	Unit      string `json:"unit"`
}
type proofreadStepKey struct {
	phase   string
	ordinal int
}
type proofreadSavedStep struct{ sha, model, result string }

func (s *store) proofreadProgress(device, record, model, state string) (*proofreadProgress, error) {
	var raw, source string
	e := s.db.QueryRow(`SELECT result FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr' AND template='' AND state='done'`, device, record).Scan(&source)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	e = s.db.QueryRow("SELECT segments FROM ai_timed_segments WHERE device_id=? AND record_id=? AND revision=1", device, record).Scan(&raw)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return nil, e
	}
	rows, e := s.db.Query("SELECT phase,ordinal,input_sha,model,result FROM ai_text_steps WHERE device_id=? AND record_id=? AND kind='proofread' AND template=''", device, record)
	if e != nil {
		return nil, e
	}
	steps := map[proofreadStepKey]proofreadSavedStep{}
	for rows.Next() {
		var k proofreadStepKey
		var v proofreadSavedStep
		if e = rows.Scan(&k.phase, &k.ordinal, &v.sha, &v.model, &v.result); e != nil {
			break
		}
		steps[k] = v
	}
	if e == nil {
		e = rows.Err()
	}
	rows.Close()
	if e != nil {
		return nil, e
	}
	match := func(phase string, ordinal int, sha string) (string, bool) {
		v, ok := steps[proofreadStepKey{phase, ordinal}]
		return v.result, ok && v.sha == sha && v.model == model
	}
	if raw != "" {
		var parts []pwaTranscriptSegment
		if e = json.Unmarshal([]byte(raw), &parts); e != nil {
			return nil, fmt.Errorf("invalid original timed transcript")
		}
		p := &proofreadProgress{Total: len(parts), Unit: "segments"}
		if state == "done" {
			p.Completed = p.Total
			return p, nil
		}
		var count func(proofreadSpan, bool) int
		count = func(span proofreadSpan, root bool) int {
			phase, sha := span.key(parts, root)
			n := span.end - span.start
			if v, ok := match(phase, span.start, sha); ok {
				if _, ok = decodeProofreadCheckpoint(v, n); ok {
					return n
				}
			}
			if v, ok := match(span.splitPhase(), span.start, sha); ok && v == "split" && n > 1 {
				mid := span.start + n/2
				return count(proofreadSpan{span.start, mid}, false) + count(proofreadSpan{mid, span.end}, false)
			}
			return 0
		}
		for _, span := range timedProofreadSpans(parts) {
			p.Completed += count(span, true)
		}
		return p, nil
	}
	p := &proofreadProgress{Unit: "batches"}
	for i, v := range splitText(source, textChunkBytes) {
		if strings.TrimSpace(v) == "" {
			continue
		}
		p.Total++
		if state == "done" {
			p.Completed++
			continue
		}
		if result, ok := match("proofread", i, hashHex([]byte(proofreadPrompt+"\x00"+v))); ok && utf8.ValidString(result) && len(result) <= 24000 && strings.TrimSpace(result) != "" {
			p.Completed++
		}
	}
	return p, nil
}
