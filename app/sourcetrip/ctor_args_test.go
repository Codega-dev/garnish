package sourcetrip

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// parseCtorCall parses a `pkg.NewType("id", …)` constructor call expression.
func parseCtorCall(t *testing.T, src string) *ast.CallExpr {
	t.Helper()
	e, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	call, ok := e.(*ast.CallExpr)
	if !ok {
		t.Fatalf("%q is not a call expression", src)
	}
	return call
}

// TestChipCtorTextReachesTheWidget: Construct with the parsed ctor text gives
// a Chip whose Label.Text is that text, and the inspector's CamelCase "Text"
// wins when both are set (the way the emitter prefers it).
func TestChipCtorTextReachesTheWidget(t *testing.T) {
	w := Construct("*inputs.Chip", "chip", map[string]interface{}{"text": "Active"})
	c, ok := w.(*inputs.Chip)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Chip", w)
	}
	if c.Label.Text != "Active" {
		t.Errorf("Label.Text = %q, want Active", c.Label.Text)
	}
	w = Construct("*inputs.Chip", "chip", map[string]interface{}{"text": "Active", "Text": "Renamed"})
	c, ok = w.(*inputs.Chip)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Chip", w)
	}
	if c.Label.Text != "Renamed" {
		t.Errorf("Label.Text = %q, want Renamed (props Text wins)", c.Label.Text)
	}
}

// TestFABCtorIconIsKept: NewFAB(id, icon) keeps its icon through parse and
// emit as the IconName field, the way Avatar's Label does.
func TestFABCtorIconIsKept(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewFAB("fab", "edit")`)
	id, props, err := Parse("*inputs.FAB", call, nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if props["IconName"] != "edit" {
		t.Fatalf("IconName = %#v, want edit", props["IconName"])
	}
	lines, _, _ := Emit("*inputs.FAB", "fab", id, props)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, `fab.SetIconName("edit")`) {
		t.Errorf("emitted source lost the icon:\n%s", joined)
	}
	// The icon must reach the live widget: Construct applies IconName through
	// SetIconName, so the built FAB carries the glyph name.
	live := Construct("*inputs.FAB", "fab", map[string]interface{}{"IconName": "edit"})
	liveFAB, ok := live.(*inputs.FAB)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.FAB", live)
	}
	if liveFAB.IconName != "edit" {
		t.Fatalf("live IconName = %q, want edit — the glyph never reached the widget", liveFAB.IconName)
	}
	// The designer canvas and cmd/page-render draw under a built theme, whose
	// icon provider resolves the glyph; a test binary starts with an empty
	// theme (no Icons), where every FAB is blank whatever its IconName. Draw
	// under the light theme the designer uses.
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	// The designer view draws the glyph: the icon FAB's pixels must differ
	// from a blank FAB's. A pure non-background count cannot see this — the
	// FAB body fills the whole surface either way, so the icon only swaps
	// disc pixels for glyph pixels — so compare the two renders pixel by
	// pixel.
	iconImg := fabImage(t, map[string]interface{}{"IconName": "edit"})
	blankImg := fabImage(t, map[string]interface{}{})
	if iconImg.Bounds() != blankImg.Bounds() {
		t.Fatalf("image bounds differ: %v vs %v", iconImg.Bounds(), blankImg.Bounds())
	}
	diff := 0
	b := iconImg.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if iconImg.RGBAAt(x, y) != blankImg.RGBAAt(x, y) {
				diff++
			}
		}
	}
	if diff == 0 {
		t.Errorf("icon FAB renders identically to a blank FAB — the glyph never reached the view")
	}
}

// fabImage constructs a FAB with props, measures, lays out and draws it on a
// CPU surface, returning the rendered image.
func fabImage(t *testing.T, props map[string]interface{}) *image.RGBA {
	t.Helper()
	w := Construct("*inputs.FAB", "fab", props)
	fab, ok := w.(*inputs.FAB)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.FAB", w)
	}
	const size = 96
	fab.Measure(render.Constraints{MaxW: size, MaxH: size})
	fab.Layout(render.Rect{X: 0, Y: 0, W: size, H: size})
	surf := canvas.NewCPUSurface(size, size)
	bg := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	surf.FillRect(image.Rect(0, 0, size, size), bg)
	fab.Draw(surf)
	img := surf.Image()
	empty := true
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y && empty; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y) != bg {
				empty = false
				break
			}
		}
	}
	if empty {
		t.Fatal("FAB painted nothing at all — the test would prove nothing")
	}
	return img
}

// TestToolTipAndEditableLabelCtorTextAreKept: the 2nd constructor argument
// survives parse and emit as the Text field.
func TestToolTipAndEditableLabelCtorTextAreKept(t *testing.T) {
	for _, tc := range []struct {
		typeName string
		src      string
		varName  string
		wantLine string
	}{
		{"*inputs.ToolTip", `inputs.NewToolTip("tip", "Hello tip")`, "tip", `tip.Text = "Hello tip"`},
		{"*uml.EditableLabel", `uml.NewEditableLabel("el", "Name")`, "el", `el.SetText("Name")`},
	} {
		call := parseCtorCall(t, tc.src)
		id, props, err := Parse(tc.typeName, call, nil)
		if err != nil {
			t.Fatalf("%s: Parse: %v", tc.typeName, err)
		}
		if props["Text"] == "" || props["Text"] == nil {
			t.Fatalf("%s: Text = %#v, want the ctor text", tc.typeName, props["Text"])
		}
		lines, _, _ := Emit(tc.typeName, tc.varName, id, props)
		if joined := strings.Join(lines, "\n"); !strings.Contains(joined, tc.wantLine) {
			t.Errorf("%s: emitted source lost the text, want %q:\n%s", tc.typeName, tc.wantLine, joined)
		}
	}
}

// TestMenuCtorItemsAreKept: a modellable NewMenu(id, items) slice keeps its
// items through parse and emit as the Items field.
func TestMenuCtorItemsAreKept(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewMenu("menu", []menus.MenuItem{{Label: "A"}})`)
	id, props, err := Parse("*inputs.Menu", call, nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	items, _ := props["Items"].([]interface{})
	if len(items) != 1 {
		t.Fatalf("Items = %#v, want one item", props["Items"])
	}
	lines, _, _ := Emit("*inputs.Menu", "menu", id, props)
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, `menu.Items = []menus.MenuItem{{Label: "A"}}`) {
		t.Errorf("emitted source lost the menu items:\n%s", joined)
	}
}

