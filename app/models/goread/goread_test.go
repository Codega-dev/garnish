package goread

import (
	"go/ast"
	"go/parser"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
)

// writeViaCatalog runs the writer for a doc whose root is the receiver type
// "Rt" (matching the rt.glimmer.go filename used in the roundtrip test).
func writeViaCatalog(t *testing.T, doc *models.Document) []byte {
	t.Helper()
	src, err := gowrite.EmitFile(catalog.New(), doc, "main", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	return src
}

// minimalGo is the smallest valid input: a Build method that sets a layout
// on the receiver and adds no children.
const minimalGo = `package main

import "github.com/ricochet2200/glimmer/layout"

func (min *Min) Build() {
	min.SetLayout(layout.NewVerticalLayout(8))
}
`

func TestParseSource_Minimal(t *testing.T) {
	doc, err := ParseSource("min.glimmer.go", []byte(minimalGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if doc.Root.Type != "Min" {
		t.Errorf("root type: got %q want Min (doc=%+v)", doc.Root.Type, doc.Root)
	}
	// A legacy literal gap converges onto the theme-following prop form
	// (8px = space:2 on the default grid) so the next save emits Space(2).
	if doc.Root.Props["layout"] != "Vertical" || doc.Root.Props["spacing"] != "space:2" {
		t.Errorf("root props: %v", doc.Root.Props)
	}
	if len(doc.Root.Children) != 0 {
		t.Errorf("expected no children, got %v", doc.Root.Children)
	}
}

func TestParseSource_NoBuildMethod(t *testing.T) {
	src := []byte(`package main

import "github.com/ricochet2200/glimmer/core"

func Other() core.Widget { return nil }
`)
	if _, err := ParseSource("x.glimmer.go", src, catalog.New()); err == nil {
		t.Fatalf("expected error for missing Build method, got nil")
	}
}

func TestParseSource_UMLDiagram(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/uml"
)

func (umlPage *UmlPage) Build() {
	umlPage.SetLayout(layout.NewVerticalLayout(0))
	dg := uml.NewDiagram("dg")
	dg.ShowGrid = true
	umlPage.AddChild(dg)
}
`)
	doc, err := ParseSource("uml_page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if doc.Root.Type != "UmlPage" {
		t.Errorf("root type: got %q want UmlPage", doc.Root.Type)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	child := doc.Root.Children[0]
	if child.Type != "Diagram" || child.ID != "dg" {
		t.Errorf("expected Diagram(dg) child, got %+v", child)
	}
	if got := child.Props["ShowGrid"]; got != true {
		t.Errorf("expected ShowGrid=true, got %v", got)
	}
}

func TestParseSource_NestedTreeWithSetters(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (nested *Nested) Build() {
	nested.SetLayout(layout.NewVerticalLayout(8))
	btn := inputs.NewButton("btn1", "Click me")
	btn.Checkable = true
	nested.AddChild(btn)
	lbl := inputs.NewLabel("lbl1", "Hello")
	nested.AddChild(lbl)
}
`)
	doc, err := ParseSource("nested.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if doc.Root.Type != "Nested" {
		t.Fatalf("root type: %s", doc.Root.Type)
	}
	if doc.Root.Props["layout"] != "Vertical" || doc.Root.Props["spacing"] != "space:2" {
		t.Errorf("root props: %v", doc.Root.Props)
	}
	if len(doc.Root.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(doc.Root.Children))
	}
	if doc.Root.Children[0].ID != "btn1" || doc.Root.Children[0].Props["Checkable"] != true {
		t.Errorf("button: %+v", doc.Root.Children[0])
	}
	if doc.Root.Children[1].ID != "lbl1" || doc.Root.Children[1].Props["text"] != "Hello" {
		t.Errorf("label: %+v", doc.Root.Children[1])
	}
}

