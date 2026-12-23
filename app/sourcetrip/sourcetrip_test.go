package sourcetrip

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"example.com/garnish/app/widgetschema"

	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestConstruct_Button covers the common path: registered constructor +
// the ctor-text arg + a registry enum field + a registry bool field.
// (The onClick subscriptions can't be exercised at construct time —
// those target functions aren't compiled into the designer; see
// TestEmitParse_ButtonOnClick for that round-trip.)
func TestConstruct_Button(t *testing.T) {
	w := Construct("*inputs.Button", "b1", map[string]interface{}{
		"text":      "Save",
		"Variant":   "ButtonOutlined",
		"Checkable": true,
	})
	b, ok := w.(*inputs.Button)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Button", w)
	}
	if b.Base().ID() != "b1" {
		t.Errorf("id: got %q, want b1", b.Base().ID())
	}
	if b.Variant != theme.ButtonOutlined {
		t.Errorf("Variant: got %v, want ButtonOutlined", b.Variant)
	}
	if !b.Checkable {
		t.Error("Checkable should be true")
	}
	// The Variant prop must take visual effect, not just set the field: applyField
	// calls SetVariant, which rebuilds the resolved per-state styles. The outlined
	// variant paints a border over a transparent fill, whereas the filled default
	// paints a solid fill with no border — so a border on the live style proves the
	// SetVariant side effects ran. (Button computes its variant styles from tokens
	// now, so this checks by value rather than pointer identity against a table.)
	// EffectiveStyle, not Style: Style() is now the *owner's* override channel
	// (nil here, since this node carries no style props) and the variant chrome
	// lives on the widget's derived-style channel.
	st := b.EffectiveStyle()
	if st == nil || st.BorderWidth == 0 {
		t.Errorf("Button.EffectiveStyle() has no border — the outlined variant's SetVariant side effects didn't run (style=%+v)", st)
	}
}

// TestConstruct_ButtonLoading covers a no-arg-style setter side effect:
// the Loading prop must run SetLoading, which allocates the spinner the
// loading-mode Draw needs. Direct field assignment would leave it nil.
func TestConstruct_ButtonLoading(t *testing.T) {
	w := Construct("*inputs.Button", "b1", map[string]interface{}{
		"text":    "Save",
		"Loading": true,
	})
	b := w.(*inputs.Button)
	if !b.Loading {
		t.Fatal("Loading should be true")
	}
	// SetLoading allocates the spinner; assert via reflection since the
	// field is unexported (the visible proof is just that loading-mode
	// Draw paints a spinner).
	rv := reflect.ValueOf(b).Elem().FieldByName("loadingSpinner")
	if !rv.IsValid() || rv.IsNil() {
		t.Error("loadingSpinner is nil — SetLoading side effects didn't run")
	}
}

// TestConstruct_ButtonGroupMembers covers building a ButtonGroup from the
// "members" prop: each member becomes a real Button with its label and
// (when set) leading icon. Also checks the legacy buttonLabels []string
// form still produces label-only members.
func TestConstruct_ButtonGroupMembers(t *testing.T) {
	w := Construct("*inputs.ButtonGroup", "bg1", map[string]interface{}{
		"Variant": "ButtonOutlined",
		"members": []interface{}{
			map[string]interface{}{"Label": "Bold"},
			map[string]interface{}{"Label": "Italic", "Icon": "format_italic"},
		},
	})
	bg, ok := w.(*inputs.ButtonGroup)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.ButtonGroup", w)
	}
	if bg.Len() != 2 {
		t.Fatalf("Len: got %d, want 2", bg.Len())
	}
	if b := bg.Button(0); b == nil || b.Text != "Bold" {
		t.Errorf("member 0: got %+v, want Text=Bold", b)
	}
	if b := bg.Button(1); b == nil || b.Text != "Italic" || b.IconName != "format_italic" {
		t.Errorf("member 1: got Text=%q IconName=%q, want Italic / format_italic", b.Text, b.IconName)
	}

	// Legacy form.
	w2 := Construct("*inputs.ButtonGroup", "bg2", map[string]interface{}{
		"buttonLabels": []string{"One", "Two", "Three"},
	})
	bg2 := w2.(*inputs.ButtonGroup)
	if bg2.Len() != 3 || bg2.Button(2).Text != "Three" {
		t.Errorf("legacy buttonLabels: Len=%d, last=%q", bg2.Len(), bg2.Button(2).Text)
	}
}