// TestUnmodelledCtorArgIsCarriedAndReported: a constructor argument no reader
// case models and that differs from the generated default is stored under
// CtorArgsKey, reported as an unmodelled-ctor-arg drop, and re-emitted
// verbatim — exactly once (the drop matches no setter statement, so goread's
// carry pass, which matches setters only, never carries it a second time).
func TestUnmodelledCtorArgIsCarriedAndReported(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewMenu("m", someItemsVar)`)
	setters := []SetterCall{
		{Name: "Size", Args: []ast.Expr{mustParseExpr(t, `inputs.MenuDense`)}, IsAssign: true, Pos: token.Position{Filename: "probe.glimmer.go", Offset: 100, Line: 5, Column: 2}},
	}
	id, props, drops, err := ParseWithDrops("*inputs.Menu", call, setters)
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if props[CtorArgsKey] != "someItemsVar" {
		t.Errorf("props[%q] = %#v, want the original argument text", CtorArgsKey, props[CtorArgsKey])
	}
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want exactly the unmodelled ctor arg", drops)
	}
	d := drops[0]
	if d.Reason != DropUnmodelledCtorArg {
		t.Errorf("drop reason = %q, want %q", d.Reason, DropUnmodelledCtorArg)
	}
	if d.Stmt != "NewMenu(…) argument" {
		t.Errorf("drop stmt = %q, want %q", d.Stmt, "NewMenu(…) argument")
	}
	// The goread carry pass (findDropped) matches a drop back to a setter only
	// by position and statement shape; a ctor-arg drop must match nothing.
	for _, s := range setters {
		shape := s.Name + "(…)"
		if s.IsAssign {
			shape = s.Name + " = …"
		}
		if d.Pos == s.Pos && d.Stmt == shape {
			t.Errorf("drop %+v matches setter %+v — it would be carried twice", d, s)
		}
	}
	lines, _, _ := Emit("*inputs.Menu", "m", id, props)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, `m := inputs.NewMenu("m", someItemsVar)`) {
		t.Errorf("emitted source did not write the argument back verbatim:\n%s", joined)
	}
	if n := strings.Count(joined, "someItemsVar"); n != 1 {
		t.Errorf("argument text appears %d times, want exactly once:\n%s", n, joined)
	}
}

// TestDefaultCtorArgIsNotCarried: a default constructor argument stores and
// reports nothing.
func TestDefaultCtorArgIsNotCarried(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewMenu("m", nil)`)
	_, props, drops, err := ParseWithDrops("*inputs.Menu", call, nil)
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if _, ok := props[CtorArgsKey]; ok {
		t.Errorf("props[%q] = %#v, want nothing stored for the default", CtorArgsKey, props[CtorArgsKey])
	}
	if len(drops) != 0 {
		t.Errorf("drops = %+v, want nothing reported for the default", drops)
	}
}
