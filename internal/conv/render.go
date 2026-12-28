package conv

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FormatCheckTable renders a terminal audit summary for conversation messages.
func FormatCheckTable(r *CheckReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "convknit — LLM Conversation API Invariant & Context Budget Auditor\n")
	fmt.Fprintf(&b, "============================================================\n")
	fmt.Fprintf(&b, "Source       : %s (%d messages)\n", r.Source, r.Messages)
	fmt.Fprintf(&b, "Token Budget : ~%d / %d available (%d max - %d reserved)\n",
		r.TotalTokens, r.AvailableBudget, r.MaxTokens, r.ReserveOutput)
	fmt.Fprintf(&b, "Health Score : %d/100 (Grade %s) | HIGH=%d MEDIUM=%d LOW=%d\n",
		r.HealthScore, r.Grade, r.HighCount, r.MediumCount, r.LowCount)

	if len(r.Findings) == 0 {
		b.WriteString("\nPASS — conversation invariants intact and fits within context budget.\n")
		return b.String()
	}

	b.WriteString("\nFindings\n------------------------------------------------------------\n")
	for _, f := range r.Findings {
		loc := "global"
		if f.Index >= 0 {
			loc = fmt.Sprintf("messages[%d]", f.Index)
		}
		fmt.Fprintf(&b, "  [%-6s] %-5s %-22s %s\n", f.Severity, f.RuleID, f.Kind, loc)
		fmt.Fprintf(&b, "          %s\n", f.Detail)
		fmt.Fprintf(&b, "          Fix: %s\n", f.Suggestion)
	}
	return b.String()
}

// FormatFitTable renders a crisp summary of context compaction results.
func FormatFitTable(r FitResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "convknit — Atomic Context Compaction Summary\n")
	fmt.Fprintf(&b, "============================================================\n")
	fmt.Fprintf(&b, "Messages     : %d -> %d\n", r.BeforeMessages, r.AfterMessages)
	fmt.Fprintf(&b, "Tokens       : ~%d -> ~%d (saved %d / %.1f%% | budget %d)\n",
		r.BeforeTokens, r.AfterTokens, r.SavedTokens, r.SavedPercent, r.AvailableBudget)
	fmt.Fprintf(&b, "Actions      : orphans_pruned=%d | tool_outputs_folded=%d | groups_dropped=%d\n",
		r.OrphansPruned, r.ToolOutputsFolded, r.GroupsDropped)
	fmt.Fprintf(&b, "Fits Budget  : %v\n", r.FitsBudget)
	return b.String()
}

// FormatJSON marshals any struct to indented JSON.
func FormatJSON(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
