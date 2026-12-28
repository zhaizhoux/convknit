package conv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckAllSixRules(t *testing.T) {
	tcUnanswered := ToolCall{ID: "call_missing", Type: "function"}
	tcUnanswered.Function.Name = "search"
	tcUnanswered.Function.Arguments = `{}`

	tcBig := ToolCall{ID: "call_big", Type: "function"}
	tcBig.Function.Name = "dump"
	tcBig.Function.Arguments = `{}`

	msgs := []Message{
		{Role: "user", Content: "first user turn"},
		{Role: "system", Content: "late system prompt"},
		{Role: "user", Content: "consecutive user turn"},
		{Role: "tool", ToolCallID: "call_orphan", Content: "orphan output"},
		{Role: "assistant", ToolCalls: []ToolCall{tcUnanswered}},
		{Role: "assistant", ToolCalls: []ToolCall{tcBig}},
		{Role: "tool", ToolCallID: "call_big", Content: strings.Repeat("verbose log output line\n", 120)},
	}

	rep := Check("broken.json", msgs, Options{MaxTokens: 1000, ReserveOutput: 200})
	got := make(map[string]int)
	for _, f := range rep.Findings {
		got[f.RuleID]++
	}
	for _, want := range []string{"CV001", "CV002", "CV003", "CV004", "CV005", "CV006"} {
		if got[want] == 0 {
			t.Errorf("expected rule %s to fire, findings=%+v", want, rep.Findings)
		}
	}
	if rep.Grade != "F" {
		t.Errorf("expected Grade F, got %s (%d)", rep.Grade, rep.HealthScore)
	}
	tbl := FormatCheckTable(rep)
	if !strings.Contains(tbl, "CV001") || !strings.Contains(tbl, "CV003") {
		t.Errorf("check table missing expected rules:\n%s", tbl)
	}
}

func TestFitPreservesAtomicityAndPassesRecheck(t *testing.T) {
	msgs := DemoMessages()
	opts := Options{MaxTokens: 1200, ReserveOutput: 300, ToolCapChars: 400}

	before := Check("demo.json", msgs, opts)
	if before.HighCount < 2 {
		t.Fatalf("expected HIGH issues before fit, got %+v", before.Findings)
	}

	res := Fit(msgs, opts)
	if !res.FitsBudget {
		t.Fatalf("expected fitted conversation to fit budget, got %+v", res)
	}
	if res.OrphansPruned != 1 {
		t.Errorf("expected 1 orphan pruned, got %d", res.OrphansPruned)
	}
	if res.ToolOutputsFolded < 1 {
		t.Errorf("expected oversized tool output folded, got %d", res.ToolOutputsFolded)
	}
	if res.SavedTokens <= 0 || res.SavedPercent < 50 {
		t.Errorf("expected substantial token savings, got %+v", res)
	}

	// Re-checking fitted messages MUST produce 0 findings (100/100 Grade A)!
	after := Check("fitted.json", res.Messages, opts)
	if len(after.Findings) != 0 || after.HealthScore != 100 || after.Grade != "A" {
		t.Fatalf("expected 100/100 Grade A after Fit, got score=%d findings=%+v", after.HealthScore, after.Findings)
	}

	// Verify system prompt is index 0 and final user prompt is preserved.
	if res.Messages[0].Role != "system" {
		t.Errorf("expected system message at index 0, got %s", res.Messages[0].Role)
	}
	last := res.Messages[len(res.Messages)-1]
	if last.Role != "user" || !strings.Contains(last.Content, "exact patch") {
		t.Errorf("expected final user prompt preserved, got %+v", last)
	}

	fitTbl := FormatFitTable(res)
	if !strings.Contains(fitTbl, "Fits Budget  : true") {
		t.Errorf("unexpected fit table:\n%s", fitTbl)
	}
}

func TestFitTightBudgetDropsOldestGroupsAtomically(t *testing.T) {
	msgs := DemoMessages()
	// Very tight budget forces dropping oldest turn groups after folding.
	opts := Options{MaxTokens: 360, ReserveOutput: 100, ToolCapChars: 200}
	res := Fit(msgs, opts)
	if res.GroupsDropped == 0 {
		t.Fatalf("expected oldest turn groups dropped under tight budget, got %+v", res)
	}
	after := Check("tight.json", res.Messages, opts)
	for _, f := range after.Findings {
		if f.RuleID == "CV001" || f.RuleID == "CV002" {
			t.Fatalf("atomic fit violated tool_call invariant: %+v", f)
		}
	}
}

func TestLoadMessagesFormatsAndErrors(t *testing.T) {
	dir := t.TempDir()
	arr := filepath.Join(dir, "arr.json")
	obj := filepath.Join(dir, "obj.json")
	_ = os.WriteFile(arr, []byte(`[{"role":"user","content":"hi"}]`), 0o644)
	_ = os.WriteFile(obj, []byte(`{"messages":[{"role":"user","content":"hi"}]}`), 0o644)

	m1, err := LoadMessages(arr)
	if err != nil || len(m1) != 1 {
		t.Fatalf("array load failed: err=%v len=%d", err, len(m1))
	}
	m2, err := LoadMessages(obj)
	if err != nil || len(m2) != 1 {
		t.Fatalf("object load failed: err=%v len=%d", err, len(m2))
	}
	if _, err := LoadMessages("/nonexistent/conv.json"); err == nil {
		t.Error("expected missing file error")
	}
}
