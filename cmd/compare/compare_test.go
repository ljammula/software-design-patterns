package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fakeRunner struct {
	out map[string]string
	err error
}

func (f fakeRunner) Compare(id string) ([]byte, error) { return []byte(f.out[id]), f.err }

type fakeStore struct {
	files  map[string]string
	writes []string
}

func (s *fakeStore) Read(id string) ([]byte, error) {
	v, ok := s.files[id]
	if !ok {
		return nil, errors.New("missing")
	}
	return []byte(v), nil
}

func (s *fakeStore) Write(id string, data []byte) error {
	s.files[id] = string(data)
	s.writes = append(s.writes, id)
	return nil
}

func TestUpdateWritesOnlyChangedFiles(t *testing.T) {
	r := fakeRunner{out: map[string]string{"a": "1", "b": "2", "c": "3"}}
	s := &fakeStore{files: map[string]string{"a": "1", "b": "old"}}
	stale, err := update([]string{"a", "b", "c"}, r, s, false)
	if err != nil || !slices.Equal(stale, []string{"b", "c"}) || !slices.Equal(s.writes, []string{"b", "c"}) {
		t.Fatalf("stale %v writes %v err %v", stale, s.writes, err)
	}
	if s.files["b"] != "2" || s.files["c"] != "3" {
		t.Fatalf("files %v", s.files)
	}
}

func TestCheckWritesNothingAndNamesStaleFiles(t *testing.T) {
	r := fakeRunner{out: map[string]string{"a": "1", "b": "2"}}
	s := &fakeStore{files: map[string]string{"a": "1", "b": "old"}}
	stale, err := update([]string{"a", "b"}, r, s, true)
	if err != nil || !slices.Equal(stale, []string{"b"}) || len(s.writes) != 0 {
		t.Fatalf("stale %v writes %v err %v", stale, s.writes, err)
	}
}

func TestUpdateStopsOnRunnerError(t *testing.T) {
	s := &fakeStore{files: map[string]string{}}
	if _, err := update([]string{"a"}, fakeRunner{err: errors.New("boom")}, s, false); err == nil || len(s.writes) != 0 {
		t.Fatalf("err %v writes %v", err, s.writes)
	}
}

func TestChooseRejectsUnknownIds(t *testing.T) {
	known := []string{"a", "b"}
	if got, err := choose(known, nil); err != nil || !slices.Equal(got, known) {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := choose(known, []string{"zz"}); err == nil {
		t.Fatal("unknown id accepted")
	}
}

func TestChooseFailsWhenNothingIsChosen(t *testing.T) {
	if _, err := choose(nil, nil); err == nil {
		t.Fatal("an empty choice was accepted")
	}
}

func TestOrphansAreResultsWithoutCompareGo(t *testing.T) {
	got := orphans([]string{"a"}, []string{"a", "z"})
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

func TestRunFromADirectoryWithoutGoModFails(t *testing.T) {
	if code := run(nil, t.TempDir()); code == 0 {
		t.Fatal("exit 0 with no module")
	}
}

func TestRunFailsWhenNoPatternHasACompareGo(t *testing.T) {
	root := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/example.go": "package main"})
	if code := run(nil, root); code == 0 {
		t.Fatal("exit 0 with nothing to compare")
	}
	if code := run([]string{"-check"}, filepath.Join(root, "patterns", "a")); code == 0 {
		t.Fatal("exit 0 from a subfolder with nothing to compare")
	}
}

func TestRunFailsOnAResultsFileWithoutCompareGo(t *testing.T) {
	root := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/results.json": "{}"})
	if code := run([]string{"-check"}, root); code == 0 {
		t.Fatal("orphan results.json accepted")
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

func TestSetupErrorsExit2(t *testing.T) {
	noMod := t.TempDir()
	noCompare := tempModule(t, map[string]string{"go.mod": "module m\n"})
	orphan := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/results.json": "{}"})
	oneKnown := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/compare.go": "package main"})
	cases := []struct {
		name  string
		args  []string
		start string
	}{
		{"no go.mod", nil, noMod},
		{"nothing to compare", nil, noCompare},
		{"orphan results", nil, orphan},
		{"orphan results with -check", []string{"-check"}, orphan},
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
		"go.mod": "module m\n", "patterns/a/compare.go": "package main", "patterns/z/results.json": "{}"})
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

func TestComparisonFailureExits1(t *testing.T) {
	root := tempModule(t, map[string]string{"go.mod": "module m\n", "patterns/a/compare.go": "package main"})
	// the folder holds no runnable package, so the subprocess fails: a failure, not a setup error
	if code := run(nil, root); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
}