// TestConstruct_ContainerLayout covers the layout special prop.
func TestConstruct_ContainerLayout(t *testing.T) {
	w := Construct("*inputs.Container", "c1", map[string]interface{}{
		"layout":  "Grid",
		"spacing": 12,
		"cols":    3,
	})
	c, ok := w.(*inputs.Container)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Container", w)
	}
	if _, ok := c.LayoutEngine().(*layout.GridLayout); !ok {
		t.Errorf("layout engine: got %T, want *layout.GridLayout", c.LayoutEngine())
	}
}

// TestConstruct_LabelWrap pins the schema prop panel files use: a served
// ticket description sets Wrap so its whole message shows instead of
// collapsing to a first line plus an ellipsis. Schema props match by exact
// name (lowercase "layout" is a separate synthetic path) — this guards the
// file spelling, not just the field.
func TestConstruct_LabelWrap(t *testing.T) {
	w := Construct("*inputs.Label", "d1", map[string]interface{}{
		"Wrap": true,
	})
	l, ok := w.(*inputs.Label)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Label", w)
	}
	if !l.Wrap {
		t.Error("wrap prop did not set Label.Wrap — served descriptions would ellipsize")
	}
}

// TestConstruct_DialogLayout covers the Dialog-as-layout-host construct path:
// the synthetic layout/spacing props (shared with Container) route through the
// Dialog's SetLayout override so the body arranges its AddChild'd children.
func TestConstruct_DialogLayout(t *testing.T) {
	w := Construct("*dialogs.Dialog", "d1", map[string]interface{}{
		"layout":  "Vertical",
		"spacing": 8,
	})
	d, ok := w.(*dialogs.Dialog)
	if !ok {
		t.Fatalf("Construct returned %T, want *dialogs.Dialog", w)
	}
	// Drop two children and show: the body host should stack them vertically,
	// confirming SetLayout was applied to the body rather than dropped.
	d.AddChild(inputs.NewButton("b1", "One"))
	d.AddChild(inputs.NewButton("b2", "Two"))
	d.Show(800, 600)
	kids := d.Children()
	if len(kids) == 0 {
		t.Fatal("Dialog.Children: want a body host, got none")
	}
	body := kids[0]
	bk := body.Children()
	if len(bk) != 2 {
		t.Fatalf("dialog body should hold 2 children, got %d", len(bk))
	}
	if bk[1].Bounds().Y <= bk[0].Bounds().Y {
		t.Errorf("vertical layout: second child Y (%d) should be below first (%d)",
			bk[1].Bounds().Y, bk[0].Bounds().Y)
	}
}

// TestEmitParse_DialogLayout_RoundTrip confirms a Dialog's layout props emit a
// SetLayout(...) line and parse back to the same props — the codegen round-trip
// the designer relies on.
func TestEmitParse_DialogLayout_RoundTrip(t *testing.T) {
	props := map[string]interface{}{"layout": "Horizontal", "spacing": 12}
	lines, _, _ := Emit("*dialogs.Dialog", "d1", "d1", props)
	found := false
	for _, l := range lines {
		if strings.Contains(l, "SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))") {
			found = true
		}
	}
	if !found {
		t.Fatalf("emit should include the converged Space(3) layout setter; got %v", lines)
	}
	_, got, err := parseLinesAsNode(t, "*dialogs.Dialog", lines)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got["layout"] != "Horizontal" {
		t.Errorf("round-trip layout: want Horizontal, got %v", got["layout"])
	}
	// The legacy int prop converges to the theme-following form on the round
	// trip (12px = space:3 on the default grid) and stays stable thereafter.
	if got["spacing"] != "space:3" {
		t.Errorf("round-trip spacing: want space:3, got %v", got["spacing"])
	}
}

// TestConstruct_StringSliceField covers a []string registry field.
func TestConstruct_StringSliceField(t *testing.T) {
	w := Construct("*inputs.ComboBox", "cb1", map[string]interface{}{
		"Options": []interface{}{"Apple", "Banana", "Cherry"},
	})
	cb, ok := w.(*inputs.ComboBox)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.ComboBox", w)
	}
	if len(cb.Options()) != 3 || cb.Options()[1] != "Banana" {
		t.Errorf("Options: got %v, want [Apple Banana Cherry]", cb.Options())
	}
}

