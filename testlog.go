package main

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"
	"strings"
)

type testEvent struct {
	Action      string
	Package     string
	Test        string
	Output      string
	OutputType  string
	ImportPath  string
	FailedBuild string
}

type testStats struct {
	passed  int
	skipped int
}

type testTarget struct {
	pkg  string
	test string
}

type testFailures struct {
	tests    map[testTarget]bool // Value indicates whether the test has failed descendants.
	packages map[string]string   // Package name to failed build ID, if any.
	builds   map[string]bool
}

func readEvents(log io.ReadSeeker, visit func(testEvent) bool) error {
	const maxEventBytes = 1 << 20
	return readLines(log, maxEventBytes, func(line []byte, clipped bool) bool {
		var event testEvent
		if clipped || json.Unmarshal(line, &event) != nil || event.Action == "" {
			if len(line) > diagnosticLineBytes {
				line = line[:diagnosticLineBytes]
				clipped = true
			}
			event = testEvent{Output: string(line)}
			if clipped {
				event.Output += " …"
			}
			event.Output += "\n"
		}
		return visit(event)
	})
}

func (r *stageResult) readTestLogs(stdout, stderr io.ReadSeeker) error {
	failures := testFailures{
		tests:    make(map[testTarget]bool),
		packages: make(map[string]string),
		builds:   make(map[string]bool),
	}
	if err := readEvents(stdout, func(event testEvent) bool {
		failures.record(event, &r.stats)
		return true
	}); err != nil {
		return err
	}
	r.failed = r.failed || len(failures.tests)+len(failures.packages)+len(failures.builds) != 0
	if !r.failed || r.diagnostics.limit == 0 {
		return nil
	}
	if err := r.diagnostics.read(stderr); err != nil {
		return err
	}
	return failures.describe(stdout, &r.diagnostics)
}

func (f testFailures) record(event testEvent, stats *testStats) {
	switch event.Action {
	case "pass":
		if event.Test != "" {
			stats.passed++
		}
	case "skip":
		if event.Test != "" {
			stats.skipped++
		}
	case "fail":
		if event.Test != "" {
			f.tests[testTarget{event.Package, event.Test}] = false
		} else {
			f.packages[event.Package] = event.FailedBuild
			if event.FailedBuild != "" {
				f.builds[event.FailedBuild] = true
			}
		}
	case "build-fail":
		f.builds[event.ImportPath] = true
	}
}

func (f testFailures) describe(log io.ReadSeeker, report *diagnosticReport) error {
	if report.truncated {
		return nil
	}
	pkgHasFailedTest := make(map[string]bool)
	for test := range f.tests {
		pkgHasFailedTest[test.pkg] = true
		name := test.test
		for index := strings.LastIndexByte(name, '/'); index >= 0; index = strings.LastIndexByte(name, '/') {
			name = name[:index]
			key := testTarget{test.pkg, name}
			if _, failed := f.tests[key]; failed {
				f.tests[key] = true
			}
		}
	}

	output := testDiagnosticOutput{report: report, seen: make(map[string]bool)}
	if err := readEvents(log, func(event testEvent) bool {
		f.writeEvent(&output, event)
		return !report.truncated
	}); err != nil {
		return err
	}
	output.flush()
	if report.truncated {
		return nil
	}

	f.writeMissingHeadings(&output, pkgHasFailedTest)
	return nil
}

func (f testFailures) writeEvent(output *testDiagnosticOutput, event testEvent) {
	switch event.Action {
	case "":
		output.write("", event.Output)
	case "build-output":
		if f.builds[event.ImportPath] {
			output.write(buildHeading(event.ImportPath), event.Output)
		}
	case "output":
		if event.OutputType == "frame" || (event.OutputType == "" && isTestFrame(event.Output)) {
			break
		}
		if event.Test != "" {
			key := testTarget{event.Package, event.Test}
			if _, failed := f.tests[key]; failed {
				output.write(testHeading(key), event.Output)
			}
		} else if _, failed := f.packages[event.Package]; failed {
			output.write(packageHeading(event.Package), event.Output)
		}
	}
}

func (f testFailures) writeMissingHeadings(output *testDiagnosticOutput, pkgHasFailedTest map[string]bool) {
	var missing []string
	for test, hasFailedDescendants := range f.tests {
		if !hasFailedDescendants {
			missing = append(missing, testHeading(test))
		}
	}
	for pkg, build := range f.packages {
		if build == "" && !pkgHasFailedTest[pkg] {
			missing = append(missing, packageHeading(pkg))
		}
	}
	for build := range f.builds {
		missing = append(missing, buildHeading(build))
	}
	slices.Sort(missing)
	for _, heading := range missing {
		if !output.seen[heading] {
			output.report.add(heading)
		}
		if output.report.truncated {
			break
		}
	}
}

func testHeading(test testTarget) string {
	return fmt.Sprintf("--- FAIL: %s (%s)", test.test, test.pkg)
}

func packageHeading(pkg string) string { return "--- FAIL: package " + pkg }
func buildHeading(id string) string    { return "--- FAIL: build " + id }

func isTestFrame(text string) bool {
	text = strings.TrimSpace(text)
	switch {
	case text == "FAIL", strings.HasPrefix(text, "FAIL\t"):
		return true
	case strings.HasPrefix(text, "=== RUN "), strings.HasPrefix(text, "=== PAUSE "),
		strings.HasPrefix(text, "=== CONT "), strings.HasPrefix(text, "=== NAME "),
		strings.HasPrefix(text, "--- FAIL: "), strings.HasPrefix(text, "--- PASS: "),
		strings.HasPrefix(text, "--- SKIP: "):
		return true
	default:
		return false
	}
}

// testDiagnosticOutput joins adjacent fragments of a single output line.
// Interleaved package output can switch headings between diagnostic lines.
type testDiagnosticOutput struct {
	report  *diagnosticReport
	seen    map[string]bool
	heading string
	last    string
	pending []byte
}

func (o *testDiagnosticOutput) write(heading, text string) {
	if heading != o.heading {
		o.flush()
		o.heading = heading
	}
	for text != "" && !o.report.truncated {
		line, rest, complete := strings.Cut(text, "\n")
		space := diagnosticLineBytes + 1 - len(o.pending)
		o.pending = append(o.pending, line[:min(space, len(line))]...)
		if complete {
			o.flush()
		}
		text = rest
	}
}

func (o *testDiagnosticOutput) flush() {
	line := string(o.pending)
	o.pending = o.pending[:0]
	if strings.TrimSpace(line) == "" {
		return
	}
	if o.heading != "" {
		if o.heading != o.last {
			o.report.add(o.heading)
			o.seen[o.heading] = true
		}
		line = "    " + line
	}
	o.report.add(line)
	o.last = o.heading
}