func TestParseSource_StyleRoundTrip(t *testing.T) {
	src := []byte(`package main

import (
	"image/color"

	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

func (st *St) Build() {
	st.SetLayout(layout.NewVerticalLayout(0))
	lbl := inputs.NewLabel("lbl", "Hi")
	lbl.SetStyle(&render.Style{
		BackgroundColor: &color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff},
		BorderRadius:    8,
		Padding:         render.Box{Left: 4, Top: 5, Right: 6, Bottom: 7},
	})
	st.AddChild(lbl)
}
`)
	doc, err := ParseSource("st.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	style, _ := doc.Root.Children[0].Props["style"].(map[string]interface{})
	if style == nil {
		t.Fatalf("expected style sub-map, got props=%v", doc.Root.Children[0].Props)
	}
	// Canonical form carries alpha; an A-less source literal reads as opaque.
	if style["background"] != "#112233ff" {
		t.Errorf("background: got %v", style["background"])
	}
	if style["borderRadius"] != 8 {
		t.Errorf("borderRadius: got %v", style["borderRadius"])
	}
	if style["padLeft"] != 4 || style["padTop"] != 5 || style["padRight"] != 6 || style["padBottom"] != 7 {
		t.Errorf("padding: got %v", style)
	}
}

func TestParseSource_HintsRoundTrip(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (h *H) Build() {
	h.SetLayout(layout.NewVerticalLayout(0))
	lbl := inputs.NewLabel("lbl", "Hi")
	lbl.SetFixedSize(200, 0)
	lbl.SetStretch(1, 0)
	h.AddChild(lbl)
}
`)
	doc, err := ParseSource("h.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	hints, _ := doc.Root.Children[0].Props["hints"].(map[string]interface{})
	if hints == nil {
		t.Fatalf("expected hints sub-map, got props=%v", doc.Root.Children[0].Props)
	}
	if hints["fixedW"] != 200 || hints["stretchH"] != 1 {
		t.Errorf("hints: got %v", hints)
	}
	// A zero axis in SetFixedSize is "auto" — it must not store a 0 override.
	if _, ok := hints["fixedH"]; ok {
		t.Errorf("auto (zero) axis should not be present, got %v", hints)
	}
}

func TestParseSource_RejectsUnknownConstructor(t *testing.T) {
	src := []byte(`package main

import "github.com/ricochet2200/glimmer/layout"

func (x *X) Build() {
	x.SetLayout(layout.NewVerticalLayout(0))
	bad := inputs.NewSomethingExotic("bad")
	x.AddChild(bad)
}
`)
	_, err := ParseSource("x.glimmer.go", src, catalog.New())
	if err == nil {
		t.Fatalf("expected error for unknown constructor")
	}
	if !strings.Contains(err.Error(), "NewSomethingExotic") {
		t.Errorf("error should name the constructor: %v", err)
	}
}

func TestParseSource_RejectsDuplicateID(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (d *D) Build() {
	d.SetLayout(layout.NewVerticalLayout(0))
	a := inputs.NewLabel("dup", "x")
	b := inputs.NewButton("dup", "y")
	d.AddChild(a)
	a.AddChild(b)
}
`)
	_, err := ParseSource("d.glimmer.go", src, catalog.New())
	if err == nil {
		t.Fatalf("expected duplicate-id error")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("expected duplicate-id message, got %v", err)
	}
}

func TestParseSource_IgnoresContentOutsideBuild(t *testing.T) {
	src := []byte(`package main

import "github.com/ricochet2200/glimmer/layout"

// Helper functions and vars outside Build are preserved by the writer
// and ignored by the reader.
var sentinel = 42

func helper() string { return "leave me alone" }

func (h *H) Build() {
	h.SetLayout(layout.NewVerticalLayout(0))
}
`)
	doc, err := ParseSource("h.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if doc.Root.Type != "H" {
		t.Errorf("got %+v", doc.Root)
	}
}

// TestExportGo_StyleSlotEmitsNoLiteralColour pins the retirement of the legacy
// literal path. A style slot holding a fixed colour must not reach the
// generated source at all: that is how pages/wiki.glimmer.go ended up with a
// hardcoded white, and it is the one thing raw-color could point at in the live
// tree. Per-instance colour belongs on the widget as a theme.ColorValue.
func TestExportGo_StyleSlotEmitsNoLiteralColour(t *testing.T) {
	doc := &models.Document{
		Version: models.CurrentVersion,
		Root: models.NodeJSON{
			Type: "Lit", ID: "lit",
			Props: map[string]interface{}{"layout": "Vertical"},
			Children: []models.NodeJSON{{
				Type: "Button", ID: "btn1",
				Props: map[string]interface{}{
					"text":  "Click",
					"style": map[string]interface{}{"background": "#112233ff"},
				},
			}},
		},
	}
	src := string(writeViaCatalog(t, doc))
	if strings.Contains(src, "color.RGBA") {
		t.Errorf("a style slot must not emit a colour literal:\n%s", src)
	}
	if strings.Contains(src, "BackgroundColor") {
		t.Errorf("a literal style slot must emit nothing, not a nil field:\n%s", src)
	}
}

