package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type stage struct {
	name     string
	args     []string
	testJSON bool
}

func pipeline(mode string) ([]stage, error) {
	tidy := []string{"go", "mod", "tidy"}
	format := []string{"golangci-lint", "fmt"}
	test := []string{"go", "test"}
	switch mode {
	case "local":
	case "ci":
		tidy = append(tidy, "-diff")
		format = append(format, "--diff")
		test = append(test, "-race", "-shuffle=on")
	default:
		return nil, fmt.Errorf("unknown mode %q (want local or ci)", mode)
	}
	return []stage{
		{name: "tidy", args: tidy},
		{name: "fmt", args: format},
		{name: "lint", args: []string{"golangci-lint", "run", "--fix=false", "--output.text.print-issued-lines=false"}},
		{name: "test", args: append(test, "-json", "./..."), testJSON: true},
	}, nil
}

type stageResult struct {
	logPath     string
	stderrPath  string
	diagnostics diagnosticReport
	stats       testStats
	failed      bool
}

func (r *stageResult) printFailure(w io.Writer, stage stage) error {
	if _, err := fmt.Fprintf(w, "FAIL: %s  (%s)\n", stage.name, strings.Join(stage.args, " ")); err != nil {
		return err
	}
	if err := r.diagnostics.print(w); err != nil {
		return err
	}
	return r.printLogPaths(w)
}

func (r *stageResult) printLogPaths(w io.Writer) error {
	if r.logPath != "" {
		if _, err := fmt.Fprintln(w, "full log:", r.logPath); err != nil {
			return err
		}
	}
	if r.stderrPath != "" {
		_, err := fmt.Fprintln(w, "stderr log:", r.stderrPath)
		return err
	}
	return nil
}

func (s stage) run(ctx context.Context, dir string, maxLines int) (result stageResult, err error) {
	log, err := createLog(dir, s.name+".log")
	if err != nil {
		return result, err
	}
	result.logPath = log.Name()
	defer func() { err = errors.Join(err, log.Close()) }()

	cmd := stageCommand(ctx, s.args)
	cmd.WaitDelay = 2 * time.Second
	stdoutLog := &logWriter{file: log}
	stderrLog := stdoutLog
	if s.testJSON {
		stderr, openErr := createLog(dir, s.name+".stderr.log")
		if openErr != nil {
			return result, openErr
		}
		result.stderrPath = stderr.Name()
		defer func() { err = errors.Join(err, stderr.Close()) }()
		stderrLog = &logWriter{file: stderr}
	}
	cmd.Stdout, cmd.Stderr = stdoutLog, stderrLog

	commandErr := cmd.Run()
	if stdoutLog.err != nil {
		return result, fmt.Errorf("write log: %w", stdoutLog.err)
	}
	if stderrLog.err != nil {
		return result, fmt.Errorf("write stderr log: %w", stderrLog.err)
	}
	if ctx.Err() != nil {
		return result, fmt.Errorf("interrupted: %w", ctx.Err())
	}
	var exitErr *exec.ExitError
	if commandErr != nil && !errors.As(commandErr, &exitErr) {
		return result, fmt.Errorf("run %s: %w", s.args[0], commandErr)
	}
	result.failed = exitErr != nil
	result.diagnostics.limit = maxLines

	if err := s.readDiagnostics(&result, log, stderrLog.file); err != nil {
		return result, err
	}
	if result.failed && len(result.diagnostics.lines) == 0 && commandErr != nil {
		result.diagnostics.add(commandErr.Error())
	}
	return result, nil
}

func (s stage) readDiagnostics(result *stageResult, stdout, stderr io.ReadSeeker) error {
	if s.testJSON {
		if err := result.readTestLogs(stdout, stderr); err != nil {
			return fmt.Errorf("read test logs: %w", err)
		}
	} else if result.failed {
		if err := result.diagnostics.read(stdout); err != nil {
			return fmt.Errorf("read log: %w", err)
		}
	}
	return nil
}

func createLog(dir, name string) (*os.File, error) {
	path := filepath.Join(dir, name)
	return os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
}

// Keep write errors even when the child also exits unsuccessfully.
type logWriter struct {
	file *os.File
	err  error
}

func (w *logWriter) Write(data []byte) (int, error) {
	n, err := w.file.Write(data)
	w.err = err
	return n, err
}
