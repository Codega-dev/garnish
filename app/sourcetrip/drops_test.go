package sourcetrip

import (
	"go/ast"
	"go/token"
	"strconv"
	"testing"
)

// dropFixture runs ParseWithDrops over a Button built from synthetic setter
// calls, so each drop reason is pinned without a trip through goread.
func dropFixture(t *testing.T, setters []SetterCall) []Drop {
	t.Helper()
	mkStr := func(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }
	ctor := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("inputs"), Sel: ast.NewIdent("NewButton")},
		Args: []ast.Expr{mkStr("b"), mkStr("B")},
	}
	_, _, drops, err := ParseWithDrops("*inputs.Button", ctor, setters)
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	return drops
}

func dropAt(line int, name string, args []ast.Expr, assign bool) SetterCall {
	return SetterCall{
		Name:     name,
		Args:     args,
		IsAssign: assign,
		Pos:      token.Position{Line: line},
	}
}

// TestParseWithDrops_Reasons pins one drop per reason: an unknown field
// assign, an unreadable value for a known field, an unhandled method call,
// and a bare-ident Subscribe that has no wire model. The last two must not
// be confused — the fix for an unknown call is a spelling check, the fix
// for an unmodelled wire is a closure-form rewrite.
func TestParseWithDrops_Reasons(t *testing.T) {
	mkStr := func(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }
	ident := func(s string) ast.Expr { return ast.NewIdent(s) }
	drops := dropFixture(t, []SetterCall{
		dropAt(3, "Bogus", []ast.Expr{mkStr("x")}, true),
		dropAt(4, "Focusable", []ast.Expr{mkStr("yes")}, true),
		dropAt(5, "Frobnicate", nil, false),
		dropAt(6, "SubscribeRowClicked", []ast.Expr{ident("onPick")}, false),
	})
	want := []Drop{
		{Pos: token.Position{Line: 3}, Stmt: "Bogus = …", Reason: DropUnknownField},
		{Pos: token.Position{Line: 4}, Stmt: "Focusable = …", Reason: DropBadValue},
		{Pos: token.Position{Line: 5}, Stmt: "Frobnicate(…)", Reason: DropUnknownCall},
		{Pos: token.Position{Line: 6}, Stmt: "SubscribeRowClicked(…)", Reason: DropUnmodelledWire},
	}
	if len(drops) != len(want) {
		t.Fatalf("drops = %+v, want %+v", drops, want)
	}
	for i := range want {
		if drops[i] != want[i] {
			t.Errorf("drop %d = %+v, want %+v", i, drops[i], want[i])
		}
	}
}

// TestParseWithDrops_RecognisedShapesDropNothing: the paths that used to fall
// through to the silent drop — Button's bare-ident SubscribeClicked (onClick)
// and the setter-form SetVariant — record props and report no drops. This
// guards the parseSpecialMethod bool conversion against turning a recorded
// prop into a reported drop.
func TestParseWithDrops_RecognisedShapesDropNothing(t *testing.T) {
	mkSel := func(pkg, name string) ast.Expr {
		return &ast.SelectorExpr{X: ast.NewIdent(pkg), Sel: ast.NewIdent(name)}
	}
	ident := func(s string) ast.Expr { return ast.NewIdent(s) }
	mkStr := func(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }
	ctor := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("inputs"), Sel: ast.NewIdent("NewButton")},
		Args: []ast.Expr{mkStr("b"), mkStr("B")},
	}
	_, props, drops, err := ParseWithDrops("*inputs.Button", ctor, []SetterCall{
		{Name: "SubscribeClicked", Args: []ast.Expr{ident("onPick")}},
		{Name: "SetVariant", Args: []ast.Expr{mkSel("theme", "ButtonText")}},
	})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("recognised shapes reported drops: %+v", drops)
	}
	if fns, _ := props["onClick"].([]interface{}); len(fns) != 1 || fns[0] != "onPick" {
		t.Errorf("onClick = %v, want [onPick]", props["onClick"])
	}
	if props["Variant"] != "ButtonText" && props["VariantName"] != "Text" {
		t.Errorf("Variant = %v VariantName = %v, want ButtonText converging to Text", props["Variant"], props["VariantName"])
	}
}

// TestParse_SilentStillSilent: the legacy entry point keeps its contract —
// unrecognised setters vanish without error and without a report.
func TestParse_SilentStillSilent(t *testing.T) {
	mkStr := func(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }
	ctor := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("inputs"), Sel: ast.NewIdent("NewButton")},
		Args: []ast.Expr{mkStr("b"), mkStr("B")},
	}
	_, props, err := Parse("*inputs.Button", ctor, []SetterCall{
		{Name: "Bogus", Args: []ast.Expr{mkStr("x")}, IsAssign: true},
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, ok := props["Bogus"]; ok {
		t.Errorf("Bogus should not survive Parse, got %v", props)
	}
}