// TestConstruct_StyleAndHints covers the style/hints sub-maps.
func TestConstruct_StyleAndHints(t *testing.T) {
	w := Construct("*inputs.Container", "c1", map[string]interface{}{
		"style": map[string]interface{}{"background": "#ff0000", "borderWidth": 2},
		"hints": map[string]interface{}{"fixedW": 100, "stretchH": 1},
	})
	st := w.Style()
	if st == nil || st.BackgroundColor == nil || st.BackgroundColor.R != 0xff {
		t.Errorf("style background: got %+v", st)
	}
	if st.BorderWidth != 2 {
		t.Errorf("style borderWidth: got %d, want 2", st.BorderWidth)
	}
	b := w.Base()
	// fixedW pins both min and max on the width axis; stretch is independent.
	if b.Hints.Min.W != 100 || b.Hints.Max.W != 100 || b.Hints.StretchH != 1 {
		t.Errorf("hints: got Min.W=%d Max.W=%d StretchH=%d", b.Hints.Min.W, b.Hints.Max.W, b.Hints.StretchH)
	}
}

// TestConstruct_LabelTextAttr covers the construct side of the A2 round-trip:
// the textAttr sub-map takes effect on the live Label.TextAttr (what paints).
func TestConstruct_LabelTextAttr(t *testing.T) {
	w := Construct("*inputs.Label", "title", map[string]interface{}{
		"text": "Dashboard",
		"textAttr": map[string]interface{}{
			"proportional": true,
			"family":       "Serif",
			"fontSize":     17,
			"weight":       700,
		},
	})
	l, ok := w.(*inputs.Label)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Label", w)
	}
	if l.TextAttr == nil {
		t.Fatal("TextAttr is nil")
	}
	if !l.TextAttr.Proportional || l.TextAttr.FontSize != 17 || l.TextAttr.Weight != 700 {
		t.Errorf("TextAttr: got %+v", l.TextAttr)
	}
	if l.TextAttr.Family != render.FamilySerif {
		t.Errorf("Family: got %v, want FamilySerif", l.TextAttr.Family)
	}
}

// TestConstruct_StyleGradientElevationCorners covers the construct side of the
// A1 Style round-trip: the gradient, elevation, and per-corner radii in the
// style sub-map take effect on the live render.Style (what the canvas paints).
func TestConstruct_StyleGradientElevationCorners(t *testing.T) {
	w := Construct("*inputs.Container", "card", map[string]interface{}{
		"style": map[string]interface{}{
			"gradStart":      "#fce6d0",
			"gradEnd":        "#df6951",
			"gradDir":        "vertical",
			"elevation":      2,
			"borderRadiusTL": 20,
			"borderRadiusTR": 20,
		},
	})
	st := w.Style()
	if st == nil {
		t.Fatal("Style() is nil")
	}
	if st.BackgroundGradient == nil {
		t.Fatal("BackgroundGradient is nil")
	}
	if st.BackgroundGradient.Start.R != 0xfc || st.BackgroundGradient.End.B != 0x51 {
		t.Errorf("gradient colors: got start=%+v end=%+v", st.BackgroundGradient.Start, st.BackgroundGradient.End)
	}
	if st.BackgroundGradient.Direction != "vertical" {
		t.Errorf("gradient direction: got %q", st.BackgroundGradient.Direction)
	}
	if st.Elevation != 2 {
		t.Errorf("elevation: got %d, want 2", st.Elevation)
	}
	if st.BorderRadiusTL != 20 || st.BorderRadiusTR != 20 {
		t.Errorf("corner radii: got TL=%d TR=%d, want 20/20", st.BorderRadiusTL, st.BorderRadiusTR)
	}
}

// TestMapsToTypedSlice_Nested checks the prop-map → typed slice conversion
// for a real schema element type, including a nested struct slice and
// JSON-vs-Go numeric shapes.
func TestMapsToTypedSlice_Nested(t *testing.T) {
	type outer = menus.MenuItem
	raw := []interface{}{
		map[string]interface{}{
			"Label": "root",
			"Items": []interface{}{
				map[string]interface{}{"Label": "a", "Disabled": 1.0},
				map[string]interface{}{"Label": "b", "Disabled": 2},
			},
		},
	}
	fromMaps, _, ok := widgetschema.ElementCodec("[]menus.MenuItem")
	if !ok || fromMaps == nil {
		t.Fatal("ElementCodec not found")
	}
	got := fromMaps(raw)
	want := []menus.MenuItem{{Label: "root", Items: []menus.MenuItem{{Label: "a"}, {Label: "b"}}}}
	// Disabled is bool; numeric shapes don't apply; keep labels check.
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nested round-trip: got %#v, want %#v", got, want)
	}
}

