// Command compare writes patterns/<id>/results.json for every pattern that has a compare.go.
// Usage: go run ./cmd/compare [-check] [ids...]. It works from the module root (the nearest
// folder above the current one with a go.mod). With -check nothing is written and the exit
// status is 1 when any results file is stale. Exit status: 0 fresh or written, 1 stale (with
// -check) or a comparison failed, 2 a setup error: no go.mod, a bad id or flag, nothing to
// compare, or (when every pattern is chosen, or with -check) a results.json without a compare.go.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	patternsDir = "patterns"
	exitFailed  = 1
	exitSetup   = 2
)

type execRunner struct{ root string }

func (r execRunner) Compare(id string) ([]byte, error) {
	cmd := exec.Command("go", "run", "./"+patternsDir+"/"+id, "compare")
	cmd.Dir = r.root
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go run: %w: %s", err, errs.String())
	}
	return out.Bytes(), nil
}

type diskStore struct{ root string }

func (s diskStore) path(id string) string {
	return filepath.Join(s.root, patternsDir, id, "results.json")
}

// shown is the path as printed: relative to the module root.
func (s diskStore) shown(id string) string {
	return filepath.ToSlash(filepath.Join(patternsDir, id, "results.json"))
}

func (s diskStore) Read(id string) ([]byte, error) { return os.ReadFile(s.path(id)) }

func (s diskStore) Write(id string, data []byte) error { return os.WriteFile(s.path(id), data, 0o644) }

// findRoot walks up from start to the folder that holds go.mod.
func findRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above " + start)
		}
		dir = parent
	}
}

// foldersWith lists the pattern ids whose folder holds the named file, sorted by Glob.
func foldersWith(root, name string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, patternsDir, "*", name))
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(files))
	for i, f := range files {
		ids[i] = filepath.Base(filepath.Dir(f))
	}
	return ids, nil
}

func main() {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		os.Exit(2)
	}
	os.Exit(run(os.Args[1:], wd))
}

func run(args []string, start string) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	check := fs.Bool("check", false, "write nothing; exit 1 naming each stale results file")
	if err := fs.Parse(args); err != nil {
		return exitSetup
	}
	root, ids, err := setup(fs.Args(), start, *check)
	if err != nil {
		return fail(exitSetup, err)
	}
	return report(ids, root, *check)
}

// setup finds the module root and the ids to run. The orphan check covers every pattern, so it
// runs when no ids are named or in check mode.
func setup(requested []string, start string, check bool) (string, []string, error) {
	root, err := findRoot(start)
	if err != nil {
		return "", nil, err
	}
	known, err := foldersWith(root, "compare.go")
	if err != nil {
		return "", nil, err
	}
	if len(requested) == 0 || check {
		withResults, err := foldersWith(root, "results.json")
		if err != nil {
			return "", nil, err
		}
		if lost := orphans(known, withResults); len(lost) > 0 {
			return "", nil, fmt.Errorf("results.json without compare.go: %v", lost)
		}
	}
	ids, err := choose(known, requested)
	return root, ids, err
}

func fail(code int, err error) int {
	fmt.Fprintln(os.Stderr, "compare:", err)
	return code
}

func report(ids []string, root string, check bool) int {
	store := diskStore{root}
	stale, err := update(ids, execRunner{root}, store, check)
	if err != nil {
		return fail(exitFailed, err)
	}
	for _, id := range stale {
		if check {
			fmt.Fprintf(os.Stderr, "stale: %s\n", store.shown(id))
		} else {
			fmt.Printf("wrote %s\n", store.shown(id))
		}
	}
	if check && len(stale) > 0 {
		return exitFailed
	}
	return 0
}