// TestParseSource_RoundTripsWithExportGo emits a doc with style + hints via
// the writer and verifies the reader recovers an equivalent NodeJSON tree.
func TestParseSource_RoundTripsWithExportGo(t *testing.T) {
	original := buildSampleDoc()
	src := writeViaCatalog(t, original)
	doc, err := ParseSource("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- src ---\n%s", err, src)
	}
	if !nodeEqual(&doc.Root, &original.Root) {
		t.Fatalf("roundtrip mismatch.\nwrote:\n%s\ngot: %+v\nwant: %+v", src, doc.Root, original.Root)
	}
}

// buildSampleDoc builds a doc whose root is the receiver-type stand-in "Rt"
// (a BaseWidget) carrying a vertical layout, with a handful of children.
func buildSampleDoc() *models.Document {
	doc := &models.Document{
		Version: models.CurrentVersion,
		Root: models.NodeJSON{
			Type: "Rt",
			ID:   "rt",
			Props: map[string]interface{}{
				"layout": "Vertical",
				// Authored in the converged theme-following form — a legacy int
				// here would converge to this on the first write/read cycle
				// anyway (8px = space:2 on the default grid).
				"spacing": "space:2",
			},
		},
	}
	doc.AddChild("rt", models.NodeJSON{
		Type: "Button", ID: "btn1",
		Props: map[string]interface{}{
			"text":      "Click", // ctor-text arg; sourcetrip keeps this key lowercase
			"Checkable": true,    // registry field — CamelCase Go field name
			"style": map[string]interface{}{
				// A style slot round-trips only as a TOKEN reference. The writer
				// no longer emits a literal into a render.Style: per-instance
				// colour persists as a theme.ColorValue on the widget's own style
				// field, where it stays editable, instead of being frozen into a
				// generated page. Reading a pre-existing literal still works —
				// TestParseSource_StyleRoundTrip covers that direction.
				"background":   "token:Theme/Primary",
				"borderRadius": 6,
				"padLeft":      4,
			},
			"hints": map[string]interface{}{
				"fixedW":   150,
				"stretchH": 1,
			},
		},
	})
	doc.AddChild("rt", models.NodeJSON{
		Type: "Label", ID: "lbl1",
		Props: map[string]interface{}{"text": "Hello"},
	})
	doc.AddChild("rt", models.NodeJSON{
		Type: "TextInput", ID: "ti1",
		Props: map[string]interface{}{"Placeholder": "type", "Text": "now"},
	})
	doc.AddChild("rt", models.NodeJSON{
		Type: "Checkbox", ID: "cb1",
		Props: map[string]interface{}{"Options": []interface{}{"A", "B", "C"}},
	})
	doc.AddChild("rt", models.NodeJSON{
		Type: "Spacer", ID: "sp1",
		Props: map[string]interface{}{},
	})
	return doc
}

// nodeEqual compares two NodeJSON trees ignoring zero-vs-missing prop
// differences (so empty Props == nil Props) — the writer doesn't emit keys
// with default values.
func nodeEqual(a, b *models.NodeJSON) bool {
	if a.Type != b.Type || a.ID != b.ID {
		return false
	}
	if !propsEqual(a.Props, b.Props) {
		return false
	}
	if len(a.Children) != len(b.Children) {
		return false
	}
	for i := range a.Children {
		if !nodeEqual(&a.Children[i], &b.Children[i]) {
			return false
		}
	}
	return true
}

func propsEqual(a, b map[string]interface{}) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			return false
		}
		if !valEqual(va, vb) {
			return false
		}
	}
	return true
}

func valEqual(a, b interface{}) bool {
	if am, ok := a.(map[string]interface{}); ok {
		bm, ok := b.(map[string]interface{})
		if !ok {
			return false
		}
		return propsEqual(am, bm)
	}
	return reflect.DeepEqual(a, b)
}

