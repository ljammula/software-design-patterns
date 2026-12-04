// Package patterncli is the command line every pattern's main.go shares.
package patterncli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
	"github.com/ljammula/software-design-patterns/sim/trace"
)

// Pattern is what a pattern's main package provides.
type Pattern interface {
	// Example returns the full standard output of the pattern's example.
	Example() string
}

// Comparer is implemented by a pattern that has a comparison against its absence.
type Comparer interface {
	Comparison() compare.Spec
}

// TraceRun is one recorded run: the world after Run, and what the trace says about it.
type TraceRun struct {
	Pattern  string // the pattern's folder name under patterns/
	Scenario string
	Seed     uint64
	World    *sim.World
	Stdout   string // the part of the example's output that describes this run
	Outcome  string // one line: what the run came to
}

// Tracer is implemented by a pattern that records step traces of its runs.
type Tracer interface {
	Traces() []TraceRun
}

// Folder reads a pattern's folder, so a trace can pin the example's source and read its filter.
type Folder interface {
	// SourceFiles returns the contents of the non-test .go files of patterns/<id>, in name order.
	SourceFiles(id string) ([]trace.File, error)
	// PatternJSON returns the contents of patterns/<id>/pattern.json.
	PatternJSON(id string) ([]byte, error)
}

type writer interface {
	Write(p []byte) (int, error)
}

// Main runs the pattern from the module root: no argument prints its example, "compare" prints its
// comparison as JSON (exit 2 when it has none), "trace <scenario>" prints that run's trace as JSON
// (exit 2 for a pattern without traces or an unknown scenario); any other argument is an unknown
// command (exit 2).
func Main(p Pattern) {
	os.Exit(run(p, os.Args[1:], os.Stdout, os.Stderr, diskFolder{}))
}

func run(p Pattern, args []string, out, errw writer, f Folder) int {
	switch {
	case len(args) == 0:
		return emit(out, errw, []byte(p.Example()))
	case args[0] == "compare" && len(args) == 1:
		return runCompare(p, out, errw)
	case args[0] == "trace" && len(args) == 2:
		return runTrace(p, args[1], out, errw, f)
	}
	fmt.Fprintf(errw, "unknown command %s\n", args[0])
	return 2
}

func runCompare(p Pattern, out, errw writer) int {
	c, ok := p.(Comparer)
	if !ok {
		fmt.Fprintln(errw, "this pattern has no comparison")
		return 2
	}
	report, err := compare.Results(c.Comparison())
	if err != nil {
		fmt.Fprintln(errw, err)
		return 1
	}
	b, err := report.JSON()
	if err != nil {
		fmt.Fprintln(errw, err)
		return 1
	}
	return emit(out, errw, b)
}

func runTrace(p Pattern, scenario string, out, errw writer, f Folder) int {
	t, ok := p.(Tracer)
	if !ok {
		fmt.Fprintln(errw, "this pattern has no traces")
		return 2
	}
	for _, r := range t.Traces() {
		if r.Scenario != scenario {
			continue
		}
		b, err := buildTrace(r, f)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 1
		}
		return emit(out, errw, b)
	}
	fmt.Fprintf(errw, "unknown scenario %s\n", scenario)
	return 2
}

func buildTrace(r TraceRun, f Folder) ([]byte, error) {
	files, err := f.SourceFiles(r.Pattern)
	if err != nil {
		return nil, err
	}
	raw, err := f.PatternJSON(r.Pattern)
	if err != nil {
		return nil, err
	}
	opts, err := traceOptions(raw)
	if err != nil {
		return nil, fmt.Errorf("%s pattern.json: %w", r.Pattern, err)
	}
	meta := trace.Meta{
		Pattern: r.Pattern, Scenario: r.Scenario, Seed: r.Seed, SHA: trace.ExampleSHA(files),
		Stdout: r.Stdout, Outcome: r.Outcome,
	}
	return trace.Build(meta, r.World.Log.Events(), opts)
}

// traceOptions reads example.trace_filter and example.trace_window from a pattern.json; both are optional.
func traceOptions(raw []byte) (trace.Options, error) {
	var doc struct {
		Example struct {
			TraceFilter []string `json:"trace_filter"`
			TraceWindow []int64  `json:"trace_window"`
		} `json:"example"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return trace.Options{}, err
	}
	opts := trace.Options{Kinds: doc.Example.TraceFilter, Window: doc.Example.TraceWindow}
	return opts, opts.Validate()
}

// diskFolder reads patterns/<id> relative to the current folder, which is the module root.
type diskFolder struct{}

func (diskFolder) dir(id string) string { return "patterns/" + id }

func (d diskFolder) PatternJSON(id string) ([]byte, error) {
	return os.ReadFile(d.dir(id) + "/pattern.json")
}

func (d diskFolder) SourceFiles(id string) ([]trace.File, error) {
	entries, err := os.ReadDir(d.dir(id))
	if err != nil {
		return nil, err
	}
	var files []trace.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(d.dir(id) + "/" + name)
		if err != nil {
			return nil, err
		}
		files = append(files, trace.File{Name: name, Data: b})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no .go files in %s", d.dir(id))
	}
	return files, nil
}

// emit writes b to out; a failed write is reported on errw and is exit status 1.
func emit(out, errw writer, b []byte) int {
	if _, err := out.Write(b); err != nil {
		fmt.Fprintln(errw, "write failed:", err)
		return 1
	}
	return 0
}