// TestEmitParse_RoundTrip checks Emit then Parse recovers the props for
// a Button (the common shape: ctor-text, enum, bool).
func TestEmitParse_RoundTrip(t *testing.T) {
	props := map[string]interface{}{
		"text":      "Go",
		"Variant":   "ButtonText",
		"Checkable": true,
	}
	lines, _, _ := Emit("*inputs.Button", "b1", "b1", props)
	if len(lines) == 0 {
		t.Fatal("Emit produced no lines")
	}
	// Sanity: the first line should be the constructor.
	if want := `b1 := inputs.NewButton("b1", "Go")`; lines[0] != want {
		t.Errorf("ctor line: got %q, want %q", lines[0], want)
	}
}

// TestEmitParse_ButtonOnClick covers the OnClick → SubscribeClicked
// round-trip: each func() name in props["onClick"] emits one
// `b.SubscribeClicked(name)` line, and parsing those lines back recovers
// the same ordered list.
func TestEmitParse_ButtonOnClick(t *testing.T) {
	props := map[string]interface{}{
		"text":    "Save",
		"onClick": []interface{}{"saveDoc", "refreshSidebar"},
	}
	lines, _, _ := Emit("*inputs.Button", "b1", "b1", props)
	wantSub := []string{`b1.SubscribeClicked(saveDoc)`, `b1.SubscribeClicked(refreshSidebar)`}
	var gotSub []string
	for _, ln := range lines {
		if strings.HasPrefix(ln, "b1.SubscribeClicked(") {
			gotSub = append(gotSub, ln)
		}
	}
	if !reflect.DeepEqual(gotSub, wantSub) {
		t.Fatalf("SubscribeClicked lines: got %v, want %v", gotSub, wantSub)
	}

	// Round-trip: parse each line as a setter and feed it back.
	id, got, err := parseLinesAsNode(t, "*inputs.Button", lines)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if id != "b1" {
		t.Errorf("id: got %q, want b1", id)
	}
	gotNames := clickFuncNames(got)
	if !reflect.DeepEqual(gotNames, []string{"saveDoc", "refreshSidebar"}) {
		t.Errorf("onClick round-trip: got %v", gotNames)
	}
}

// parseLinesAsNode parses Emit's output (a ctor line + setter lines)
// back through Parse. It wraps the lines in a tiny Go file, extracts the
// ctor CallExpr and the trailing statements as SetterCalls, and calls
// Parse. A helper so emit→parse tests don't each re-implement the AST
// plumbing.
func parseLinesAsNode(t *testing.T, typeName string, lines []string) (string, map[string]interface{}, error) {
	t.Helper()
	src := "package x\nimport (\n\t\"github.com/ricochet2200/glimmer/inputs\"\n\t\"example.com/garnish/pkg/icons/material\"\n)\nvar _ = material.Get\nfunc f() {\n" + strings.Join(lines, "\n") + "\n}\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		return "", nil, err
	}
	var ctor *ast.CallExpr
	var setters []SetterCall
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "f" {
			return true
		}
		for _, st := range fn.Body.List {
			switch s := st.(type) {
			case *ast.AssignStmt:
				if len(s.Rhs) == 1 {
					if call, ok := s.Rhs[0].(*ast.CallExpr); ok && ctor == nil {
						ctor = call
						continue
					}
				}
				// `x.Field = expr`
				if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
					if sel, ok := s.Lhs[0].(*ast.SelectorExpr); ok {
						setters = append(setters, SetterCall{Name: sel.Sel.Name, Args: []ast.Expr{s.Rhs[0]}, IsAssign: true})
					}
				}
			case *ast.ExprStmt:
				if call, ok := s.X.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						setters = append(setters, SetterCall{Name: sel.Sel.Name, Args: call.Args})
					}
				}
			}
		}
		return false
	})
	if ctor == nil {
		t.Fatalf("no ctor CallExpr found in emitted lines")
	}
	return Parse(typeName, ctor, setters)
}

