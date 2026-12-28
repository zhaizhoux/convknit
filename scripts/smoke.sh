#!/usr/bin/env bash
set -euo pipefail

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

go build -o "$TMP_DIR/convknit" ./cmd/convknit

"$TMP_DIR/convknit" version | grep -q "convknit v"

"$TMP_DIR/convknit" demo > "$TMP_DIR/demo.txt"
grep -q "CV001" "$TMP_DIR/demo.txt"
grep -q "CV003" "$TMP_DIR/demo.txt"
grep -q "Fits Budget  : true" "$TMP_DIR/demo.txt"
grep -q "100/100 (Grade A)" "$TMP_DIR/demo.txt"

cat <<'EOF' > "$TMP_DIR/in.json"
{"messages":[
  {"role":"system","content":"Be concise."},
  {"role":"tool","tool_call_id":"orphan_9","content":"stale"},
  {"role":"user","content":"Hello"},
  {"role":"assistant","content":"Hi!"},
  {"role":"user","content":"Summarize status."}
]}
EOF

"$TMP_DIR/convknit" fit "$TMP_DIR/in.json" --max-tokens 1000 --reserve-output 200 --out "$TMP_DIR/out.json" | grep -q "orphans_pruned=1"
"$TMP_DIR/convknit" check "$TMP_DIR/out.json" --max-tokens 1000 --reserve-output 200 --fail-on low | grep -q "100/100 (Grade A)"

echo "smoke test passed"