// TestParseSource_DrawerDismissDecodesAsSelectWire pins the drawer-shell nav
// shape: `func() { stack.Select(0); drawer.Open = false }` decodes to the
// canonical Clicked→Select(0) wire (the dismiss is chrome behavior the shell
// re-applies at runtime). Before the isDrawerDismissStmt peel the drawer
// template's nav wires never decoded and title recovery fell back to
// nav-container order.
func TestParseSource_DrawerDismissDecodesAsSelectWire(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (m *M) Build() {
	m.SetLayout(layout.NewVerticalLayout(0))
	stack := inputs.NewStackedWidget("main-stack")
	home := inputs.NewContainer("home-page")
	stack.AddChild(home)
	m.AddChild(stack)
	drawer := inputs.NewDrawer("main-drawer")
	m.AddChild(drawer)
	homeBtn := inputs.NewButton("main-nav-0", "Home")
	homeBtn.SubscribeClicked(func() { stack.Select(0); drawer.Open = false })
	m.AddChild(homeBtn)
}
`)
	doc, err := ParseSource("m.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Wires) != 1 {
		t.Fatalf("wires = %d, want 1 (the drawer-dismiss nav wire): %+v", len(doc.Wires), doc.Wires)
	}
	w := doc.Wires[0]
	if w.SenderID != "main-nav-0" || w.ReceiverID != "main-stack" || w.Method != "Select" {
		t.Fatalf("wire = %+v, want main-nav-0 Clicked→main-stack Select", w)
	}
	if len(w.Args) != 1 || w.Args[0].Value != 0 {
		t.Fatalf("wire args = %+v, want [0]", w.Args)
	}
}

// TestParseSource_DrawerDismissRejectsNonDismissTrailing pins the guard:
// any other second statement is not a drawer dismiss and the closure stays
// undecodable (no wire, no error — the statement is consumed as inert).
func TestParseSource_DrawerDismissRejectsNonDismissTrailing(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (m *M) Build() {
	m.SetLayout(layout.NewVerticalLayout(0))
	stack := inputs.NewStackedWidget("main-stack")
	home := inputs.NewContainer("home-page")
	stack.AddChild(home)
	m.AddChild(stack)
	title := inputs.NewLabel("main-title", "App")
	m.AddChild(title)
	homeBtn := inputs.NewButton("main-nav-0", "Home")
	homeBtn.SubscribeClicked(func() { stack.Select(0); title.SetText("x") })
	m.AddChild(homeBtn)
}
`)
	doc, err := ParseSource("m.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Wires) != 0 {
		t.Fatalf("wires = %+v, want none (non-dismiss trailing stmt must not decode)", doc.Wires)
	}
}

// TestParseSource_SetStartIconStoresIconName pins the legacy method form:
// Button.SetStartIcon("home") lands in Props["IconName"] (via the
// StartIcon→IconName rename) instead of being silently dropped, so nav
// buttons keep their icons across a save cycle.
func TestParseSource_SetStartIconStoresIconName(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (m *M) Build() {
	m.SetLayout(layout.NewVerticalLayout(0))
	btn := inputs.NewButton("nav0", "Home")
	btn.SetStartIcon("home")
	m.AddChild(btn)
}
`)
	doc, err := ParseSource("m.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	if got, _ := doc.Root.Children[0].Props["IconName"].(string); got != "home" {
		t.Errorf("IconName = %q, want home (props=%v)", got, doc.Root.Children[0].Props)
	}
}

// TestWireDecodeLitArg covers the literal arg decoder used for wired
// method constants — notably bools, which arrive as *ast.Ident rather
// than *ast.BasicLit.
func TestWireDecodeLitArg(t *testing.T) {
	parse := func(t *testing.T, expr string) ast.Expr {
		t.Helper()
		e, err := parser.ParseExpr(expr)
		if err != nil {
			t.Fatalf("ParseExpr(%q): %v", expr, err)
		}
		return e
	}
	cases := []struct {
		expr     string
		want     interface{}
		wantType string
	}{
		{"42", 42, ""},
		{"3.5", 3.5, ""},
		{`"hi"`, "hi", ""},
		{"true", true, ""},
		{"false", false, ""},
		{"color.RGBA{R:255,G:128,B:0,A:255}", "#ff8000ff", "color.RGBA"},
		{"color.RGBA{A:0xff}", "#000000ff", "color.RGBA"},
		{"color.RGBA{}", "#000000ff", "color.RGBA"},
	}
	for _, c := range cases {
		got, ok := wireDecodeLitArg(parse(t, c.expr))
		if !ok {
			t.Errorf("%s: decode failed", c.expr)
			continue
		}
		if got.Value != c.want {
			t.Errorf("%s: got value %v (%T), want %v (%T)", c.expr, got.Value, got.Value, c.want, c.want)
		}
		if got.Type != c.wantType {
			t.Errorf("%s: got type %q, want %q", c.expr, got.Type, c.wantType)
		}
	}
	if _, ok := wireDecodeLitArg(parse(t, "someVar")); ok {
		t.Errorf("non-literal ident should not decode")
	}
}