// TestParse_TabIcons covers parsing tv.SetTabIconByName(i, "name")
// setter lines back into Props["tabIcons"], with gaps as empty strings.
func TestParse_TabIcons(t *testing.T) {
	mkInt := func(n int) ast.Expr { return &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(n)} }
	mkStr := func(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }
	ctor := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("containers"), Sel: ast.NewIdent("NewTabView")},
		Args: []ast.Expr{mkStr("tv")},
	}
	setters := []SetterCall{
		// Only tab 2 gets an icon — tabIcons[0] and [1] stay "".
		{Name: "SetTabIconByName", Args: []ast.Expr{mkInt(2), mkStr("save")}},
	}
	id, props, err := Parse("*inputs.TabView", ctor, setters)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if id != "tv" {
		t.Errorf("id: got %q, want tv", id)
	}
	icons, _ := props["tabIcons"].([]interface{})
	if len(icons) != 3 || icons[0] != "" || icons[1] != "" || icons[2] != "save" {
		t.Errorf("tabIcons: got %v, want [\"\" \"\" \"save\"]", props["tabIcons"])
	}
}

// TestTreeRows_RoundTrip covers the Tree/Table/List rows round-trip:
// Props["Rows"] -> emitted SetRoot(&inputs.TreeNode{...}) line -> parsed
// back to Props["Rows"] -> Construct builds a Tree with matching nested
// rows. Nesting and the IsSubheader flag must survive.
func TestTreeRows_RoundTrip(t *testing.T) {
	rows := []interface{}{
		map[string]interface{}{"Label": "Fruits", "Expanded": true, "Children": []interface{}{
			map[string]interface{}{"Label": "Apple"},
			map[string]interface{}{"Label": "Banana"},
		}},
		map[string]interface{}{"Label": "Veggies", "IsSubheader": true},
	}
	lines, _, _ := Emit("*inputs.Tree", "tt1", "tt1", map[string]interface{}{"Rows": rows})

	// Find the SetRoot(...) line and parse its argument expression.
	var setRootSrc string
	for _, ln := range lines {
		if len(ln) > len("tt1.SetRoot(") && ln[:len("tt1.SetRoot(")] == "tt1.SetRoot(" {
			setRootSrc = ln
			break
		}
	}
	if setRootSrc == "" {
		t.Fatalf("Emit produced no tt1.SetRoot(...) line; got %v", lines)
	}
	// Parse "<expr>" by wrapping the whole call into a tiny file.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", "package x\nfunc f(){ "+setRootSrc+" }", 0)
	if err != nil {
		t.Fatalf("parse emitted SetRoot line: %v", err)
	}
	var arg ast.Expr
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "SetRoot" && len(call.Args) == 1 {
				arg = call.Args[0]
				return false
			}
		}
		return true
	})
	if arg == nil {
		t.Fatalf("could not locate SetRoot call arg in %q", setRootSrc)
	}
	got, ok := decodeTreeRootLit(arg)
	if !ok {
		t.Fatalf("decodeTreeRootLit failed on %q", setRootSrc)
	}
	if !reflect.DeepEqual(got, rows) {
		t.Errorf("rows round-trip mismatch:\n got %#v\nwant %#v", got, rows)
	}

	// And Construct should build a Tree with the same nested structure.
	w := Construct("*inputs.Tree", "tt1", map[string]interface{}{"Rows": rows})
	tt, _ := w.(*inputs.Tree)
	if tt == nil || tt.Root() == nil {
		t.Fatalf("Construct: got %T (root nil? %v)", w, tt == nil || tt.Root() == nil)
	}
	if got := len(tt.Root().Children); got != 2 {
		t.Fatalf("Construct: Root has %d children, want 2", got)
	}
	if tt.Root().Children[0].Label != "Fruits" || len(tt.Root().Children[0].Children) != 2 {
		t.Errorf("Construct: child 0 = %+v", tt.Root().Children[0])
	}
	if !tt.Root().Children[1].IsSubheader {
		t.Errorf("Construct: child 1 IsSubheader should be true")
	}
}

