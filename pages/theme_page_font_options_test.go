package pages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

func TestThemePageFontPickersDeclareFontOptions(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "theme_page.glimmer.go", nil, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	opts := fontOptions()
	labels := make([]string, len(opts))
	for i, o := range opts {
		labels[i] = o.label
	}

	var found [][]string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "NewComboBox" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Name != "inputs" {
			return true
		}
		if len(call.Args) != 2 {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		idstr, err := strconv.Unquote(lit.Value)
		if err != nil || !strings.HasSuffix(idstr, "-fam") {
			return true
		}
		cl, ok := call.Args[1].(*ast.CompositeLit)
		if !ok {
			return true
		}
		elems := make([]string, 0, len(cl.Elts))
		for _, e := range cl.Elts {
			bl, ok := e.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				t.Fatalf("non-string element in %s", idstr)
			}
			s, err := strconv.Unquote(bl.Value)
			if err != nil {
				t.Fatalf("unquote: %v", err)
			}
			elems = append(elems, s)
		}
		found = append(found, elems)
		return true
	})

	if len(found) != 19 {
		t.Fatalf("found %d fam pickers, want 19", len(found))
	}
	for i, elems := range found {
		if len(elems) != len(labels) {
			t.Fatalf("picker %d has %d options, want %d", i, len(elems), len(labels))
		}
		for j := range labels {
			if elems[j] != labels[j] {
				t.Fatalf("picker %d option %d = %q, want %q", i, j, elems[j], labels[j])
			}
		}
	}
}
