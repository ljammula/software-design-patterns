package main

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// scenarios are the runs every pattern records: the example's two arms.
var scenarios = []string{"without", "with"}

// Runner produces one pattern's trace for one scenario.
type Runner interface {
	Trace(id, scenario string) ([]byte, error)
}

// Store reads and writes each pattern's committed trace files.
type Store interface {
	Read(id, scenario string) ([]byte, error)
	Write(id, scenario string, data []byte) error
}

// file names one trace file.
type file struct{ id, scenario string }

// update records every scenario of every id and writes its trace file. In check mode it writes
// nothing and returns the files that are missing or differ.
func update(ids []string, r Runner, s Store, check bool) ([]file, error) {
	var stale []file
	for _, id := range ids {
		for _, sc := range scenarios {
			f := file{id, sc}
			got, err := r.Trace(id, sc)
			if err != nil {
				return stale, fmt.Errorf("%s: %w", id, err)
			}
			have, readErr := s.Read(id, sc)
			if readErr == nil && bytes.Equal(have, got) {
				continue
			}
			stale = append(stale, f)
			if check {
				continue
			}
			if err := s.Write(id, sc, got); err != nil {
				return stale, fmt.Errorf("%s: %w", id, err)
			}
		}
	}
	return stale, nil
}

// choose returns the requested ids, or every known id when none are requested.
func choose(known, requested []string) ([]string, error) {
	if len(requested) == 0 {
		if len(known) == 0 {
			return nil, errors.New("no pattern has a trace.go")
		}
		return known, nil
	}
	for _, id := range requested {
		if !slices.Contains(known, id) {
			return nil, fmt.Errorf("%s has no trace.go", id)
		}
	}
	return requested, nil
}

// orphans lists the ids that have a trace file but no trace.go. Each file name is
// patterns/<id>/trace-<scenario>.json, as the glob returns it.
func orphans(withTracer, traceFiles []string) []string {
	var out []string
	for _, id := range traceFiles {
		if !slices.Contains(withTracer, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (f file) name() string { return "trace-" + f.scenario + ".json" }

func (f file) shown() string { return strings.Join([]string{patternsDir, f.id, f.name()}, "/") }

// strays lists the trace files whose scenario is not one of the recorded scenarios.
func strays(files []string) []string {
	var out []string
	for _, f := range files {
		base := filepath.Base(f)
		if !slices.ContainsFunc(scenarios, func(sc string) bool { return base == (file{scenario: sc}).name() }) {
			out = append(out, filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(f)), base)))
		}
	}
	return out
}
