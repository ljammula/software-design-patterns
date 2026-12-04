package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"strconv"
	"strings"
)

// allowedImports are the standard-library packages sim/ and patterns/ may import, besides
// module-local packages. Restricted packages are handled in importProblem.
var allowedImports = map[string]bool{
	"fmt": true, "errors": true, "sort": true, "slices": true, "strings": true, "strconv": true,
	"bytes": true, "cmp": true, "container/heap": true, "encoding/json": true, "encoding/binary": true,
	"hash/fnv": true, "crypto/sha256": true, "math/bits": true,
}

const (
	rngImport  = "math/rand/v2"
	rngFile    = "sim/rng.go"
	mapsImport = "maps"
	keysFile   = "sim/keys.go"
	simDir     = "sim"
	sortedKeys = "SortedKeys"
)

// checkDeterminism applies the determinism rules to one package under sim/ or patterns/.
// modPath is the module path, so module-local imports are allowed.
func checkDeterminism(p *pkg, modPath string) []Finding {
	var out []Finding
	for _, f := range p.Files {
		add := func(pos token.Pos, rule, msg string) {
			out = append(out, Finding{File: f.Rel, Line: p.Fset.Position(pos).Line, Rule: rule, Message: msg})
		}
		checkImports(f, modPath, add)
		checkMapsSelectors(f, add)
		ast.Inspect(f.Node, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			checkNode(p, n, enclosingSortedKeys(p, f.Node, n), add)
			return true
		})
	}
	return append(out, checkTypedFloats(p)...)
}

type reporter func(pos token.Pos, rule, msg string)

func checkImports(f sourceFile, modPath string, add reporter) {
	for _, imp := range f.Node.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if why := importProblem(f.Rel, p, modPath); why != "" {
			add(imp.Pos(), "import", "import of "+strconv.Quote(p)+" "+why)
		}
	}
}

// importProblem is "" when file rel may import p, else the reason it may not.
func importProblem(rel, p, modPath string) string {
	switch {
	case modPath != "" && (p == modPath || strings.HasPrefix(p, modPath+"/")):
		return ""
	case allowedImports[p]:
		return ""
	case (p == "testing" || p == "flag" || p == "os") && strings.HasSuffix(rel, "_test.go"):
		return "" // tests read and rewrite their golden files
	case p == "os":
		return restricted(path.Base(rel) == "main.go", "only in files named main.go")
	case p == rngImport:
		return restricted(rel == rngFile, "only in "+rngFile)
	case p == mapsImport:
		return restricted(rel == keysFile, "only in "+keysFile+", inside func "+sortedKeys)
	}
	return "is not on the allowlist for sim/ and patterns/"
}

func restricted(ok bool, rule string) string {
	if ok {
		return ""
	}
	return "is allowed " + rule
}

// checkMapsSelectors requires every use of the maps package in sim/keys.go to sit inside func SortedKeys.
func checkMapsSelectors(f sourceFile, add reporter) {
	if f.Rel != keysFile {
		return
	}
	name := importName(f.Node, mapsImport)
	if name == "" {
		return
	}
	for _, d := range f.Node.Decls {
		inSorted := false
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == sortedKeys {
			inSorted = true
		}
		if inSorted {
			continue
		}
		ast.Inspect(d, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
					add(sel.Pos(), "import", "maps used outside func "+sortedKeys)
				}
			}
			return true
		})
	}
}

// importName is the local name of the import path in file, or "" when it is not imported.
func importName(file *ast.File, importPath string) string {
	for _, imp := range file.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == importPath {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return path.Base(p)
		}
	}
	return ""
}

