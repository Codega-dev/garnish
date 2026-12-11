package sourcetrip

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// TestSegmentedActiveRoundTrips pins the Segmented selection round-trip: a
// ButtonGroup Segmented rail with SetActive(2) parses to the Active prop and
// emits the same SetActive(2) line after its members, byte-for-byte; a Switch
// pair still emits SetSwitchOn and never SetActive.
func TestSegmentedActiveRoundTrips(t *testing.T) {
	mkStr := func(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }
	mkInt := func(n int) ast.Expr { return &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(n)} }
	mkSel := func(pkg, name string) ast.Expr {
		return &ast.SelectorExpr{X: ast.NewIdent(pkg), Sel: ast.NewIdent(name)}
	}

	segCtor := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("inputs"), Sel: ast.NewIdent("NewButtonGroup")},
		Args: []ast.Expr{mkStr("seg"), mkSel("theme", "ButtonOutlined")},
	}
	segSetters := []SetterCall{
		{Name: "VariantName", Args: []ast.Expr{mkStr("Segmented")}, IsAssign: true},
		{Name: "addButton", Args: []ast.Expr{mkStr("seg_btn_0"), mkStr("Left")}},
		{Name: "addButton", Args: []ast.Expr{mkStr("seg_btn_1"), mkStr("Center")}},
		{Name: "addButton", Args: []ast.Expr{mkStr("seg_btn_2"), mkStr("Right")}},
		{Name: "SetActive", Args: []ast.Expr{mkInt(2)}},
	}
	id, props, drops, err := ParseWithDrops("*inputs.ButtonGroup", segCtor, segSetters)
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("Segmented rail reported drops: %+v", drops)
	}
	if id != "seg" {
		t.Fatalf("id = %q, want seg", id)
	}
	if props["Active"] != 2 {
		t.Fatalf("Active = %v, want 2", props["Active"])
	}
	lines, _, _ := Emit("*inputs.ButtonGroup", "seg", id, props)
	want := []string{
		`seg := inputs.NewButtonGroup("seg", theme.ButtonOutlined)`,
		`catalog.ApplyVariant(seg, "ButtonGroup", "Segmented")`,
		`seg.AddButton("seg_btn_0", "Left")`,
		`seg.AddButton("seg_btn_1", "Center")`,
		`seg.AddButton("seg_btn_2", "Right")`,
		`seg.SetActive(2)`,
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("Segmented emit drift:\n got:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}

	// A Switch pair still round-trips as SetSwitchOn, never SetActive.
	swCtor := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("inputs"), Sel: ast.NewIdent("NewButtonGroup")},
		Args: []ast.Expr{mkStr("sw"), mkSel("theme", "ButtonOutlined")},
	}
	swSetters := []SetterCall{
		{Name: "VariantName", Args: []ast.Expr{mkStr("Switch")}, IsAssign: true},
		{Name: "addButton", Args: []ast.Expr{mkStr("sw_btn_0"), mkStr("Off")}},
		{Name: "addButton", Args: []ast.Expr{mkStr("sw_btn_1"), mkStr("On")}},
		{Name: "SetSwitchOn", Args: []ast.Expr{ast.NewIdent("true")}},
	}
	swID, swProps, swDrops, err := ParseWithDrops("*inputs.ButtonGroup", swCtor, swSetters)
	if err != nil {
		t.Fatalf("ParseWithDrops (switch): %v", err)
	}
	if len(swDrops) != 0 {
		t.Fatalf("Switch rail reported drops: %+v", swDrops)
	}
	swLines, _, _ := Emit("*inputs.ButtonGroup", "sw", swID, swProps)
	got := strings.Join(swLines, "\n")
	if !strings.Contains(got, `sw.SetSwitchOn(true)`) {
		t.Errorf("Switch rail lost SetSwitchOn:\n%s", got)
	}
	if strings.Contains(got, "SetActive") {
		t.Errorf("Switch rail must not emit SetActive:\n%s", got)
	}
}
