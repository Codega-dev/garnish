package pages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

// TestThemePageFontPickersDeclareFontOptions pins that the single FontPicker
// every Theme-page card shares lists exactly the families fontOptions()
// serves, in the same order: the picker's option list and the pages-side
// index→option table must agree, or a card's stored selection index picks
// the wrong family. The option list lives in NewFontCard in
// cards/font_card.go, not in cards/font_card.glimmer.go, because a
// SetOptions call in Build() would not round-trip
// (TestGlimmerFilesHaveNoDrops).
func TestThemePageFontPickersDeclareFontOptions(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "../cards/font_card.go", nil, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	var newFontCard *ast.FuncDecl
	ast.Inspect(f, func(n ast.Node) bool {
		if fd, ok := n.(*ast.FuncDecl); ok && fd.Name.Name == "NewFontCard" {
			newFontCard = fd
			return false
		}
		return true
	})
	if newFontCard == nil {
		t.Fatal("NewFontCard not found in cards/font_card.go")
	}
	if newFontCard.Body == nil {
		t.Fatal("NewFontCard in cards/font_card.go has no body")
	}

	opts := fontOptions()
	labels := make([]string, len(opts))
	for i, o := range opts {
		labels[i] = o.label
	}

	var found [][]string
	ast.Inspect(newFontCard.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "SetOptions" {
			return true
		}
		inner, ok := sel.X.(*ast.CallExpr)
		if !ok {
			return true
		}
		isel, ok := inner.Fun.(*ast.SelectorExpr)
		if !ok || isel.Sel.Name != "FamilyPicker" {
			return true
		}
		id, ok := isel.X.(*ast.Ident)
		if !ok || id.Name != "fontCard" {
			return true
		}
		if len(call.Args) != 1 {
			t.Fatalf("FamilyPicker().SetOptions takes %d args, want 1", len(call.Args))
		}
		cl, ok := call.Args[0].(*ast.CompositeLit)
		if !ok {
			t.Fatalf("FamilyPicker().SetOptions arg is %T, want a composite literal", call.Args[0])
		}
		elems := make([]string, 0, len(cl.Elts))
		for _, e := range cl.Elts {
			bl, ok := e.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				t.Fatal("non-string element in FamilyPicker().SetOptions")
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
		t.Fatalf("found %d FamilyPicker().SetOptions calls in NewFontCard, want exactly 1", len(found))
	}
	elems := found[0]
	if len(elems) != len(labels) {
		t.Fatalf("FamilyPicker() declares %d options, want %d", len(elems), len(labels))
	}
	for j := range labels {
		if elems[j] != labels[j] {
			t.Fatalf("option %d = %q, want %q", j, elems[j], labels[j])
		}
	}
}
