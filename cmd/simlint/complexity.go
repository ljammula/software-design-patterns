package main

import (
	"fmt"
	"go/ast"
	"go/token"
)

const complexityLimit = 25

// checkComplexity reports every function or function literal over the decision-point limit.
func checkComplexity(p *pkg) []Finding {
	var out []Finding
	for _, f := range p.Files {
		ast.Inspect(f.Node, func(n ast.Node) bool {
			name, body := funcBody(n)
			if body == nil {
				return true
			}
			if c := complexity(body); c > complexityLimit {
				out = append(out, Finding{
					File: f.Rel, Line: p.Fset.Position(n.Pos()).Line, Rule: "complexity",
					Message: fmt.Sprintf("%s has %d decision points (limit %d)", name, c, complexityLimit),
				})
			}
			return true
		})
	}
	return out
}

func funcBody(n ast.Node) (string, *ast.BlockStmt) {
	switch fn := n.(type) {
	case *ast.FuncDecl:
		return fn.Name.Name, fn.Body
	case *ast.FuncLit:
		return "function literal", fn.Body
	}
	return "", nil
}

// complexity is 1 plus the decision points in body, not counting nested function literals.
func complexity(body *ast.BlockStmt) int {
	total := 1
	ast.Inspect(body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		total += decisionPoints(n)
		return true
	})
	return total
}

func decisionPoints(n ast.Node) int {
	switch s := n.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
		return 1
	case *ast.CaseClause:
		return boolToInt(s.List != nil)
	case *ast.CommClause:
		return boolToInt(s.Comm != nil)
	case *ast.BinaryExpr:
		return boolToInt(s.Op == token.LAND || s.Op == token.LOR)
	}
	return 0
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
