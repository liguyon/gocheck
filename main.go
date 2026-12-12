// Command gocheck runs tidy, formatting, linting, and tests for a Go module.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	exitOK       = 0
	exitFailed   = 1
	exitInternal = 2
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gocheck", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "local", "pipeline mode: local or ci")
	maxLines := flags.Int("max-lines", 40, "maximum diagnostic lines on failure (0 prints only the stage and log paths)")
	logDir := flags.String("log-dir", "", "parent directory for run logs (default: system temporary directory)")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: gocheck [options]")
		_, _ = fmt.Fprintln(stderr, "Run from the root of a Go module. Requires go and golangci-lint v2 on PATH.")
		_, _ = fmt.Fprintln(stderr, "Local mode tidies and formats files. CI mode checks tidy and formatting diffs, then runs tests with the race detector and shuffling.")
		_, _ = fmt.Fprintln(stderr, "Exit status: 0 passed, 1 check failed, 2 usage or execution error.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitInternal
	}

	stages, err := pipeline(*mode)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gocheck:", err)
		return exitInternal
	}
	if flags.NArg() != 0 || *maxLines < 0 {
		_, _ = fmt.Fprintln(stderr, "gocheck: expected no positional arguments and a non-negative -max-lines")
		return exitInternal
	}

	dir, err := createRunDir(*logDir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gocheck: create log directory:", err)
		return exitInternal
	}

	start := time.Now()
	var passed []string
	var stats testStats
	for _, stage := range stages {
		result, err := stage.run(ctx, dir, *maxLines)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "gocheck: %s: %v\n", stage.name, err)
			_ = result.printLogPaths(stderr)
			return exitInternal
		}
		if result.failed {
			if err := result.printFailure(stdout, stage); err != nil {
				_, _ = fmt.Fprintln(stderr, "gocheck: write report:", err)
				_ = result.printLogPaths(stderr)
				return exitInternal
			}
			return exitFailed
		}
		if stage.testJSON {
			stats = result.stats
		}
		passed = append(passed, stage.name)
	}

	summary := formatSummary(time.Since(start), stats)
	if _, err := fmt.Fprintf(stdout, "ok: %s (%s)\n", strings.Join(passed, " "), summary); err != nil {
		_, _ = fmt.Fprintln(stderr, "gocheck: write summary:", err)
		return exitInternal
	}
	return exitOK
}

func formatSummary(elapsed time.Duration, stats testStats) string {
	summary := fmt.Sprintf("%.1fs", elapsed.Seconds())
	if stats.passed > 0 || stats.skipped > 0 {
		summary += fmt.Sprintf(", %d tests", stats.passed)
		if stats.skipped > 0 {
			summary += fmt.Sprintf(", %d skipped", stats.skipped)
		}
	}
	return summary
}

func createRunDir(parent string) (string, error) {
	prefix := "run-"
	if parent == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		parent = os.TempDir()
		prefix = "gocheck-" + filepath.Base(wd) + "-"
		if filepath.Dir(wd) == wd || len(prefix) > 200 {
			prefix = "gocheck-"
		}
	}
	parent, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, prefix)
}
