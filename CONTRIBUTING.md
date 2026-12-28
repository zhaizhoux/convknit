# Contributing to convknit

Thank you for your interest in contributing to `convknit`!

## Guidelines

1. Keep the project **zero external dependencies** (Go 1.22+ standard library only).
2. Add unit tests for new rules, compaction invariants, or CLI options.
3. Verify locally before opening a pull request:

```bash
gofmt -l .
go vet ./...
go test -count=1 -race -cover ./...
./scripts/smoke.sh
```
