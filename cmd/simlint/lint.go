package main

import (
	"fmt"
	"io/fs"
	"sort"
)

// Finding is one rule violation.
type Finding struct {
	File    string // path relative to the module root, slash separated
	Line    int
	Rule    string
	Message string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", f.File, f.Line, f.Rule, f.Message)
}

// Lint applies the determinism rules to sim/ and patterns/ and the complexity limit to every package.
// fsys holds the module; diskRoot is the module's absolute directory on disk, needed to type-check
// (imports resolve from disk). With diskRoot == "" nothing is type-checked, so the map-range rule
// cannot fire: unit tests of the syntactic rules use that, and type-aware tests use a real directory.
func Lint(fsys fs.FS, diskRoot string) ([]Finding, error) {
	pkgs, err := loadPackages(fsys, diskRoot)
	if err != nil {
		return nil, err
	}
	modPath := modulePath(fsys)
	var out []Finding
	for _, p := range pkgs {
		out = append(out, checkComplexity(p)...)
		out = append(out, p.TypeErrors...)
		if p.deterministic() {
			out = append(out, checkDeterminism(p, modPath)...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}
