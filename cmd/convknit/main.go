package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zhaizhoux/convknit/internal/conv"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "fit":
		return runFit(args[1:], stdout, stderr)
	case "demo":
		return runDemo(stdout)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "convknit v%s\n", version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "convknit: unknown subcommand %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `convknit — Atomic tool-call preserving LLM context compactor & API invariant checker

Usage:
  convknit check <conv.json> [--max-tokens 8192] [--reserve-output 1024] [--format table|json] [--fail-on high|medium|low|none]
  convknit fit   <conv.json> [--max-tokens 8192] [--reserve-output 1024] [--tool-cap-chars 600] [--out fitted.json] [--format table|json]
  convknit demo
  convknit version
`)
}

func splitFlagsAndPositional(args []string, valueFlags map[string]bool) ([]string, []string) {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && valueFlags[a] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return flags, pos
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	maxTok := fs.Int("max-tokens", 8192, "model context window token limit")
	reserve := fs.Int("reserve-output", 1024, "tokens reserved for assistant output")
	format := fs.String("format", "table", "output format: table or json")
	failOn := fs.String("fail-on", "high", "exit non-zero threshold: high, medium, low, or none")

	flagArgs, posArgs := splitFlagsAndPositional(args, map[string]bool{
		"--max-tokens": true, "-max-tokens": true,
		"--reserve-output": true, "-reserve-output": true,
		"--format": true, "-format": true,
		"--fail-on": true, "-fail-on": true,
	})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(posArgs) == 0 {
		fmt.Fprintln(stderr, "convknit check: missing conversation JSON path")
		return 2
	}

	msgs, err := conv.LoadMessages(posArgs[0])
	if err != nil {
		fmt.Fprintf(stderr, "convknit check: %v\n", err)
		return 2
	}
	rep := conv.Check(posArgs[0], msgs, conv.Options{MaxTokens: *maxTok, ReserveOutput: *reserve})

	switch strings.ToLower(*format) {
	case "table":
		fmt.Fprint(stdout, conv.FormatCheckTable(rep))
	case "json":
		b, err := conv.FormatJSON(rep)
		if err != nil {
			fmt.Fprintf(stderr, "convknit check: marshal json: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(b))
	default:
		fmt.Fprintf(stderr, "convknit check: unsupported format %q\n", *format)
		return 2
	}

	switch strings.ToLower(*failOn) {
	case "none":
		return 0
	case "high":
		if rep.HighCount > 0 {
			return 1
		}
	case "medium":
		if rep.HighCount > 0 || rep.MediumCount > 0 {
			return 1
		}
	case "low":
		if len(rep.Findings) > 0 {
			return 1
		}
	default:
		fmt.Fprintf(stderr, "convknit check: unsupported --fail-on %q\n", *failOn)
		return 2
	}
	return 0
}

func runFit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	maxTok := fs.Int("max-tokens", 8192, "model context window token limit")
	reserve := fs.Int("reserve-output", 1024, "tokens reserved for assistant output")
	toolCap := fs.Int("tool-cap-chars", 600, "max characters kept per folded tool output")
	outPath := fs.String("out", "", "optional path to write compacted messages JSON")
	format := fs.String("format", "table", "summary output format: table or json")

	flagArgs, posArgs := splitFlagsAndPositional(args, map[string]bool{
		"--max-tokens": true, "-max-tokens": true,
		"--reserve-output": true, "-reserve-output": true,
		"--tool-cap-chars": true, "-tool-cap-chars": true,
		"--out": true, "-out": true,
		"--format": true, "-format": true,
	})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(posArgs) == 0 {
		fmt.Fprintln(stderr, "convknit fit: missing conversation JSON path")
		return 2
	}

	msgs, err := conv.LoadMessages(posArgs[0])
	if err != nil {
		fmt.Fprintf(stderr, "convknit fit: %v\n", err)
		return 2
	}
	res := conv.Fit(msgs, conv.Options{
		MaxTokens:     *maxTok,
		ReserveOutput: *reserve,
		ToolCapChars:  *toolCap,
	})

	if *outPath != "" {
		payload := map[string]any{"messages": res.Messages}
		b, err := conv.FormatJSON(payload)
		if err != nil {
			fmt.Fprintf(stderr, "convknit fit: marshal output: %v\n", err)
			return 2
		}
		if err := os.WriteFile(*outPath, append(b, '\n'), 0o644); err != nil {
			fmt.Fprintf(stderr, "convknit fit: write %s: %v\n", *outPath, err)
			return 2
		}
	}

	switch strings.ToLower(*format) {
	case "table":
		fmt.Fprint(stdout, conv.FormatFitTable(res))
		if *outPath != "" {
			fmt.Fprintf(stdout, "Wrote compacted conversation -> %s\n", *outPath)
		}
	case "json":
		b, err := conv.FormatJSON(res)
		if err != nil {
			fmt.Fprintf(stderr, "convknit fit: marshal json: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(b))
	default:
		fmt.Fprintf(stderr, "convknit fit: unsupported format %q\n", *format)
		return 2
	}
	if !res.FitsBudget {
		return 1
	}
	return 0
}

func runDemo(stdout io.Writer) int {
	msgs := conv.DemoMessages()
	opts := conv.Options{MaxTokens: 1200, ReserveOutput: 300, ToolCapChars: 400}

	fmt.Fprintln(stdout, "=== 1) Auditing Overflowing & Broken Agent Conversation (`convknit check`) ===")
	before := conv.Check("demo/agent-session.json", msgs, opts)
	fmt.Fprintln(stdout, conv.FormatCheckTable(before))

	fmt.Fprintln(stdout, "=== 2) Atomic Context Compaction (`convknit fit`) ===")
	res := conv.Fit(msgs, opts)
	fmt.Fprintln(stdout, conv.FormatFitTable(res))

	fmt.Fprintln(stdout, "=== 3) Re-Auditing Compacted Conversation (0 API 400 Invariants) ===")
	after := conv.Check("demo/agent-session.fitted.json", res.Messages, opts)
	fmt.Fprint(stdout, conv.FormatCheckTable(after))
	return 0
}
