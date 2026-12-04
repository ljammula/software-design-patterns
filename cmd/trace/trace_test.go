package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fakeRunner struct {
	out map[string]string // keyed id/scenario
	err error
}

func (f fakeRunner) Trace(id, scenario string) ([]byte, error) {
	return []byte(f.out[id+"/"+scenario]), f.err
}

type fakeStore struct {
	files  map[string]string
	writes []string
}

func (s *fakeStore) Read(id, scenario string) ([]byte, error) {
	v, ok := s.files[id+"/"+scenario]
	if !ok {
		return nil, errors.New("missing")
	}
	return []byte(v), nil
}

func (s *fakeStore) Write(id, scenario string, data []byte) error {
	s.files[id+"/"+scenario] = string(data)
	s.writes = append(s.writes, id+"/"+scenario)
	return nil
}

func TestUpdateWritesOnlyChangedFiles(t *testing.T) {
	r := fakeRunner{out: map[string]string{"a/without": "1", "a/with": "2", "b/without": "3", "b/with": "4"}}
	s := &fakeStore{files: map[string]string{"a/without": "1", "a/with": "old"}}
	stale, err := update([]string{"a", "b"}, r, s, false)
	want := []file{{"a", "with"}, {"b", "without"}, {"b", "with"}}
	if err != nil || !slices.Equal(stale, want) || len(s.writes) != 3 || s.files["a/with"] != "2" {
		t.Fatalf("stale %v writes %v err %v", stale, s.writes, err)
	}
}

func TestCheckWritesNothingAndNamesStaleFiles(t *testing.T) {
	r := fakeRunner{out: map[string]string{"a/without": "1", "a/with": "2"}}
	s := &fakeStore{files: map[string]string{"a/without": "1", "a/with": "old"}}
	stale, err := update([]string{"a"}, r, s, true)
	if err != nil || len(stale) != 1 || stale[0].shown() != "patterns/a/trace-with.json" || len(s.writes) != 0 {
		t.Fatalf("stale %v writes %v err %v", stale, s.writes, err)
	}
}

func TestUpdateStopsOnRunnerError(t *testing.T) {
	s := &fakeStore{files: map[string]string{}}
	if _, err := update([]string{"a"}, fakeRunner{err: errors.New("boom")}, s, false); err == nil || len(s.writes) != 0 {
		t.Fatalf("err %v writes %v", err, s.writes)
	}
}

func TestChooseRejectsUnknownIdsAndEmptyChoice(t *testing.T) {
	known := []string{"a", "b"}
	if got, err := choose(known, nil); err != nil || !slices.Equal(got, known) {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := choose(known, []string{"zz"}); err == nil {
		t.Fatal("unknown id accepted")
	}
	if _, err := choose(nil, nil); err == nil {
		t.Fatal("an empty choice was accepted")
	}
}

func TestOrphansAreTraceFilesWithoutTraceGo(t *testing.T) {
	got := orphans([]string{"a"}, []string{"a", "z", "z"})
	if !slices.Equal(got, []string{"z"}) {
		t.Fatalf("%v", got)
	}
}

func tempModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestSetupErrorsExit2(t *testing.T) {
	noMod := t.TempDir()
	noTracer := tempModule(t, map[string]string{"go.mod": "module m\n"})
	orphan := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/trace-with.json": "{}"})
	oneKnown := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/trace.go": "package main"})
	cases := []struct {
		name  string
		args  []string
		start string
	}{
		{"no go.mod", nil, noMod},
		{"nothing to trace", nil, noTracer},
		{"orphan trace file", nil, orphan},
		{"orphan trace file with -check", []string{"-check"}, orphan},
		{"unknown id", []string{"zz"}, oneKnown},
		{"bad flag", []string{"-nope"}, oneKnown},
	}
	for _, tc := range cases {
		if code := run(tc.args, tc.start); code != 2 {
			t.Errorf("%s: exit %d, want 2", tc.name, code)
		}
	}
}

func TestOrphanCheckSkippedWhenIdsAreNamedWithoutCheck(t *testing.T) {
	root := tempModule(t, map[string]string{
		"go.mod": "module m\n", "patterns/a/trace.go": "package main", "patterns/z/trace-with.json": "{}"})
	if _, ids, err := setup([]string{"a"}, root, false); err != nil || !slices.Equal(ids, []string{"a"}) {
		t.Fatalf("%v %v", ids, err)
	}
	if _, _, err := setup([]string{"a"}, root, true); err == nil {
		t.Fatal("-check ignored the orphan")
	}
	if _, _, err := setup(nil, root, false); err == nil {
		t.Fatal("all-patterns run ignored the orphan")
	}
}

func TestTraceFailureExits1(t *testing.T) {
	root := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/trace.go": "package main"})
	// the folder holds no runnable package, so the subprocess fails: a failure, not a setup error
	if code := run(nil, root); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
}

func TestFindRootWalksUp(t *testing.T) {
	root := tempModule(t, map[string]string{"go.mod": "module m\n", "x/y/f.txt": ""})
	got, err := findRoot(filepath.Join(root, "x", "y"))
	want, _ := filepath.EvalSymlinks(root)
	gotReal, _ := filepath.EvalSymlinks(got)
	if err != nil || gotReal != want {
		t.Fatalf("%q %v, want %q", got, err, want)
	}
}

func TestStraysAreTraceFilesOfOtherScenarios(t *testing.T) {
	got := strays([]string{"/r/patterns/a/trace-with.json", "/r/patterns/a/trace-without.json", "/r/patterns/a/trace-partition.json"})
	if !slices.Equal(got, []string{"a/trace-partition.json"}) {
		t.Fatalf("%v", got)
	}
}

func TestStrayTraceFileFailsSetupWhenCheckedOrAllChosen(t *testing.T) {
	root := tempModule(t, map[string]string{
		"go.mod": "module m\n", "patterns/a/trace.go": "package main", "patterns/a/trace-extra.json": "{}"})
	if code := run([]string{"-check"}, root); code != 2 {
		t.Fatalf("-check exit %d, want 2", code)
	}
	if code := run(nil, root); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
