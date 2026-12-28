# convknit

**Atomic tool-call-preserving LLM context compactor and OpenAI/Anthropic conversation API invariant auditor.**

Zero dependencies. Single Go binary. Eliminates `context_length_exceeded` and `An assistant message with 'tool_calls' must be followed by tool messages` HTTP 400 errors by folding bloated tool outputs and dropping oldest turns as indivisible `assistant(tool_calls) + tool` groups.

## Why convknit?

Naive `messages[-N:]` slicing breaks production AI agents:

| Naive Truncation Bug | Production Failure | `convknit` Solution |
|---|---|---|
| Drops `assistant.tool_calls` but leaves its `tool` output | OpenAI / Anthropic HTTP 400 (`CV001`) | Treats `assistant(tool_calls) + tool[]` as an indivisible atomic group |
| Drops `tool` response but leaves `assistant.tool_calls` | OpenAI / Anthropic HTTP 400 (`CV002`) | Automatically prunes broken orphans & never splits valid tool exchanges |
| One 12KB `bash`/`grep` tool dump blows the entire budget | Drops useful conversation history (`CV005`) | Head+tail folds oversized tool outputs first, saving 80%+ tokens before dropping turns |
| Drops `system` prompt or leaves it mid-thread | Breaks prompt caching & Anthropic API (`CV006`) | Hoists & pins `system`/`developer` prompts at index 0 + pins final user turn |
| Leaves consecutive `user` or `assistant` turns | Anthropic strict role-alternation 400 (`CV004`) | Merges adjacent same-role turns cleanly |

## Features

- **6 API & Budget Audit Rules (`CV001`–`CV006`)**: Catches orphan tool results, unanswered tool calls, context window overflow, consecutive same-role turns, oversized tool outputs, and misplaced system prompts (`0–100` Health Score).
- **Atomic Compactor (`convknit fit`)**: Hoists system prompts, prunes broken orphans, head+tail folds oversized tool outputs (`--tool-cap-chars`), and drops oldest unpinned turn groups atomically to fit `max-tokens - reserve-output`.
- **Zero External Dependencies**: Pure Go 1.22+ standard library, fast enough for inline middleware or CI checks.

## Quick Start

```bash
go install github.com/zhaizhoux/convknit/cmd/convknit@latest

# 1) Try the 100% offline audit -> atomic fit -> re-audit demo
convknit demo

# 2) Audit a conversation payload before sending to OpenAI/Anthropic
convknit check session.json --max-tokens 8192 --reserve-output 1024

# 3) Compact safely while guaranteeing 0 orphaned tool calls
convknit fit session.json --max-tokens 8192 --reserve-output 1024 --out fitted.json
```

## Real Demo Output (`convknit demo`)

```text
=== 1) Auditing Overflowing & Broken Agent Conversation (`convknit check`) ===
convknit — LLM Conversation API Invariant & Context Budget Auditor
============================================================
Source       : demo/agent-session.json (11 messages)
Token Budget : ~2776 / 900 available (1200 max - 300 reserved)
Health Score : 38/100 (Grade F) | HIGH=2 MEDIUM=1 LOW=0

Findings
------------------------------------------------------------
  [HIGH  ] CV001 ORPHAN_TOOL_RESULT     messages[1]
          Tool result "call_stale_dropped_0" at index 1 has no preceding assistant tool_call (causes HTTP 400).
          Fix: Never drop an assistant tool_call without also dropping its tool result; use `convknit fit`.
  [MEDIUM] CV005 OVERSIZED_TOOL_OUTPUT  messages[4]
          Tool output at index 4 consumes ~2550 tokens (283.3% of available budget).
          Fix: Fold large tool stdout/JSON payloads with head+tail truncation before sending to the LLM.
  [HIGH  ] CV003 CONTEXT_OVERFLOW       global
          Conversation uses ~2776 tokens, exceeding available budget 900 (1200 max - 300 reserved).
          Fix: Run `convknit fit` to fold oversized tool outputs and drop oldest turn groups atomically.

=== 2) Atomic Context Compaction (`convknit fit`) ===
convknit — Atomic Context Compaction Summary
============================================================
Messages     : 11 -> 10
Tokens       : ~2776 -> ~321 (saved 2455 / 88.4% | budget 900)
Actions      : orphans_pruned=1 | tool_outputs_folded=1 | groups_dropped=0
Fits Budget  : true

=== 3) Re-Auditing Compacted Conversation (0 API 400 Invariants) ===
convknit — LLM Conversation API Invariant & Context Budget Auditor
============================================================
Source       : demo/agent-session.fitted.json (10 messages)
Token Budget : ~321 / 900 available (1200 max - 300 reserved)
Health Score : 100/100 (Grade A) | HIGH=0 MEDIUM=0 LOW=0

PASS — conversation invariants intact and fits within context budget.
```

## Architecture

- `internal/conv/conv.go`: OpenAI/Anthropic `messages` parser, `CV001`–`CV006` invariant checker, head+tail tool-output folder, and atomic `assistant(tool_calls) + tool` turn-group compactor.
- `internal/conv/render.go`: Table and JSON formatters.
- `cmd/convknit/main.go`: CLI entry point (`check`, `fit`, `demo`, `version`).

## Development

```bash
go test -count=1 -race -cover ./...
./scripts/smoke.sh
```

## License

MIT — see [LICENSE](LICENSE).
