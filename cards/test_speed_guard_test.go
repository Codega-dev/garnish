package cards

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCardsTestsHaveNoLongFixedSleep keeps the package's tests fast: a
// fixed time.Sleep of 100 ms or more in front of a "nothing happened"
// assertion is paid on every run, so wait on the event that ends the action
// (or use settle, which is capped at 30 ms). A sleep that is the behaviour
// under test carries a `// slow-on-purpose: <reason>` comment on its line.
func TestCardsTestsHaveNoLongFixedSleep(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files found in %s (err %v)", dir, err)
	}
	const limit = 100 * time.Millisecond
	fset := token.NewFileSet()
	var parsed []*ast.File
	consts := map[string]ast.Expr{} // package-level constants, by name
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Errorf("parse %s: %v", name, err)
			continue
		}
		parsed = append(parsed, f)
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				if len(vs.Names) == len(vs.Values) {
					for i, n := range vs.Names {
						consts[n.Name] = vs.Values[i]
					}
				}
			}
		}
	}
	for _, f := range parsed {
		exempt := map[int]bool{}
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				if strings.Contains(c.Text, "slow-on-purpose:") {
					exempt[fset.Position(c.Pos()).Line] = true
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Sleep" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "time" {
				return true
			}
			d, ok := constDuration(call.Args[0], consts)
			if !ok || d < limit {
				return true
			}
			pos := fset.Position(call.Pos())
			if exempt[pos.Line] {
				return true
			}
			t.Errorf("%s:%d: time."+"Sleep(%v) is a fixed wait of %v or more; wait on the event or use settle", filepath.Base(pos.Filename), pos.Line, d, limit)
			return true
		})
	}
}

// constDuration evaluates a constant duration expression such as
// 300 * time.Millisecond or 2 * time.Second. It reports false for anything
// that is not constant. Package-level constants resolve through consts.
func constDuration(e ast.Expr, consts map[string]ast.Expr) (time.Duration, bool) {
	units := map[string]time.Duration{
		"Nanosecond": time.Nanosecond, "Microsecond": time.Microsecond,
		"Millisecond": time.Millisecond, "Second": time.Second,
		"Minute": time.Minute, "Hour": time.Hour,
	}
	var eval func(ast.Expr) (constant.Value, bool)
	eval = func(e ast.Expr) (constant.Value, bool) {
		switch x := e.(type) {
		case *ast.Ident:
			if def, ok := consts[x.Name]; ok {
				delete(consts, x.Name) // cycle guard; restored below
				defer func() { consts[x.Name] = def }()
				return eval(def)
			}
		case *ast.ParenExpr:
			return eval(x.X)
		case *ast.BasicLit:
			switch x.Kind {
			case token.INT:
				return constant.MakeFromLiteral(x.Value, x.Kind, 0), true
			case token.FLOAT:
				return constant.MakeFromLiteral(x.Value, x.Kind, 0), true
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == "time" {
				if u, ok := units[x.Sel.Name]; ok {
					return constant.MakeInt64(int64(u)), true
				}
			}
		case *ast.CallExpr:
			// time.Duration(300) * time.Millisecond and similar conversions.
			if id, ok := x.Fun.(*ast.SelectorExpr); ok && len(x.Args) == 1 && id.Sel.Name == "Duration" {
				return eval(x.Args[0])
			}
		case *ast.BinaryExpr:
			l, lok := eval(x.X)
			r, rok := eval(x.Y)
			if !lok || !rok {
				return nil, false
			}
			switch x.Op {
			case token.MUL, token.ADD, token.SUB, token.QUO:
				op := x.Op
				if op == token.QUO && l.Kind() == constant.Int && r.Kind() == constant.Int {
					op = token.QUO_ASSIGN // integer division
				}
				return constant.BinaryOp(l, op, r), true
			}
		}
		return nil, false
	}
	v, ok := eval(e)
	if !ok {
		return 0, false
	}
	n, exact := constant.Int64Val(constant.ToInt(v))
	if !exact {
		return 0, false
	}
	return time.Duration(n), true
}
