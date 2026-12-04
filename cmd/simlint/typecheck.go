package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

// typeChecker type-checks packages whose imports resolve from disk. It reads files from the disk
// directory root, never from the current directory: module-local imports are loaded from root
// itself and the standard library comes from the source importer. Its tests are integration tests.
type typeChecker struct {
	root    string
	modPath string
	std     types.Importer
	fset    *token.FileSet
	cache   map[string]*types.Package
	loading map[string]bool
}

func newTypeChecker(fsys fs.FS, root string) (*typeChecker, error) {
	if _, err := fs.Stat(fsys, "go.mod"); err != nil {
		return nil, fmt.Errorf("type-checking needs go.mod: %w", err)
	}
	modPath := modulePath(fsys)
	if modPath == "" {
		return nil, errors.New("go.mod has no module line")
	}
	fset := token.NewFileSet()
	return &typeChecker{
		root: root, modPath: modPath, fset: fset,
		std:     importer.ForCompiler(fset, "source", nil),
		cache:   map[string]*types.Package{},
		loading: map[string]bool{},
	}, nil
}

// Import implements types.Importer.
func (t *typeChecker) Import(importPath string) (*types.Package, error) {
	if importPath != t.modPath && !strings.HasPrefix(importPath, t.modPath+"/") {
		return t.std.Import(importPath)
	}
	if p, ok := t.cache[importPath]; ok {
		return p, nil
	}
	if t.loading[importPath] {
		return nil, fmt.Errorf("import cycle through %s", importPath)
	}
	t.loading[importPath] = true
	defer delete(t.loading, importPath)
	dir := filepath.Join(t.root, filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(importPath, t.modPath), "/")))
	bp, err := build.Default.ImportDir(dir, 0)
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, name := range bp.GoFiles {
		f, err := parser.ParseFile(t.fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	conf := types.Config{Importer: t, Error: func(error) {}}
	p, _ := conf.Check(importPath, t.fset, files, nil)
	t.cache[importPath] = p
	return p, nil
}

// check type-checks one package and records every type error as a "typecheck" finding.
func (t *typeChecker) check(p *pkg) {
	p.Info = &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	files := t.buildFiles(p)
	conf := types.Config{Importer: t, Error: func(err error) { p.TypeErrors = append(p.TypeErrors, t.finding(p, err)) }}
	_, _ = conf.Check(t.modPath+"/"+p.Dir, p.Fset, files, p.Info)
}

func (t *typeChecker) finding(p *pkg, err error) Finding {
	var te types.Error
	if !errors.As(err, &te) {
		return Finding{File: p.Dir, Line: 0, Rule: "typecheck", Message: err.Error()}
	}
	pos := te.Fset.Position(te.Pos)
	rel, relErr := filepath.Rel(t.root, pos.Filename)
	if relErr != nil {
		rel = pos.Filename
	}
	return Finding{File: filepath.ToSlash(rel), Line: pos.Line, Rule: "typecheck", Message: te.Msg}
}

// modulePath is the module path of the go.mod in fsys, "" when there is none. A trailing // comment
// and quotes are removed.
func modulePath(fsys fs.FS) string {
	mod, err := fs.ReadFile(fsys, "go.mod")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(mod), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			rest, _, _ = strings.Cut(rest, "//")
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

// buildFiles are the package's files that the current build would compile: files excluded by build
// constraints (//go:build ignore, other platforms) are left out so they cannot redeclare names.
// In-package _test.go files that match are kept, as the go tool compiles them with the package.
func (t *typeChecker) buildFiles(p *pkg) []*ast.File {
	var files []*ast.File
	for _, f := range p.Files {
		dir := filepath.Join(t.root, filepath.FromSlash(path.Dir(f.Rel)))
		if ok, err := build.Default.MatchFile(dir, path.Base(f.Rel)); err == nil && ok {
			files = append(files, f.Node)
		}
	}
	return files
}
