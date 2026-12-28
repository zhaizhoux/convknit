package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhaizhoux/convknit/internal/conv"
)

func TestCLIDemoVersionHelp(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"version"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "convknit v") {
		t.Fatalf("version failed: code=%d", code)
	}
	out.Reset()
	if code := run([]string{"--help"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "convknit fit") {
		t.Fatalf("help failed: code=%d", code)
	}
	out.Reset()
	if code := run([]string{"demo"}, &out, &errBuf); code != 0 {
		t.Fatalf("demo failed: code=%d", code)
	}
	for _, want := range []string{"CV001", "CV003", "Fits Budget  : true", "100/100 (Grade A)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("demo missing %q:\n%s", want, out.String())
		}
	}
}

func TestCLICheckAndFitFlow(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "conv.json")
	outPath := filepath.Join(dir, "fitted.json")
	b, _ := conv.FormatJSON(map[string]any{"messages": conv.DemoMessages()})
	if err := os.WriteFile(inPath, b, 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := run([]string{"check", inPath, "--max-tokens", "1200", "--reserve-output", "300", "--format", "json"}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 on overflowing broken conv, got %d", code)
	}
	if !strings.Contains(out.String(), `"ORPHAN_TOOL_RESULT"`) {
		t.Errorf("expected ORPHAN_TOOL_RESULT in json:\n%s", out.String())
	}

	out.Reset()
	if code := run([]string{"fit", inPath, "--max-tokens", "1200", "--reserve-output", "300", "--tool-cap-chars", "400", "--out", outPath}, &out, &errBuf); code != 0 {
		t.Fatalf("fit failed: code=%d err=%q", code, errBuf.String())
	}

	out.Reset()
	if code := run([]string{"check", outPath, "--max-tokens", "1200", "--reserve-output", "300", "--fail-on", "low"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 0 issues after fit, got code=%d out=%s", code, out.String())
	}

	if code := run(nil, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 on no args, got %d", code)
	}
	if code := run([]string{"check"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 on check missing arg, got %d", code)
	}
	if code := run([]string{"fit"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 on fit missing arg, got %d", code)
	}
}
