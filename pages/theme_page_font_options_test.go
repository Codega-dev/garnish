package pages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

// TestThemePageFontPickersDeclareFontOptions pins that the single FontPicker
// every Theme-page card shares — declared once in cards/font_card.glimmer.go —
// lists exactly the families fontOptions() serves, in the same order: the
// picker's option list and the pages-side index→option table must agree, or a
// card's stored selection index picks the wrong family.
func TestThemePageFontPickersDeclareFontOptions(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "../cards/font_card.glimmer.go", nil, 0)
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
		if !ok || sel.Sel.Name != "SetOptions" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Name != "FontPicker11" {
			return true
		}
		if len(call.Args) != 1 {
			t.Fatalf("FontPicker11.SetOptions takes %d args, want 1", len(call.Args))
		}
		cl, ok := call.Args[0].(*ast.CompositeLit)
		if !ok {
			t.Fatalf("FontPicker11.SetOptions arg is %T, want a composite literal", call.Args[0])
		}
		elems := make([]string, 0, len(cl.Elts))
		for _, e := range cl.Elts {
			bl, ok := e.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				t.Fatal("non-string element in FontPicker11.SetOptions")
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

	if len(found) != 1 {
		t.Fatalf("found %d FontPicker11.SetOptions calls, want exactly 1", len(found))
	}
	elems := found[0]
	if len(elems) != len(labels) {
		t.Fatalf("FontPicker11 declares %d options, want %d", len(elems), len(labels))
	}
	for j := range labels {
		if elems[j] != labels[j] {
			t.Fatalf("option %d = %q, want %q", j, elems[j], labels[j])
		}
	}
}
