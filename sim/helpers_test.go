package sim

import (
	"flag"
	"fmt"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

// recorder is a node handler that notes what it received and when.
type recorder struct {
	w        *World
	name     string
	got      []string
	restarts int
}

func (r *recorder) Receive(from string, msg any) {
	r.got = append(r.got, itoa(r.w.Now())+":"+from+":"+fmtSprint(msg))
}

func (r *recorder) Restart() { r.restarts++ }

func newWorld(t *testing.T, opts Options, names ...string) (*World, map[string]*recorder) {
	t.Helper()
	w := NewWorld(1, opts)
	recs := map[string]*recorder{}
	for _, n := range names {
		r := &recorder{w: w, name: n}
		recs[n] = r
		w.AddNode(n, r)
	}
	return w, recs
}

func kinds(l *Log, kind string) []Event {
	var out []Event
	for _, e := range l.Events() {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := "testdata/" + name
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Fatalf("%s differs from the pinned log:\n--- got\n%s--- want\n%s", name, got, want)
	}
}

func fmtSprint(m any) string { return fmt.Sprint(m) }
