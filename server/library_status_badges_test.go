package main

import "testing"

func TestLibraryProcessingBadges(t *testing.T) {
	s, p, _, _, d, r, _ := setupTextFixture(t)
	defer s.close()
	set := func(kind, template, state, result string) {
		t.Helper()
		if _, e := s.db.Exec(`INSERT INTO ai_jobs(device_id,record_id,kind,template,state,result)
		 VALUES(?,?,?,?,?,?) ON CONFLICT(device_id,record_id,kind,template)
		 DO UPDATE SET state=excluded.state,result=excluded.result`, d, r, kind, template, state, result); e != nil {
			t.Fatal(e)
		}
	}
	check := func(asr, proof, summary string, done bool) {
		t.Helper()
		verify := func(v libraryRecord) {
			t.Helper()
			if v.ASRState != asr || v.ProofState != proof || v.SummaryState != summary || v.SummaryDone != done {
				t.Fatalf("bad library states: got %q %q %q %v, want %q %q %q %v", v.ASRState, v.ProofState, v.SummaryState, v.SummaryDone, asr, proof, summary, done)
			}
		}
		verify(p.record(d, r))
		_, raw := p.request("GET", "/v1/admin/records", nil, "", true, nil, 200)
		page := decodeStageA[struct{ Items []libraryRecord }](t, raw)
		if len(page.Items) != 1 {
			t.Fatal("expected one recording")
		}
		verify(page.Items[0])
	}
	check("", "", "", false)
	set("asr", "", "queued", "")
	check("queued", "", "", false)
	set("asr", "", "running", "")
	check("running", "", "", false)
	set("asr", "", "retry", "")
	check("retry", "", "", false)
	set("asr", "", "blocked", "")
	check("blocked", "", "", false)
	set("asr", "", "no_speech", "")
	check("no_speech", "", "", false)
	set("asr", "", "done", "原文")
	for _, state := range []string{"queued", "running", "retry", "blocked"} {
		set("proofread", "", state, "")
		check("done", state, "", false)
	}
	set("proofread", "", "done", "校对稿")
	for _, state := range []string{"queued", "running", "retry", "blocked"} {
		set("summary", "general", state, "")
		check("done", "done", state, false)
	}
	set("summary", "general", "done", " ")
	check("done", "done", "", false)
	set("summary", "general", "done", "真实总结")
	check("done", "done", "done", true)
	for _, state := range []string{"queued", "running", "retry"} {
		set("summary", "interview", state, "")
		check("done", "done", state, true)
	}
	set("summary", "general", "running", "")
	check("done", "done", "running", false)
	set("summary", "general", "done", "真实总结")
	set("summary", "interview", "blocked", "")
	check("done", "done", "done", true)
	set("summary", "interview", "done", "人物访谈")
	check("done", "done", "done", true)
	set("summary", "general", "queued", "")
	check("done", "done", "queued", true)
}
