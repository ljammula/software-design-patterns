package patterncli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
	"github.com/ljammula/software-design-patterns/sim/trace"
)

type plain struct{}

func (plain) Example() string { return "hello\n" }

type withComparison struct{ plain }

func (withComparison) Comparison() compare.Spec { return compare.Spec{Kind: "nope"} }

func call(p Pattern, args ...string) (int, string, string) {
	var out, errw bytes.Buffer
	code := run(p, args, &out, &errw, fakeFolder{})
	return code, out.String(), errw.String()
}

func TestNoArgumentPrintsExample(t *testing.T) {
	if code, out, _ := call(plain{}); code != 0 || out != "hello\n" {
		t.Fatalf("%d %q", code, out)
	}
}

func TestCompareWithoutComparisonExits2(t *testing.T) {
	code, out, errs := call(plain{}, "compare")
	if code != 2 || out != "" || !strings.Contains(errs, "no comparison") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
}

func TestCompareReportsAnInvalidSpec(t *testing.T) {
	code, _, errs := call(withComparison{}, "compare")
	if code != 1 || !strings.Contains(errs, "unknown kind") {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestUnknownCommandExits2(t *testing.T) {
	if code, _, errs := call(plain{}, "bogus"); code != 2 || !strings.Contains(errs, "unknown command bogus") {
		t.Fatalf("%d %q", code, errs)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestFailedWriteExits1(t *testing.T) {
	var errw bytes.Buffer
	if code := run(plain{}, nil, failingWriter{}, &errw, fakeFolder{}); code != 1 || !strings.Contains(errw.String(), "disk full") {
		t.Fatalf("example: %d %q", code, errw.String())
	}
	errw.Reset()
	good := withReport{}
	if code := run(good, []string{"compare"}, failingWriter{}, &errw, fakeFolder{}); code != 1 || !strings.Contains(errw.String(), "disk full") {
		t.Fatalf("compare: %d %q", code, errw.String())
	}
}

type withReport struct{ plain }

func (withReport) Comparison() compare.Spec {
	return compare.Spec{
		Kind: compare.KindCost, Without: "a", With: "b", Distribution: "d",
		Metrics: []compare.Metric{{Name: "m", Unit: "u", Better: "lower"}},
		Cases:   []compare.Case{{ID: "x", Seed: 1}},
		Run:     func(compare.Case, bool) compare.Arm { return compare.Arm{Correct: true, Values: []int64{1}} },
		Claim:   func(a, b []compare.Arm) (bool, string) { return true, "ok" },
	}
}

type fakeFolder struct{ filter string }

func (fakeFolder) SourceFiles(string) ([]trace.File, error) {
	return []trace.File{{Name: "a.go", Data: []byte("a")}, {Name: "b.go", Data: []byte("b")}}, nil
}

func (f fakeFolder) PatternJSON(string) ([]byte, error) {
	if f.filter == "" {
		return []byte(`{"example": {}}`), nil
	}
	return []byte(`{"example": {"trace_filter": ` + f.filter + `}}`), nil
}

type withTraces struct{ plain }

func (withTraces) Traces() []TraceRun {
	w := sim.NewWorld(1, sim.Options{})
	w.Log.Mark("a", "go")
	w.Log.Result("a", "done", "ok")
	w.Run(10)
	return []TraceRun{{Pattern: "demo", Scenario: "one", Seed: 1, World: w, Stdout: "out\n", Outcome: "fine"}}
}

func traceCall(f Folder, args ...string) (int, string, string) {
	var out, errw bytes.Buffer
	code := run(withTraces{}, args, &out, &errw, f)
	return code, out.String(), errw.String()
}

func TestTracePrintsTheNamedRun(t *testing.T) {
	code, out, errs := traceCall(fakeFolder{}, "trace", "one")
	if code != 0 || errs != "" {
		t.Fatalf("%d %q", code, errs)
	}
	for _, want := range []string{`"pattern": "demo"`, `"scenario": "one"`, `"name": "mark go"`, `"tag": "go"`, `"outcome": "fine"`, `"example_sha256": "`} {
		if !strings.Contains(out, want) {
			t.Errorf("trace lacks %s:\n%s", want, out)
		}
	}
}

func TestTraceFilterKeepsMarksAndNamedKinds(t *testing.T) {
	_, out, _ := traceCall(fakeFolder{filter: `["send"]`}, "trace", "one")
	if strings.Contains(out, "result done") || !strings.Contains(out, "mark go") {
		t.Fatalf("filter ignored:\n%s", out)
	}
}

func TestTraceUnknownScenarioExits2(t *testing.T) {
	if code, _, errs := traceCall(fakeFolder{}, "trace", "nope"); code != 2 || !strings.Contains(errs, "unknown scenario nope") {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestTraceWithoutTracerExits2(t *testing.T) {
	if code, _, errs := call(plain{}, "trace", "one"); code != 2 || !strings.Contains(errs, "no traces") {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestTraceNeedsExactlyOneScenario(t *testing.T) {
	if code, _, _ := traceCall(fakeFolder{}, "trace"); code != 2 {
		t.Fatalf("code %d", code)
	}
}

func TestTraceRejectsAnEmptyFilterNamingThePattern(t *testing.T) {
	code, _, errs := traceCall(fakeFolder{filter: `[]`}, "trace", "one")
	if code != 1 || !strings.Contains(errs, "demo pattern.json") || !strings.Contains(errs, "trace_filter") {
		t.Fatalf("%d %q", code, errs)
	}
}
