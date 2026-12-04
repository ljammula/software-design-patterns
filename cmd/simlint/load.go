package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// sourceFile is a parsed Go file and its path relative to the module root.
type sourceFile struct {
	Rel  string
	Node *ast.File
}

// pkg is the files of one package clause in one directory, with type information.
type pkg struct {
	Dir        string // relative to the module root, slash separated
	Name       string
	Files      []sourceFile
	Fset       *token.FileSet
	Info       *types.Info // nil when the package was not type-checked
	TypeErrors []Finding
}

// deterministic reports whether the determinism rules apply: the package lives under sim/ or patterns/.
func (p *pkg) deterministic() bool {
	return underDir(p.Dir, "sim") || underDir(p.Dir, "patterns")
}

func underDir(dir, top string) bool {
	return dir == top || strings.HasPrefix(dir, top+"/")
}

func skipDir(name string) bool {
	return name == "vendor" || name == "testdata" || name == "bin" || name == "__pycache__" ||
		(strings.HasPrefix(name, ".") && name != ".")
}

// goFilesByDir returns the .go files of each directory of the module, keyed by relative directory.
func goFilesByDir(fsys fs.FS) (map[string][]string, error) {
	byDir := map[string][]string{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != "." && skipDir(d.Name()) {
			return fs.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".go") {
			byDir[path.Dir(p)] = append(byDir[path.Dir(p)], p)
		}
		return nil
	})
	return byDir, err
}

// loadPackages parses every package of the module and, when diskRoot is set, type-checks those under
// sim/ and patterns/. A type error there is a finding: the check fails closed.
func loadPackages(fsys fs.FS, diskRoot string) ([]*pkg, error) {
	byDir, err := goFilesByDir(fsys)
	if err != nil {
		return nil, err
	}
	var tc *typeChecker
	if diskRoot != "" {
		if tc, err = newTypeChecker(fsys, diskRoot); err != nil {
			return nil, err
		}
	}
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	var out []*pkg
	for _, dir := range dirs {
		pkgs, err := parseDir(fsys, diskRoot, dir, byDir[dir])
		if err != nil {
			return nil, err
		}
		for _, p := range pkgs {
			if tc != nil && p.deterministic() {
				tc.check(p)
			}
		}
		out = append(out, pkgs...)
	}
	return out, nil
}

func parseDir(fsys fs.FS, diskRoot, dir string, rels []string) ([]*pkg, error) {
	sort.Strings(rels)
	fset := token.NewFileSet()
	byName := map[string]*pkg{}
	var order []string
	for _, rel := range rels {
		src, err := fs.ReadFile(fsys, rel)
		if err != nil {
			return nil, err
		}
		name := rel
		if diskRoot != "" {
			name = filepath.Join(diskRoot, filepath.FromSlash(rel))
		}
		node, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			return nil, err
		}
		p := byName[node.Name.Name]
		if p == nil {
			p = &pkg{Dir: dir, Name: node.Name.Name, Fset: fset}
			byName[node.Name.Name] = p
			order = append(order, node.Name.Name)
		}
		p.Files = append(p.Files, sourceFile{Rel: rel, Node: node})
	}
	out := make([]*pkg, 0, len(order))
	for _, name := range order {
		out = append(out, byName[name])
	}
	return out, nil
}

// relFile maps a file name known to the package's FileSet back to its module-relative path.
func (p *pkg) relFile(filename string) string {
	for _, f := range p.Files {
		if p.Fset.Position(f.Node.Pos()).Filename == filename {
			return f.Rel
		}
	}
	return filename
}
