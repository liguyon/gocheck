package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTestLogReportsMixedFailures(t *testing.T) {
	log := strings.NewReader(`{"Action":"output","Package":"example/p","Test":"TestParent","Output":"    parent error\n","OutputType":"error"}
{"Action":"output","Package":"example/p","Test":"TestParent/child","Output":"=== RUN   TestParent/child\n","OutputType":"frame"}
{"Action":"output","Package":"example/p","Test":"TestParent/child","Output":"    child "}
{"Action":"output","Package":"example/p","Test":"TestParent/child","Output":"error\n"}
{"Action":"fail","Package":"example/p","Test":"TestParent/child"}
{"Action":"fail","Package":"example/p","Test":"TestParent"}
{"Action":"output","Package":"example/p","Output":"panic: cleanup failed\n"}
{"Action":"output","Package":"example/p","Output":"FAIL\texample/p\n"}
{"Action":"fail","Package":"example/p"}
{"Action":"output","Package":"example/p","Test":"TestPassing","Output":"passing chatter\n"}
{"Action":"pass","Package":"example/p","Test":"TestPassing"}
{"Action":"skip","Package":"example/p","Test":"TestSkipped"}
{"Action":"skip","Package":"example/empty"}
{"Action":"build-output","ImportPath":"example/dep [example/dep.test]","Output":"dep.go:5: undefined: broken\n"}
{"Action":"fail","Package":"example/dep","FailedBuild":"example/dep [example/dep.test]"}
raw go diagnostic
`)
	result := stageResult{diagnostics: diagnosticReport{limit: 40}}
	if err := result.readTestLogs(log, strings.NewReader("external diagnostic\n")); err != nil {
		t.Fatal(err)
	}
	if !result.failed || result.stats != (testStats{passed: 1, skipped: 1}) {
		t.Fatalf("got failure=%v and stats=%+v", result.failed, result.stats)
	}
	got := strings.Join(result.diagnostics.lines, "\n")
	for _, want := range []string{
		"external diagnostic",
		"--- FAIL: TestParent (example/p)",
		"parent error",
		"--- FAIL: TestParent/child (example/p)",
		"child error",
		"panic: cleanup failed",
		"--- FAIL: build example/dep [example/dep.test]",
		"dep.go:5: undefined: broken",
		"raw go diagnostic",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"passing chatter", "=== RUN", "FAIL\texample/p"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}
}

func TestTestLogDetectsStandaloneBuildFailure(t *testing.T) {
	log := strings.NewReader(`{"Action":"build-output","ImportPath":"example/dep","Output":"compiler error\n"}
{"Action":"build-fail","ImportPath":"example/dep"}
`)
	result := stageResult{diagnostics: diagnosticReport{limit: 40}}
	if err := result.readTestLogs(log, strings.NewReader("")); err != nil {
		t.Fatal(err)
	}
	if !result.failed || !strings.Contains(strings.Join(result.diagnostics.lines, "\n"), "compiler error") {
		t.Fatalf("got failure=%v and diagnostics=%v", result.failed, result.diagnostics.lines)
	}
}

func TestDiagnosticsLimitAndLongLine(t *testing.T) {
	longLine := strings.Repeat("x", 2*diagnosticLineBytes)
	log := strings.NewReader(longLine + "\nsecond\nthird")
	for _, limit := range []int{0, 2} {
		report := diagnosticReport{limit: limit}
		if err := report.read(log); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := report.print(&out); err != nil {
			t.Fatal(err)
		}
		switch limit {
		case 0:
			if out.Len() != 0 {
				t.Fatalf("zero limit produced %q", out.String())
			}
		case 2:
			if len(report.lines) != 2 || !strings.HasSuffix(report.lines[0], "…") || report.lines[1] != "second" ||
				!strings.HasSuffix(out.String(), "... diagnostics truncated\n") {
				t.Fatalf("unexpected report of %d lines and %d bytes", len(report.lines), out.Len())
			}
		}
	}
}