func checkNode(p *pkg, n ast.Node, inSortedKeys bool, add reporter) {
	switch s := n.(type) {
	case *ast.GoStmt:
		add(s.Pos(), "concurrency", "go statement")
	case *ast.SelectStmt:
		add(s.Pos(), "concurrency", "select statement")
	case *ast.SendStmt:
		add(s.Pos(), "concurrency", "channel send")
	case *ast.ChanType:
		add(s.Pos(), "concurrency", "channel type")
	case *ast.UnaryExpr:
		if s.Op == token.ARROW {
			add(s.Pos(), "concurrency", "channel receive")
		}
	case *ast.Ident:
		if s.Name == "float32" || s.Name == "float64" {
			add(s.Pos(), "float", "use of "+s.Name)
		}
	case *ast.BasicLit:
		if s.Kind == token.FLOAT || s.Kind == token.IMAG {
			add(s.Pos(), "float", "float literal "+s.Value)
		}
	case *ast.RangeStmt:
		if isMap(p, s.X) && !inSortedKeys {
			add(s.Pos(), "map-range", "range over a map; iterate through sim.SortedKeys")
		}
	}
}

// checkTypedFloats flags, one finding per line, any expression or declared object whose type is
// float or complex, which catches values that never appear as a literal (strconv.ParseFloat).
func checkTypedFloats(p *pkg) []Finding {
	if p.Info == nil {
		return nil
	}
	lines := map[string]map[int]bool{}
	var out []Finding
	flag := func(pos token.Pos) {
		position := p.Fset.Position(pos)
		rel := p.relFile(position.Filename)
		if lines[rel] == nil {
			lines[rel] = map[int]bool{}
		}
		if !lines[rel][position.Line] {
			lines[rel][position.Line] = true
			out = append(out, Finding{File: rel, Line: position.Line, Rule: "float", Message: "expression of float or complex type"})
		}
	}
	for expr, tv := range p.Info.Types {
		if !tv.IsType() && hasFloat(tv.Type) {
			flag(expr.Pos())
		}
	}
	for id, obj := range p.Info.Defs {
		if obj != nil && hasFloat(obj.Type()) {
			flag(id.Pos())
		}
	}
	return out
}

// hasFloat reports whether t, or an element of a tuple t, has a float or complex underlying type.
func hasFloat(t types.Type) bool {
	if t == nil {
		return false
	}
	if tup, ok := t.(*types.Tuple); ok {
		for i := 0; i < tup.Len(); i++ {
			if hasFloat(tup.At(i).Type()) {
				return true
			}
		}
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsFloat|types.IsComplex) != 0
}

func isMap(p *pkg, x ast.Expr) bool {
	if p.Info == nil {
		return false
	}
	tv, ok := p.Info.Types[x]
	if !ok || tv.Type == nil {
		return false
	}
	return mapLike(tv.Type, 0)
}

const maxConstraintDepth = 8

// mapLike reports whether t is a map type or a type parameter whose type set includes a map.
func mapLike(t types.Type, depth int) bool {
	if depth > maxConstraintDepth {
		return false
	}
	if tp, ok := t.(*types.TypeParam); ok {
		return constraintHasMap(tp.Constraint(), depth+1)
	}
	_, isMap := t.Underlying().(*types.Map)
	return isMap
}

func constraintHasMap(c types.Type, depth int) bool {
	iface, ok := c.Underlying().(*types.Interface)
	if !ok || depth > maxConstraintDepth {
		return false
	}
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		switch e := iface.EmbeddedType(i).(type) {
		case *types.Union:
			for j := 0; j < e.Len(); j++ {
				if mapLike(e.Term(j).Type(), depth+1) || constraintHasMap(e.Term(j).Type(), depth+1) {
					return true
				}
			}
		default:
			if mapLike(e, depth+1) || constraintHasMap(e, depth+1) {
				return true
			}
		}
	}
	return false
}

// enclosingSortedKeys reports whether n sits inside func SortedKeys of the directory sim/.
func enclosingSortedKeys(p *pkg, file *ast.File, n ast.Node) bool {
	if p.Dir != simDir || p.Name != "sim" {
		return false
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.Name == sortedKeys && fn.Pos() <= n.Pos() && n.End() <= fn.End() {
			return true
		}
	}
	return false
}
