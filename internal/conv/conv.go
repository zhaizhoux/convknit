package conv

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ToolCall models an OpenAI-compatible assistant tool call entry.
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Message models one OpenAI/Anthropic-style chat message.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	Name       string     `json:"name,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

// Options configures context window fitting and API invariant checks.
type Options struct {
	MaxTokens     int // model context window (default 8192)
	ReserveOutput int // tokens reserved for model completion (default 1024)
	ToolCapChars  int // max chars kept per tool output during folding (default 600)
}

// Finding describes one conversation API invariant or context-budget defect (CV001-CV006).
type Finding struct {
	RuleID     string `json:"rule_id"`
	Kind       string `json:"kind"`
	Severity   string `json:"severity"` // HIGH, MEDIUM, LOW
	Index      int    `json:"index"`
	Detail     string `json:"detail"`
	Suggestion string `json:"suggestion"`
}

// CheckReport summarizes conversation API validity and context budget usage.
type CheckReport struct {
	Source          string    `json:"source"`
	Messages        int       `json:"messages"`
	TotalTokens     int       `json:"total_tokens"`
	MaxTokens       int       `json:"max_tokens"`
	ReserveOutput   int       `json:"reserve_output"`
	AvailableBudget int       `json:"available_budget"`
	HighCount       int       `json:"high_count"`
	MediumCount     int       `json:"medium_count"`
	LowCount        int       `json:"low_count"`
	HealthScore     int       `json:"health_score"`
	Grade           string    `json:"grade"`
	Findings        []Finding `json:"findings"`
}

// FitResult reports lossless-invariant compaction stats and resulting messages.
type FitResult struct {
	BeforeMessages    int       `json:"before_messages"`
	AfterMessages     int       `json:"after_messages"`
	BeforeTokens      int       `json:"before_tokens"`
	AfterTokens       int       `json:"after_tokens"`
	AvailableBudget   int       `json:"available_budget"`
	SavedTokens       int       `json:"saved_tokens"`
	SavedPercent      float64   `json:"saved_percent"`
	OrphansPruned     int       `json:"orphans_pruned"`
	ToolOutputsFolded int       `json:"tool_outputs_folded"`
	GroupsDropped     int       `json:"groups_dropped"`
	FitsBudget        bool      `json:"fits_budget"`
	Messages          []Message `json:"messages"`
}

func normalizeOpts(opts Options) Options {
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = 8192
	}
	if opts.ReserveOutput < 0 {
		opts.ReserveOutput = 0
	}
	if opts.ReserveOutput == 0 && opts.MaxTokens > 1024 {
		opts.ReserveOutput = 1024
	}
	if opts.ToolCapChars <= 0 {
		opts.ToolCapChars = 600
	}
	return opts
}

// EstimateMessageTokens approximates chat token cost including per-message framing overhead.
func EstimateMessageTokens(m Message) int {
	chars := len(m.Role) + len(m.Content) + len(m.Name) + len(m.ToolCallID)
	for _, tc := range m.ToolCalls {
		chars += len(tc.ID) + len(tc.Function.Name) + len(tc.Function.Arguments) + 16
	}
	return (chars+3)/4 + 4
}

// EstimateTokens sums estimated tokens across all messages.
func EstimateTokens(msgs []Message) int {
	total := 3 // assistant reply priming
	for _, m := range msgs {
		total += EstimateMessageTokens(m)
	}
	return total
}

// LoadMessages reads either a JSON array `[...]` or an object `{"messages":[...]}`.
func LoadMessages(path string) ([]Message, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty conversation file %s", path)
	}
	if trimmed[0] == '[' {
		var msgs []Message
		if err := json.Unmarshal(trimmed, &msgs); err != nil {
			return nil, fmt.Errorf("parse messages array %s: %w", path, err)
		}
		return msgs, nil
	}
	var wrap struct {
		Messages []Message `json:"messages"`
	}
	if err := json.Unmarshal(trimmed, &wrap); err != nil {
		return nil, fmt.Errorf("parse messages object %s: %w", path, err)
	}
	if len(wrap.Messages) == 0 {
		return nil, fmt.Errorf("%s contains 0 messages", path)
	}
	return wrap.Messages, nil
}

// Check audits a conversation payload against 6 OpenAI/Anthropic API and context-budget rules (CV001-CV006).
func Check(source string, msgs []Message, opts Options) *CheckReport {
	opts = normalizeOpts(opts)
	avail := opts.MaxTokens - opts.ReserveOutput
	if avail < 1 {
		avail = 1
	}

	rep := &CheckReport{
		Source:          source,
		Messages:        len(msgs),
		TotalTokens:     EstimateTokens(msgs),
		MaxTokens:       opts.MaxTokens,
		ReserveOutput:   opts.ReserveOutput,
		AvailableBudget: avail,
	}
	add := func(rule, kind, sev string, idx int, detail, sug string) {
		rep.Findings = append(rep.Findings, Finding{
			RuleID:     rule,
			Kind:       kind,
			Severity:   sev,
			Index:      idx,
			Detail:     detail,
			Suggestion: sug,
		})
		switch sev {
		case "HIGH":
			rep.HighCount++
		case "MEDIUM":
			rep.MediumCount++
		case "LOW":
			rep.LowCount++
		}
	}

	pendingCalls := make(map[string]int) // tool_call_id -> assistant msg index
	seenNonSystem := false
	prevRole := ""

	for i, m := range msgs {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "system" || role == "developer" {
			if seenNonSystem {
				add("CV006", "SYSTEM_NOT_FIRST", "LOW", i,
					fmt.Sprintf("%q message at index %d appears after conversation turns.", role, i),
					"Hoist system/developer instructions to index 0 to preserve prompt caching and Anthropic API compatibility.")
			}
		} else {
			seenNonSystem = true
		}

		if (role == "user" && prevRole == "user") || (role == "assistant" && prevRole == "assistant") {
			add("CV004", "ROLE_ALTERNATION", "MEDIUM", i,
				fmt.Sprintf("Consecutive %q messages at indices %d and %d.", role, i-1, i),
				"Merge consecutive same-role messages to avoid strict alternation errors on Anthropic/Gemini APIs.")
		}

		if role == "assistant" && len(m.ToolCalls) > 0 {
			for _, tc := range m.ToolCalls {
				if tc.ID != "" {
					pendingCalls[tc.ID] = i
				}
			}
		} else if role == "tool" {
			if strings.TrimSpace(m.ToolCallID) == "" {
				add("CV001", "ORPHAN_TOOL_RESULT", "HIGH", i,
					fmt.Sprintf("Tool message at index %d is missing `tool_call_id` (causes HTTP 400).", i),
					"Attach the matching assistant tool_call ID or prune orphaned tool results with `convknit fit`.")
			} else if _, ok := pendingCalls[m.ToolCallID]; !ok {
				add("CV001", "ORPHAN_TOOL_RESULT", "HIGH", i,
					fmt.Sprintf("Tool result %q at index %d has no preceding assistant tool_call (causes HTTP 400).", m.ToolCallID, i),
					"Never drop an assistant tool_call without also dropping its tool result; use `convknit fit`.")
			} else {
				delete(pendingCalls, m.ToolCallID)
			}

			tok := EstimateMessageTokens(m)
			if tok > avail*30/100 && tok > 300 {
				add("CV005", "OVERSIZED_TOOL_OUTPUT", "MEDIUM", i,
					fmt.Sprintf("Tool output at index %d consumes ~%d tokens (%.1f%% of available budget).", i, tok, float64(tok)*100/float64(avail)),
					"Fold large tool stdout/JSON payloads with head+tail truncation before sending to the LLM.")
			}
		}

		if role != "system" && role != "developer" {
			prevRole = role
		}
	}

	// Any remaining unanswered tool_calls trigger CV002
	for id, idx := range pendingCalls {
		add("CV002", "UNANSWERED_TOOL_CALL", "HIGH", idx,
			fmt.Sprintf("Assistant tool_call %q at index %d has no matching tool result (causes HTTP 400).", id, idx),
			"Ensure every assistant tool_call is followed by its matching tool response or drop the pair atomically.")
	}

	if rep.TotalTokens > avail {
		add("CV003", "CONTEXT_OVERFLOW", "HIGH", -1,
			fmt.Sprintf("Conversation uses ~%d tokens, exceeding available budget %d (%d max - %d reserved).",
				rep.TotalTokens, avail, opts.MaxTokens, opts.ReserveOutput),
			"Run `convknit fit` to fold oversized tool outputs and drop oldest turn groups atomically.")
	}

	score := 100 - rep.HighCount*25 - rep.MediumCount*12 - rep.LowCount*5
	if score < 0 {
		score = 0
	}
	rep.HealthScore = score
	switch {
	case score >= 90:
		rep.Grade = "A"
	case score >= 80:
		rep.Grade = "B"
	case score >= 70:
		rep.Grade = "C"
	case score >= 55:
		rep.Grade = "D"
	default:
		rep.Grade = "F"
	}
	return rep
}

type turnGroup struct {
	pinned   bool
	messages []Message
}

func cloneMessages(msgs []Message) []Message {
	out := make([]Message, len(msgs))
	for i, m := range msgs {
		cp := m
		if len(m.ToolCalls) > 0 {
			cp.ToolCalls = append([]ToolCall(nil), m.ToolCalls...)
		}
		out[i] = cp
	}
	return out
}

func foldText(s string, maxChars int) (string, bool) {
	if len(s) <= maxChars || maxChars < 80 {
		return s, false
	}
	headLen := maxChars * 60 / 100
	tailLen := maxChars - headLen
	omitted := len(s) - headLen - tailLen
	if omitted <= 40 {
		return s, false
	}
	return s[:headLen] + fmt.Sprintf("\n... [convknit truncated %d chars] ...\n", omitted) + s[len(s)-tailLen:], true
}

// Fit compacts a conversation to fit within MaxTokens - ReserveOutput while preserving
// system prompts, final user intent, and 100% atomic assistant.tool_calls <-> tool pairs.
func Fit(msgs []Message, opts Options) FitResult {
	opts = normalizeOpts(opts)
	avail := opts.MaxTokens - opts.ReserveOutput
	if avail < 1 {
		avail = 1
	}

	beforeTokens := EstimateTokens(msgs)
	working := cloneMessages(msgs)

	// Step 1: Hoist system/developer messages to front & collect valid tool_call/result pairs.
	var systemMsgs []Message
	var bodyMsgs []Message
	for _, m := range working {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "system" || role == "developer" {
			systemMsgs = append(systemMsgs, m)
		} else {
			bodyMsgs = append(bodyMsgs, m)
		}
	}

	// Build atomic turn groups and prune orphaned tool results or unanswered tool calls.
	var groups []turnGroup
	for _, sm := range systemMsgs {
		groups = append(groups, turnGroup{pinned: true, messages: []Message{sm}})
	}

	orphansPruned := 0
	for i := 0; i < len(bodyMsgs); i++ {
		m := bodyMsgs[i]
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "tool" {
			// Orphaned tool message without preceding assistant tool_call
			orphansPruned++
			continue
		}
		if role == "assistant" && len(m.ToolCalls) > 0 {
			want := make(map[string]bool, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				want[tc.ID] = true
			}
			groupMsgs := []Message{m}
			answered := make(map[string]bool)
			j := i + 1
			for j < len(bodyMsgs) && strings.ToLower(strings.TrimSpace(bodyMsgs[j].Role)) == "tool" {
				tm := bodyMsgs[j]
				if want[tm.ToolCallID] {
					groupMsgs = append(groupMsgs, tm)
					answered[tm.ToolCallID] = true
				} else {
					orphansPruned++
				}
				j++
			}
			i = j - 1
			if len(answered) == len(want) {
				groups = append(groups, turnGroup{messages: groupMsgs})
			} else {
				// Unanswered tool call would trigger HTTP 400; drop the broken tool exchange atomically.
				orphansPruned += len(groupMsgs)
			}
			continue
		}
		groups = append(groups, turnGroup{messages: []Message{m}})
	}

	// Pin the final non-system turn group so the user's latest prompt/question is preserved.
	for i := len(groups) - 1; i >= 0; i-- {
		if !groups[i].pinned {
			groups[i].pinned = true
			break
		}
	}

	flatten := func(gs []turnGroup) []Message {
		var flat []Message
		for _, g := range gs {
			flat = append(flat, g.messages...)
		}
		return flat
	}

	// Step 2: Fold oversized tool outputs first (head+tail) before dropping whole turns.
	folded := 0
	if EstimateTokens(flatten(groups)) > avail {
		for gi := range groups {
			for mi := range groups[gi].messages {
				if strings.ToLower(strings.TrimSpace(groups[gi].messages[mi].Role)) == "tool" {
					if compact, did := foldText(groups[gi].messages[mi].Content, opts.ToolCapChars); did {
						groups[gi].messages[mi].Content = compact
						folded++
					}
				}
			}
		}
	}

	// Step 3: Drop oldest unpinned turn groups atomically until within budget.
	dropped := 0
	for EstimateTokens(flatten(groups)) > avail {
		dropIdx := -1
		for i, g := range groups {
			if !g.pinned {
				dropIdx = i
				break
			}
		}
		if dropIdx < 0 {
			break
		}
		groups = append(groups[:dropIdx], groups[dropIdx+1:]...)
		dropped++
	}

	// Step 4: Merge any accidental consecutive identical user/assistant turns created by pruning.
	finalFlat := mergeAdjacentSameRole(flatten(groups))
	afterTokens := EstimateTokens(finalFlat)
	saved := beforeTokens - afterTokens
	if saved < 0 {
		saved = 0
	}
	pct := 0.0
	if beforeTokens > 0 {
		pct = float64(saved) * 100.0 / float64(beforeTokens)
	}

	return FitResult{
		BeforeMessages:    len(msgs),
		AfterMessages:     len(finalFlat),
		BeforeTokens:      beforeTokens,
		AfterTokens:       afterTokens,
		AvailableBudget:   avail,
		SavedTokens:       saved,
		SavedPercent:      pct,
		OrphansPruned:     orphansPruned,
		ToolOutputsFolded: folded,
		GroupsDropped:     dropped,
		FitsBudget:        afterTokens <= avail,
		Messages:          finalFlat,
	}
}

func mergeAdjacentSameRole(msgs []Message) []Message {
	if len(msgs) <= 1 {
		return msgs
	}
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if len(out) > 0 {
			last := &out[len(out)-1]
			lastRole := strings.ToLower(strings.TrimSpace(last.Role))
			if (role == "user" && lastRole == "user") ||
				(role == "assistant" && lastRole == "assistant" && len(m.ToolCalls) == 0 && len(last.ToolCalls) == 0) {
				if last.Content != "" && m.Content != "" {
					last.Content = last.Content + "\n\n" + m.Content
				} else if m.Content != "" {
					last.Content = m.Content
				}
				continue
			}
		}
		out = append(out, m)
	}
	return out
}

// DemoMessages returns a realistic overflowing multi-turn agent transcript with an orphaned tool output and bloated tool stdout.
func DemoMessages() []Message {
	bigLog := "INFO starting build pipeline...\n" + strings.Repeat("DEBUG compiling module chunk_042 status=ok elapsed=12ms\n", 180) + "ERROR failed test TestPaymentWebhook: timeout after 5s\n"
	tc1 := ToolCall{ID: "call_read_1", Type: "function"}
	tc1.Function.Name = "run_tests"
	tc1.Function.Arguments = `{"pkg":"./internal/billing"}`

	tc2 := ToolCall{ID: "call_read_2", Type: "function"}
	tc2.Function.Name = "read_file"
	tc2.Function.Arguments = `{"path":"internal/billing/webhook.go"}`

	return []Message{
		{Role: "system", Content: "You are a senior Go engineer. Keep patches minimal and verified."},
		{Role: "tool", ToolCallID: "call_stale_dropped_0", Content: `{"status":"orphaned from naive slice truncation"}`},
		{Role: "user", Content: "Please run the billing test suite and diagnose why webhook tests fail."},
		{Role: "assistant", ToolCalls: []ToolCall{tc1}},
		{Role: "tool", ToolCallID: "call_read_1", Content: bigLog},
		{Role: "assistant", Content: "The build log shows TestPaymentWebhook timing out after 5s. Let me inspect webhook.go next."},
		{Role: "user", Content: "Read webhook.go and propose a minimal fix."},
		{Role: "assistant", ToolCalls: []ToolCall{tc2}},
		{Role: "tool", ToolCallID: "call_read_2", Content: "func HandleWebhook(ctx context.Context) error { /* missing cancel */ return nil }"},
		{Role: "assistant", Content: "Found it: HandleWebhook ignores ctx.Done()."},
		{Role: "user", Content: "Great, write the exact patch and unit test now."},
	}
}