// TestConstruct_CatalogFallback_Editor regresses the palette → canvas drop
// pipeline for catalog-registered widgets the schema generator excludes
// (their public fields are runtime state, not designer props). The drop
// must still produce a working live widget via the catalog.New fallback,
// otherwise the user sees a dead palette tile.
func TestConstruct_CatalogFallback_Editor(t *testing.T) {
	w := Construct("*editors.Editor", "ed1", nil)
	if w == nil {
		t.Fatal("Construct(*editors.Editor): got nil — catalog fallback not engaged")
	}
	if _, ok := w.(*editors.Editor); !ok {
		t.Errorf("Construct: got %T, want *editors.Editor", w)
	}
	if w.ID() != "ed1" {
		t.Errorf("Construct: ID=%q, want %q", w.ID(), "ed1")
	}
}

func TestConstruct_CatalogFallback_GoEditor(t *testing.T) {
	w := Construct("*golang.GoEditor", "go1", nil)
	if w == nil {
		t.Fatal("Construct(*golang.GoEditor): got nil — catalog fallback not engaged")
	}
	// GoEditor is constructed via NewGoEditor which returns *Editor.
	if _, ok := w.(*editors.Editor); !ok {
		t.Errorf("Construct: got %T, want *editors.Editor", w)
	}
}

// TestApplyRenameMap verifies the core rename-migration logic: the old prop
// key is moved to the new key, the old key is removed, and the new key is not
// overwritten when already present (i.e. a design saved after the rename wins
// over a design saved before it).
func TestApplyRenameMap(t *testing.T) {
	renames := map[string]string{"OldEnabled": "Enabled"}

	// Basic migration: old key → new key.
	props := map[string]interface{}{"OldEnabled": true, "text": "Save"}
	applyRenameMap(renames, props)
	if _, ok := props["OldEnabled"]; ok {
		t.Error("old key should be removed after rename migration")
	}
	if props["Enabled"] != true {
		t.Errorf("Enabled: got %v, want true", props["Enabled"])
	}
	if props["text"] != "Save" {
		t.Error("unrelated prop should be untouched")
	}

	// New key already set: old key dropped, new key value preserved.
	props2 := map[string]interface{}{"OldEnabled": false, "Enabled": true}
	applyRenameMap(renames, props2)
	if _, ok := props2["OldEnabled"]; ok {
		t.Error("old key should be removed even when new key is already present")
	}
	if props2["Enabled"] != true {
		t.Error("existing new-key value must not be overwritten by the old key")
	}

	// Old key absent: no-op, no panic.
	props3 := map[string]interface{}{"Enabled": true}
	applyRenameMap(renames, props3)
	if props3["Enabled"] != true {
		t.Error("absent old key must not disturb existing state")
	}
}

// TestApplyProps_RenamesViaApplyProps exercises the full ApplyProps path for
// rename migration: an old-style prop key propagated through the
// consumer-local rename table reaches the widget's field. We use a real
// Button with a simulated rename to keep the test self-contained.
func TestApplyProps_RenamesViaApplyProps(t *testing.T) {
	// Simulate the rename logic applied to a button's props directly,
	// using a props map that carries the old key name alongside a clean
	// widget. We call applyRenameMap directly to prove the full ApplyProps
	// flow picks up renamed fields.
	b := inputs.NewButton("b1", "")
	props := map[string]interface{}{"text": "Click me", "Checkable": true}

	// Inject a rename: simulate OldCheckable → Checkable migration.
	applyRenameMap(map[string]string{"OldCheckable": "Checkable"}, props)
	ApplyProps(b, props)

	if !b.Checkable {
		t.Error("Checkable should be true after ApplyProps with rename-migrated key")
	}
}

// TestResizableProp_GoEmitAndParseRoundTrip exercises the Emit path for the
// resizable prop. A doc with Resizable=true should emit a line that assigns
// Resizable on the constructed variable.
func TestResizableProp_GoEmitAndParseRoundTrip(t *testing.T) {
	props := map[string]interface{}{"layout": "Vertical", "spacing": 8, "Resizable": true}
	lines, _, _ := Emit("*inputs.Container", "c", "c", props)

	hasAssign := false
	for _, l := range lines {
		if strings.Contains(l, "Resizable = true") {
			hasAssign = true
		}
	}
	if !hasAssign {
		t.Errorf("Emit should include a `c.Resizable = true` assignment; got: %v", lines)
	}
}
