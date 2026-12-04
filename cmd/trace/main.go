// Command trace writes patterns/<id>/trace-<scenario>.json for every pattern that has a trace.go.
// Usage: go run ./cmd/trace [-check] [ids...]. It works from the module root (the nearest folder
// above the current one with a go.mod). With -check nothing is written and the exit status is 1
// when any trace file is stale. Exit status: 0 fresh or written, 1 stale (with -check) or a trace
// failed, 2 a setup error: no go.mod, a bad id or flag, nothing to trace, or (when every pattern is
// chosen, or with -check) a trace file without a trace.go.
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

func (r execRunner) Trace(id, scenario string) ([]byte, error) {
	cmd := exec.Command("go", "run", "./"+patternsDir+"/"+id, "trace", scenario)
	cmd.Dir = r.root
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go run: %s: %w: %s", scenario, err, errs.String())
	}
	return out.Bytes(), nil
}

type diskStore struct{ root string }

func (s diskStore) path(id, scenario string) string {
	return filepath.Join(s.root, patternsDir, id, file{id, scenario}.name())
}

func (s diskStore) Read(id, scenario string) ([]byte, error) {
	return os.ReadFile(s.path(id, scenario))
}

func (s diskStore) Write(id, scenario string, data []byte) error {
	return os.WriteFile(s.path(id, scenario), data, 0o644)
}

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

// filesIn lists the files under patterns/*/ that match the glob.
func filesIn(root, glob string) ([]string, error) {
	return filepath.Glob(filepath.Join(root, patternsDir, "*", glob))
}

// idsOf is the pattern id of each file, one entry per file.
func idsOf(files []string) []string {
	ids := make([]string, len(files))
	for i, f := range files {
		ids[i] = filepath.Base(filepath.Dir(f))
	}
	return ids
}

func main() {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "trace:", err)
		os.Exit(2)
	}
	os.Exit(run(os.Args[1:], wd))
}

func run(args []string, start string) int {
	fs := flag.NewFlagSet("trace", flag.ContinueOnError)
	check := fs.Bool("check", false, "write nothing; exit 1 naming each stale trace file")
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
	tracers, err := filesIn(root, "trace.go")
	if err != nil {
		return "", nil, err
	}
	known := idsOf(tracers)
	if len(requested) == 0 || check {
		if err := checkFiles(root, known); err != nil {
			return "", nil, err
		}
	}
	ids, err := choose(known, requested)
	return root, ids, err
}

// checkFiles fails for a trace file whose pattern has no trace.go, and for one whose scenario is not recorded.
func checkFiles(root string, known []string) error {
	files, err := filesIn(root, "trace-*.json")
	if err != nil {
		return err
	}
	if lost := orphans(known, idsOf(files)); len(lost) > 0 {
		return fmt.Errorf("trace file without trace.go: %v", lost)
	}
	if odd := strays(files); len(odd) > 0 {
		return fmt.Errorf("trace file for a scenario other than %v: %v", scenarios, odd)
	}
	return nil
}

func fail(code int, err error) int {
	fmt.Fprintln(os.Stderr, "trace:", err)
	return code
}

func report(ids []string, root string, check bool) int {
	stale, err := update(ids, execRunner{root}, diskStore{root}, check)
	if err != nil {
		return fail(exitFailed, err)
	}
	for _, f := range stale {
		if check {
			fmt.Fprintf(os.Stderr, "stale: %s\n", f.shown())
		} else {
			fmt.Printf("wrote %s\n", f.shown())
		}
	}
	if check && len(stale) > 0 {
		return exitFailed
	}
	return 0
}
