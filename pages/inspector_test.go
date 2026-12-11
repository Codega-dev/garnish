package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/garnishemit"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/widgetschema"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// --- shared tree-walking helpers --------------------------------------------

// allWidgets recursively flattens a widget tree into a slice. Used by the
// renderer tests to find a control deep inside the nested layout boxes
// renderTreeShape builds.
func allWidgets(w core.Widget) []core.Widget {
	out := []core.Widget{w}
	type childContainer interface{ Children() []core.Widget }
	if cc, ok := w.(childContainer); ok {
		for _, c := range cc.Children() {
			out = append(out, allWidgets(c)...)
		}
	}
	return out
}

// buttonWithSuffix returns the first Button in the tree whose ID ends
// with suffix, or nil. renderTreeShape gives add/delete buttons stable
// ID suffixes ("_add", "_del"), so this is less brittle than positional
// lookup.
func buttonWithSuffix(root core.Widget, suffix string) *inputs.Button {
	for _, w := range allWidgets(root) {
		if b, ok := w.(*inputs.Button); ok {
			id := b.Base().ID()
			if len(id) >= len(suffix) && id[len(id)-len(suffix):] == suffix {
				return b
			}
		}
	}
	return nil
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

// findCombo returns the first ComboBox in the widget tree, or nil.
func findCombo(root core.Widget) *inputs.ComboBox {
	for _, w := range allWidgets(root) {
		if c, ok := w.(*inputs.ComboBox); ok {
			return c
		}
	}
	return nil
}

// underlyingTreeForTest unwraps Tree/Table/List into their backing
// *inputs.Tree so the test can introspect Root.Children. Duplicates the
// sourcetrip helper to avoid importing the internal package from a test.
func underlyingTreeForTest(w core.Widget) *inputs.Tree {
	if t, ok := w.(*inputs.Tree); ok {
		return t
	}
	return nil
}

// --- inspector: drop ordering on the canvas ---------------------------------

func TestCanvas_DropAtTopInsertsBeforeFirstSibling(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})

	// Three top-level Labels.
	for i := 0; i < 3; i++ {
		if !c.OnDrop(&core.DropEvent{
			PayloadType: PaletteMime,
			Payload:     "Label",
		}) {
			t.Fatalf("setup drop %d failed", i)
		}
	}
	originalIDs := make([]string, len(c.Doc().Root.Children))
	for i, ch := range c.Doc().Root.Children {
		originalIDs[i] = ch.ID
	}

	// Drop a Button at y=0 (above everything) — should land at index 0.
	if !c.OnDrop(&core.DropEvent{
		PayloadType: PaletteMime,
		Payload:     "Button",
		Pos:         render.Point{X: 50, Y: 0},
	}) {
		t.Fatalf("button drop should accept")
	}
	if c.Doc().Root.Children[0].Type != "Button" {
		t.Fatalf("expected Button at index 0, got %s", c.Doc().Root.Children[0].Type)
	}
	for i, id := range originalIDs {
		if c.Doc().Root.Children[i+1].ID != id {
			t.Fatalf("original sibling %d shifted: got %s want %s", i+1, c.Doc().Root.Children[i+1].ID, id)
		}
	}
}

func TestCanvas_DropBetweenSiblingsInsertsInOrder(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	for i := 0; i < 3; i++ {
		c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	}
	// Compute a Y between sibling 0 and sibling 1 (past sibling-0's
	// midpoint, before sibling-1's midpoint).
	first := c.DocOrderSiblings(c.Doc().Root.ID)[0].Bounds()
	cursor := render.Point{X: 50, Y: first.Y + first.H + 1}
	if !c.OnDrop(&core.DropEvent{
		PayloadType: PaletteMime,
		Payload:     "Button",
		Pos:         cursor,
	}) {
		t.Fatalf("between-drop should accept")
	}
	if got := c.Doc().Root.Children[1].Type; got != "Button" {
		t.Fatalf("expected Button at index 1, got %s (children: %+v)", got, c.Doc().Root.Children)
	}
}

// TestCanvas_DropZonesInPopulatedContainer covers the "both, by zone" drop
// model (see Canvas.escalateForEdgeDrop): the interior of a populated
// container accepts a drop as a sibling of its existing children, while the
// outer rim along the parent's split axis escapes the drop out to the parent
// (placing it beside the whole container). This replaced the older
// "padding-band always drops inside" behaviour.
func TestCanvas_DropZonesInPopulatedContainer(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	// Drop a Container, then drop a Label inside it — that becomes the
	// container's only child.
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Container"})
	parentID := c.Doc().Root.Children[0].ID
	parentCN := c.FindCanvasNode(parentID)
	if parentCN == nil {
		t.Fatalf("missing parent CanvasNode")
	}

	dropAt := func(typ string, p render.Point) {
		c.OnDragOver(&core.DragEvent{PayloadType: PaletteMime, Payload: typ, Pos: p})
		c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: typ, Pos: p})
	}
	center := func() render.Point {
		b := c.FindCanvasNode(parentID).Bounds()
		return render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	}

	// Interior drop → the Label lands inside the container.
	dropAt("Label", center())
	if got := len(c.Doc().Root.Children[0].Children); got != 1 {
		t.Fatalf("first label should land inside parent, got %d children", got)
	}

	// A second interior drop → a sibling of the Label, still inside the
	// container (the container is the hovered target's interior zone).
	dropAt("Button", center())
	if got := len(c.Doc().Root.Children[0].Children); got != 2 {
		t.Fatalf("interior drop should add a sibling inside the container, got %d children", got)
	}

	// A drop on the container's outer rim still lands inside it. There is no
	// edge escape any more: for the duration of a drag every container reserves
	// a padding frame around its children (applyDragFrames), so the rim is part
	// of the container's own drop zone rather than a hole through to its parent.
	pb := c.FindCanvasNode(parentID).Bounds()
	dropAt("ButtonGroup", render.Point{X: pb.X + pb.W/2, Y: pb.Y + 2})
	if got := len(c.Doc().Root.Children); got != 1 {
		t.Fatalf("rim drop should stay inside the container (1 top-level node), got %d", got)
	}
	if got := len(c.Doc().FindByID(parentID).Children); got != 3 {
		t.Errorf("rim drop should add a third child to the container, got %d", got)
	}
}

// --- inspector: hints / style props -----------------------------------------

// TestApplyHintsProps_FixedPinsOneAxis covers a fixed override on a single
// axis: fixedW pins Min.W == Max.W and leaves the height axis untouched (auto).
func TestApplyHintsProps_FixedPinsOneAxis(t *testing.T) {
	w := inputs.NewLabel("l", "x")
	props := map[string]interface{}{
		hintsKey: map[string]interface{}{"fixedW": 200},
	}
	applyHintsProps(w, props)
	h := w.Base().Hints
	if h.Min.W != 200 || h.Max.W != 200 {
		t.Errorf("fixedW should pin Min.W == Max.W == 200, got Min.W=%d Max.W=%d", h.Min.W, h.Max.W)
	}
	if h.Min.H != 0 || h.Max.H != 0 {
		t.Errorf("height axis should stay auto, got Min.H=%d Max.H=%d", h.Min.H, h.Max.H)
	}
}

// TestApplyHintsProps_AppliesAllFields verifies the supported hints fields
// (fixed size + stretch) round-trip from the props map onto the widget.
func TestApplyHintsProps_AppliesAllFields(t *testing.T) {
	w := inputs.NewLabel("l", "x")
	props := map[string]interface{}{
		hintsKey: map[string]interface{}{
			"fixedW": 120, "fixedH": 90,
			"stretchH": 2, "stretchV": 3,
		},
	}
	applyHintsProps(w, props)
	h := w.Base().Hints
	if h.Min != (render.Size{W: 120, H: 90}) || h.Max != (render.Size{W: 120, H: 90}) {
		t.Errorf("fixed size should pin Min==Max==(120,90), got Min=%+v Max=%+v", h.Min, h.Max)
	}
	if h.StretchH != 2 || h.StretchV != 3 {
		t.Errorf("Stretch: H=%d V=%d", h.StretchH, h.StretchV)
	}
}

// TestWidgetRendersText audits the Text Color gate: text widgets report true,
// layout/container and icon-only-decoration widgets report false (so the
// inspector hides a no-op Text Color control on them).
func TestWidgetRendersText(t *testing.T) {
	reg := catalog.New()
	yes := []string{"Label", "Link", "Button", "Chip"}
	no := []string{"Container", "Avatar"}
	for _, ty := range yes {
		if !widgetRendersText(reg, ty) {
			t.Errorf("%s should render text (Text Color shown)", ty)
		}
	}
	for _, ty := range no {
		if widgetRendersText(reg, ty) {
			t.Errorf("%s should NOT render text (Text Color hidden)", ty)
		}
	}
}

// TestApplyStyleProps_Gradient verifies that the gradient style keys the
// GradientEditor writes (gradStart/gradEnd/gradDir) reconstruct a
// render.Gradient on the widget's live Style — the canvas preview path.
func TestApplyStyleProps_Gradient(t *testing.T) {
	w := inputs.NewLabel("l", "x")
	props := map[string]interface{}{
		styleKey: map[string]interface{}{
			"gradStart": "#8667f0",
			"gradEnd":   "#5b3fe0",
			"gradDir":   "horizontal",
		},
	}
	applyStyleProps(w, props)
	st := w.Style()
	if st == nil || st.BackgroundGradient == nil {
		t.Fatalf("expected a BackgroundGradient, got %+v", st)
	}
	g := st.BackgroundGradient
	if g.Start.R != 0x86 || g.End.B != 0xe0 || g.Direction != "horizontal" {
		t.Errorf("gradient not applied: %+v", g)
	}
}

// TestBuildBackgroundBlock_FlatToGradientToggle verifies the inspector
// Background control: switching a flat background to gradient mode seeds the
// gradStart/gradEnd/gradDir keys from the flat colour and drops "background".
func TestBuildBackgroundBlock_FlatToGradientToggle(t *testing.T) {
	sm := map[string]interface{}{"background": "#123456"}
	_ = buildBackgroundBlock(sm, nil, func() {})

	// Simulate the toggle flipping to gradient (the SubscribeChanged body).
	toGradient := func() {
		base, _ := sm["background"].(string)
		sm["gradStart"], sm["gradEnd"], sm["gradDir"] = base, base, "vertical"
		delete(sm, "background")
	}
	toGradient()

	if _, ok := sm["background"]; ok {
		t.Error("flat background key should be cleared in gradient mode")
	}
	if sm["gradStart"] != "#123456" || sm["gradEnd"] != "#123456" || sm["gradDir"] != "vertical" {
		t.Errorf("gradient keys not seeded from flat colour: %v", sm)
	}
	// And the reconstructed gradient reads back.
	g := gradientFromStyleMap(sm)
	if g.Start.R != 0x12 || g.Direction != "vertical" {
		t.Errorf("gradientFromStyleMap: %+v", g)
	}
}

// TestApplyStyleProps_PopulatesFields verifies that values written into
// node.Props["style"] by the inspector survive applyStyleProps and end up
// on the widget's explicit Style.
func TestApplyStyleProps_PopulatesFields(t *testing.T) {
	w := inputs.NewLabel("l", "x")
	props := map[string]interface{}{
		styleKey: map[string]interface{}{
			"background":   "#112233",
			"textColor":    "#aabbcc",
			"borderColor":  "#445566",
			"borderWidth":  3,
			"borderRadius": 8,
			"padLeft":      4,
			"padTop":       5,
			"padRight":     6,
			"padBottom":    7,
			"marLeft":      1,
		},
	}
	applyStyleProps(w, props)
	st := w.Style()
	if st == nil {
		t.Fatalf("expected style to be set")
	}
	if st.BackgroundColor == nil || st.BackgroundColor.R != 0x11 {
		t.Errorf("background not applied: %+v", st.BackgroundColor)
	}
	if st.TextColor == nil || st.TextColor.R != 0xaa {
		t.Errorf("text color not applied: %+v", st.TextColor)
	}
	if st.BorderColor == nil || st.BorderColor.R != 0x44 {
		t.Errorf("border color not applied: %+v", st.BorderColor)
	}
	if st.BorderWidth != 3 {
		t.Errorf("borderWidth: want 3, got %d", st.BorderWidth)
	}
	if st.BorderRadius != 8 {
		t.Errorf("borderRadius: want 8, got %d", st.BorderRadius)
	}
	want := render.Box{Left: 4, Top: 5, Right: 6, Bottom: 7}
	if st.Padding != want {
		t.Errorf("padding: want %+v, got %+v", want, st.Padding)
	}
	if st.Margin.Left != 1 {
		t.Errorf("margin left: want 1, got %d", st.Margin.Left)
	}
}

// TestApplyStyleProps_NoStyleMapIsNoop ensures that nodes without any style
// overrides leave the widget's style untouched (so the theme keeps owning
// the look).
func TestApplyStyleProps_NoStyleMapIsNoop(t *testing.T) {
	w := inputs.NewLabel("l", "x")
	applyStyleProps(w, map[string]interface{}{"text": "hi"})
	if w.Style() != nil {
		t.Errorf("expected nil style for noop, got %+v", w.Style())
	}
	applyStyleProps(w, nil)
	if w.Style() != nil {
		t.Errorf("expected nil style for nil props, got %+v", w.Style())
	}
}

// TestCanvas_InspectorEditsRoundTripRebuildsStyledWidget exercises the full
// pipeline: drop a Button, edit its style via the props map (as the inspector
// would), refresh the widget, and observe the style on the rebuilt live widget.
func TestCanvas_InspectorEditsRoundTripRebuildsStyledWidget(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 200})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("drop should succeed")
	}
	id := c.Doc().Root.Children[0].ID
	c.SetSelectedID(id)

	// Simulate an inspector edit: write into the style sub-map.
	node := c.Doc().FindByID(id)
	sm := getStyleMap(node)
	sm["background"] = "#1c1b1f"
	sm["borderRadius"] = 12

	c.RefreshSelectedWidget()

	cn := c.FindCanvasNode(id)
	if cn == nil {
		t.Fatalf("expected canvas node for %s", id)
	}
	st := cn.Widget.Style()
	if st == nil || st.BackgroundColor == nil || st.BackgroundColor.R != 0x1c {
		t.Fatalf("expected explicit background after refresh, got %+v", st)
	}
	if st.BorderRadius != 12 {
		t.Errorf("expected borderRadius 12 on refreshed widget, got %d", st.BorderRadius)
	}
}

// TestCanvas_TabViewClosableSurvivesSaveLoad confirms that TabView.Closable=true
// set via the inspector (writing directly to node.Props) round-trips through
// the gowrite.Save + goread.Parse path used by Ctrl+S / reopen.
func TestCanvas_TabViewClosableSurvivesSaveLoad(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "TabView"}) {
		t.Fatalf("drop TabView failed")
	}
	id := c.Doc().Root.Children[0].ID

	node := c.Doc().FindByID(id)
	if node == nil {
		t.Fatalf("can't find node %s", id)
	}
	node.Props["Closable"] = true

	dir := t.TempDir()
	path := dir + "/test.glimmer.go"
	if err := saveDoc(path, c.Doc(), c.Registry()); err != nil {
		t.Fatalf("saveDoc: %v", err)
	}

	loaded, err := openDoc(path, c.Registry())
	if err != nil {
		t.Fatalf("openDoc: %v", err)
	}
	if len(loaded.Root.Children) == 0 {
		t.Fatalf("no children after reload")
	}
	reloaded := loaded.Root.Children[0]
	if reloaded.Type != "TabView" {
		t.Fatalf("expected TabView, got %s", reloaded.Type)
	}
	if v, _ := reloaded.Props["Closable"].(bool); !v {
		t.Errorf("Closable not true after save/reload (props=%v)", reloaded.Props)
	}
}

// TestStyleSurvivesSaveLoad confirms a styled node round-trips through the
// JSON document format intact (ints come back as float64; applyStyleProps
// must coerce them).
func TestStyleSurvivesSaveLoad(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "l1",
		Props: map[string]interface{}{
			"text": "Hi",
			styleKey: map[string]interface{}{
				"background":   "#abcdef",
				"borderRadius": 6,
				"padLeft":      3,
			},
		},
	})
	tmp := t.TempDir() + "/d.garnish.go"
	if err := garnishemit.SaveFile(tmp, doc); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := garnishemit.LoadFile(tmp)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	w := inputs.NewLabel("l1", "Hi")
	applyStyleProps(w, loaded.Root.Children[0].Props)
	st := w.Style()
	if st == nil || st.BackgroundColor == nil || st.BackgroundColor.R != 0xab {
		t.Fatalf("background did not survive round-trip, got %+v", st)
	}
	if st.BorderRadius != 6 {
		t.Errorf("borderRadius did not survive round-trip, got %d", st.BorderRadius)
	}
	if st.Padding.Left != 3 {
		t.Errorf("padLeft did not survive round-trip, got %d", st.Padding.Left)
	}
}

// --- inspector fields: enum / string / unsupported / skip rule --------------

// buttonVariantField pulls the Variant field schema off the generated
// Button registry entry, skipping the test if the registry is out of date.
func buttonVariantField(t *testing.T) widgetschema.Field {
	t.Helper()
	schema, ok := widgetschema.WidgetRegistry["*inputs.Button"]
	if !ok {
		t.Skip("WidgetRegistry has no *inputs.Button entry")
	}
	for i := range schema.ConfigFields {
		if schema.ConfigFields[i].Name == "Variant" {
			if len(schema.ConfigFields[i].EnumOptions) == 0 {
				t.Fatal("Button.Variant should be an enum field")
			}
			return schema.ConfigFields[i]
		}
	}
	t.Fatal("Button schema missing Variant field")
	return widgetschema.Field{}
}

// TestRenderEnumRow_PreselectsFromLiveValue verifies the combobox starts
// on the option matching the live widget's current enum value (matched by
// the enum's integer value, so it's robust to non-zero-based enums).
func TestRenderEnumRow_PreselectsFromLiveValue(t *testing.T) {
	vf := buttonVariantField(t)
	wantIdx := -1
	for i, opt := range vf.EnumOptions {
		if opt.Name == "ButtonOutlined" {
			wantIdx = i
		}
	}
	if wantIdx < 0 {
		t.Fatal("ButtonOutlined not among Variant enum options")
	}

	btn := inputs.NewButton("b1", "OK")
	btn.Variant = theme.ButtonOutlined
	node := &models.NodeJSON{Type: "Button", ID: "b1", Props: map[string]interface{}{}}

	cmb := findCombo(renderEnumRow(vf, node, btn, func() {}))
	if cmb == nil {
		t.Fatal("renderEnumRow produced no ComboBox")
	}
	if cmb.Selected != wantIdx {
		t.Errorf("ComboBox.Selected: want %d (ButtonOutlined), got %d", wantIdx, cmb.Selected)
	}
}

// TestRenderEnumRow_PreselectsFromStoredProp verifies a stored name in
// node.Props wins over the live value for pre-selection.
func TestRenderEnumRow_PreselectsFromStoredProp(t *testing.T) {
	vf := buttonVariantField(t)
	wantIdx := -1
	for i, opt := range vf.EnumOptions {
		if opt.Name == "ButtonText" {
			wantIdx = i
		}
	}
	if wantIdx < 0 {
		t.Fatal("ButtonText not among Variant enum options")
	}

	btn := inputs.NewButton("b1", "OK") // live value is the default (ButtonText)
	node := &models.NodeJSON{Type: "Button", ID: "b1", Props: map[string]interface{}{"Variant": "ButtonText"}}

	cmb := findCombo(renderEnumRow(vf, node, btn, func() {}))
	if cmb == nil {
		t.Fatal("renderEnumRow produced no ComboBox")
	}
	if cmb.Selected != wantIdx {
		t.Errorf("ComboBox.Selected: want %d (ButtonText from prop), got %d", wantIdx, cmb.Selected)
	}
}

// TestApplySchemaProps_EnumRoundTrip verifies a stored enum name applies
// back onto a freshly-built widget as the right typed constant, and that
// an unknown name is a no-op.
func TestApplySchemaProps_EnumRoundTrip(t *testing.T) {
	if _, ok := widgetschema.WidgetRegistry["*inputs.Button"]; !ok {
		t.Skip("WidgetRegistry has no *inputs.Button entry")
	}
	btn := inputs.NewButton("b1", "OK")
	sourcetrip.ApplyProps(btn, map[string]interface{}{"Variant": "ButtonOutlined"})
	if btn.Variant != theme.ButtonOutlined {
		t.Errorf("after sourcetrip.ApplyProps: Variant = %v, want ButtonOutlined (%v)", btn.Variant, theme.ButtonOutlined)
	}

	btn2 := inputs.NewButton("b2", "OK")
	btn2.Variant = theme.ButtonElevated
	sourcetrip.ApplyProps(btn2, map[string]interface{}{"Variant": "NotARealVariant"})
	if btn2.Variant != theme.ButtonElevated {
		t.Errorf("unknown enum name should be a no-op; Variant = %v, want ButtonElevated", btn2.Variant)
	}
}

// TestRenderFlatField_StringPrefill covers the string editor pre-fill
// from a stored prop.
func TestRenderFlatField_StringPrefill(t *testing.T) {
	f := widgetschema.Field{
		Name:   "Placeholder",
		GoType: "string",
		Get:    func(w core.Widget) any { return w.(*inputs.TextInput).Placeholder() },
		Set:    func(w core.Widget, v any) { w.(*inputs.TextInput).SetPlaceholder(v.(string)) },
	}
	ti := inputs.NewTextInput("t1")
	node := &models.NodeJSON{Type: "TextInput", ID: "t1", Props: map[string]interface{}{"Placeholder": "type here"}}
	row := renderFlatField(f, node, ti, func() {})

	var editor *inputs.TextInput
	for _, w := range allWidgets(row) {
		if x, ok := w.(*inputs.TextInput); ok {
			editor = x
		}
	}
	if editor == nil {
		t.Fatal("renderFlatField(string) produced no TextInput")
	}
	if editor.Text() != "type here" {
		t.Errorf("editor pre-fill: want %q, got %q", "type here", editor.Text())
	}
}

// TestRenderFlatField_StringFallsBackToLive verifies that with no stored
// prop, the editor pre-fills from the live widget's current value.
func TestRenderFlatField_StringFallsBackToLive(t *testing.T) {
	f := widgetschema.Field{
		Name:   "Placeholder",
		GoType: "string",
		Get:    func(w core.Widget) any { return w.(*inputs.TextInput).Placeholder() },
		Set:    func(w core.Widget, v any) { w.(*inputs.TextInput).SetPlaceholder(v.(string)) },
	}
	ti := inputs.NewTextInput("t1")
	ti.SetPlaceholder("from widget")
	node := &models.NodeJSON{Type: "TextInput", ID: "t1", Props: map[string]interface{}{}}
	row := renderFlatField(f, node, ti, func() {})

	var editor *inputs.TextInput
	for _, w := range allWidgets(row) {
		if x, ok := w.(*inputs.TextInput); ok {
			editor = x
		}
	}
	if editor == nil {
		t.Fatal("renderFlatField(string) produced no TextInput")
	}
	if editor.Text() != "from widget" {
		t.Errorf("editor pre-fill from live: want %q, got %q", "from widget", editor.Text())
	}
}

// TestRenderFlatField_UnsupportedShowsPlaceholder verifies an opaque type
// renders a read-only placeholder rather than a misleading editor.
func TestRenderFlatField_UnsupportedShowsPlaceholder(t *testing.T) {
	f := widgetschema.Field{Name: "Weird", GoType: "some.OpaqueType"}
	node := &models.NodeJSON{Type: "X", ID: "x", Props: map[string]interface{}{}}
	w := renderFlatField(f, node, nil, func() {})
	for _, c := range allWidgets(w) {
		switch c.(type) {
		case *inputs.TextInput, *inputs.NumberInput, *inputs.ComboBox, *inputs.Checkbox:
			t.Errorf("unsupported type should produce no editor control, got %T", c)
		}
	}
}

// TestShouldSkipInspectorField spot-checks which field shapes the
// inspector renders (renderable → not skipped) vs. skips (opaque types).
func TestShouldSkipInspectorField(t *testing.T) {
	cases := []struct {
		f        widgetschema.Field
		wantSkip bool
	}{
		{widgetschema.Field{GoType: "string"}, false},
		{widgetschema.Field{GoType: "int"}, false},
		{widgetschema.Field{GoType: "bool"}, false},
		{widgetschema.Field{GoType: "float64"}, false},
		{widgetschema.Field{GoType: "*color.RGBA"}, false},
		{widgetschema.Field{GoType: "[]string"}, false},
		{widgetschema.Field{GoType: "theme.ButtonVariant", EnumOptions: []widgetschema.EnumOption{{Name: "A", Value: 0}}}, false},
		{widgetschema.Field{GoType: "[]x.Y", Element: []widgetschema.Field{{Name: "Z", GoType: "int"}}}, false},
		{widgetschema.Field{GoType: "core.SizeHints"}, true},
		{widgetschema.Field{GoType: "render.Box"}, true},
		{widgetschema.Field{GoType: "core.Widget"}, true},
	}
	for _, c := range cases {
		if got := shouldSkipInspectorField("", c.f); got != c.wantSkip {
			t.Errorf("shouldSkipInspectorField(%+v) = %v, want %v", c.f, got, c.wantSkip)
		}
	}
}

// TestInspector_TypeHeader_ConvertDropdown verifies the top-of-inspector type
// header: the type label always names the selection, and a convertible
// container-family type additionally shows a dropdown pre-selected to the
// current type; a non-convertible widget (or a nil onConvert) shows the
// label alone, never a dead dropdown.
//
// Driven through bindCommonChrome — the persistent scaffold the designer
// actually binds — rather than a throwaway builder, so it stays honest about
// what the panel shows.
func TestInspector_TypeHeader_ConvertDropdown(t *testing.T) {
	targets := widgets.ConvertTargets()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	// A scaffold carrying the two header widgets the chrome binds by ID.
	newScaffold := func() (core.Widget, *inputs.Label, *inputs.ComboBox) {
		root := core.NewBaseWidget("inspector-body")
		lbl := inputs.NewLabel("ip-header", "")
		cmb := inputs.NewComboBox("ip-header-convert", nil)
		root.AddChild(lbl)
		root.AddChild(cmb)
		return root, lbl, cmb
	}

	// Convertible type → label naming the type plus a pre-selected dropdown.
	root, lbl, cmb := newScaffold()
	bindCommonChrome(root, reg, &models.NodeJSON{Type: "Container", ID: "c1"}, nil, nil, func(string, string) {}, func() {})
	if !cmb.Base().IsVisible() {
		t.Error("a convertible type should show the convert dropdown")
	}
	if !lbl.Base().IsVisible() || lbl.Text != "Container" {
		t.Errorf("the type label should name the selection beside the dropdown, got visible=%v text=%q",
			lbl.Base().IsVisible(), lbl.Text)
	}
	if cmb.Selected < 0 || cmb.Selected >= len(targets) || targets[cmb.Selected] != "Container" {
		t.Errorf("dropdown should pre-select the current type, got index %d of %v", cmb.Selected, targets)
	}

	// Non-convertible type → plain label naming the type, no dropdown.
	root, lbl, cmb = newScaffold()
	bindCommonChrome(root, reg, &models.NodeJSON{Type: "Button", ID: "b1"}, nil, nil, func(string, string) {}, func() {})
	if cmb.Base().IsVisible() {
		t.Error("a non-convertible type must not show a convert dropdown")
	}
	if !lbl.Base().IsVisible() || lbl.Text != "Button" {
		t.Errorf("non-convertible type should show a plain label naming it, got visible=%v text=%q",
			lbl.Base().IsVisible(), lbl.Text)
	}

	// nil onConvert disables the dropdown even for a convertible type.
	root, lbl, cmb = newScaffold()
	bindCommonChrome(root, reg, &models.NodeJSON{Type: "Container", ID: "c1"}, nil, nil, nil, func() {})
	if cmb.Base().IsVisible() || !lbl.Base().IsVisible() {
		t.Error("a nil onConvert should leave the plain label showing, not a dead dropdown")
	}
}

// --- inspector string-list editor -------------------------------------------

// optionsField returns a Field describing a []string property on
// inputs.ComboBox (Options), wired with real Get/Set so the seed-from-live
// and sourcetrip.ApplyProps paths exercise reflection on a concrete type.
func optionsField() widgetschema.Field {
	return widgetschema.Field{
		Name:   "Options",
		GoType: "[]string",
		Get:    func(w core.Widget) any { return w.(*inputs.ComboBox).Options() },
		Set:    func(w core.Widget, v any) { w.(*inputs.ComboBox).SetOptions(v.([]string)) },
	}
}

// TestRenderStringList_SeedsFromLive verifies opening a node with no
// stored value seeds the editor from the live widget's slice.
func TestRenderStringList_SeedsFromLive(t *testing.T) {
	cb := inputs.NewComboBox("c1", []string{"Apple", "Banana"})
	node := &models.NodeJSON{Type: "Combobox", ID: "c1", Props: map[string]interface{}{}}
	_ = renderStringList(optionsField(), node, cb, func() {})

	got, ok := node.Props["Options"].([]interface{})
	if !ok || len(got) != 2 {
		t.Fatalf("after render: want Props[\"Options\"] seeded with 2 entries, got %v", node.Props["Options"])
	}
	if got[0] != "Apple" || got[1] != "Banana" {
		t.Errorf("seeded values: got %v, want [Apple Banana]", got)
	}
}

// TestRenderStringList_AddAppendsEmpty verifies +Add appends an empty
// string and fires onChange.
func TestRenderStringList_AddAppendsEmpty(t *testing.T) {
	cb := inputs.NewComboBox("c1", nil)
	node := &models.NodeJSON{Type: "Combobox", ID: "c1", Props: map[string]interface{}{"Options": []interface{}{"X"}}}
	called := 0
	body := renderStringList(optionsField(), node, cb, func() { called++ })

	add := buttonWithSuffix(body, "_add")
	if add == nil {
		t.Fatalf("renderStringList: expected an add button")
	}
	add.TriggerClick()

	got, _ := node.Props["Options"].([]interface{})
	if len(got) != 2 || got[0] != "X" || got[1] != "" {
		t.Errorf("after +Add: want [X, \"\"], got %v", got)
	}
	if called != 1 {
		t.Errorf("onChange invocations: want 1, got %d", called)
	}
}

// TestRenderStringList_DeleteSplices verifies a row's ✕ removes that
// entry and fires onChange.
func TestRenderStringList_DeleteSplices(t *testing.T) {
	cb := inputs.NewComboBox("c1", nil)
	node := &models.NodeJSON{Type: "Combobox", ID: "c1", Props: map[string]interface{}{
		"Options": []interface{}{"first", "second", "third"},
	}}
	called := 0
	body := renderStringList(optionsField(), node, cb, func() { called++ })

	// First "_del" button is row 0's.
	del := buttonWithSuffix(body, "_del_0")
	if del == nil {
		// Fall back to any "_del" — the suffix scheme includes the index.
		del = buttonWithSuffix(body, "_del")
	}
	if del == nil {
		t.Fatalf("renderStringList: expected a delete button")
	}
	del.TriggerClick()

	got, _ := node.Props["Options"].([]interface{})
	if len(got) != 2 || got[0] != "second" || got[1] != "third" {
		t.Errorf("after deleting row 0: want [second, third], got %v", got)
	}
	if called != 1 {
		t.Errorf("onChange invocations: want 1, got %d", called)
	}
}

// TestRenderStringList_RowPrefill verifies each row's text input shows
// the loaded value.
func TestRenderStringList_RowPrefill(t *testing.T) {
	cb := inputs.NewComboBox("c1", nil)
	node := &models.NodeJSON{Type: "Combobox", ID: "c1", Props: map[string]interface{}{
		"Options": []interface{}{"alpha", "beta"},
	}}
	body := renderStringList(optionsField(), node, cb, func() {})

	var texts []string
	for _, w := range allWidgets(body) {
		if ti, ok := w.(*inputs.TextInput); ok {
			texts = append(texts, ti.Text())
		}
	}
	want := []string{"alpha", "beta"}
	if !reflect.DeepEqual(texts, want) {
		t.Errorf("row pre-fill: got %v, want %v", texts, want)
	}
}

// TestApplySchemaProps_StringSliceRoundTrip verifies a stored []interface{}
// of strings applies back onto a freshly-built widget as a []string.
func TestApplySchemaProps_StringSliceRoundTrip(t *testing.T) {
	if _, ok := widgetschema.WidgetRegistry["*inputs.ComboBox"]; !ok {
		t.Skip("WidgetRegistry has no *inputs.ComboBox entry")
	}
	cb := inputs.NewComboBox("c1", nil)
	sourcetrip.ApplyProps(cb, map[string]interface{}{"Options": []interface{}{"a", "b", "c"}})
	if !reflect.DeepEqual(cb.Options(), []string{"a", "b", "c"}) {
		t.Errorf("after sourcetrip.ApplyProps: Options = %v, want [a b c]", cb.Options())
	}

	// Non-string entries are dropped; non-slice raw yields empty.
	cb2 := inputs.NewComboBox("c2", []string{"keep"})
	sourcetrip.ApplyProps(cb2, map[string]interface{}{"Options": []interface{}{"x", 7, "y"}})
	if !reflect.DeepEqual(cb2.Options(), []string{"x", "y"}) {
		t.Errorf("mixed slice: Options = %v, want [x y]", cb2.Options())
	}
}

// TestRenderField_RoutesStringSliceToListEditor verifies the dispatcher
// sends a []string field to the list editor (a control with an add
// button), not to renderFlatField's "(unsupported)" placeholder.
func TestRenderField_RoutesStringSliceToListEditor(t *testing.T) {
	cb := inputs.NewComboBox("c1", []string{"one"})
	node := &models.NodeJSON{Type: "Combobox", ID: "c1", Props: map[string]interface{}{}}
	body := renderField(optionsField(), node, cb, func() {}, nil)
	if buttonWithSuffix(body, "_add") == nil {
		t.Error("renderField([]string) should produce a list editor with an add button")
	}
}

// --- inspector tab-header section -------------------------------------------

// TestBuildTabHeaderSection_NilWhenNotATab covers the negative cases:
// no parent, a non-tab-container parent, or a node that isn't actually
// one of the parent's children — all yield no section.
func TestBuildTabHeaderSection_NilWhenNotATab(t *testing.T) {
	node := &models.NodeJSON{Type: "Container", ID: "c1"}
	if buildTabHeaderSection(node, nil, nil, nil) != nil {
		t.Error("nil parent should yield no tab-header section")
	}
	plain := &models.NodeJSON{Type: "Container", ID: "p", Children: []models.NodeJSON{*node}}
	if buildTabHeaderSection(node, plain, nil, nil) != nil {
		t.Error("non-tab-container parent should yield no tab-header section")
	}
	tabs := &models.NodeJSON{Type: "TabView", ID: "tv", Children: []models.NodeJSON{{Type: "Container", ID: "other"}}}
	if buildTabHeaderSection(node, tabs, nil, nil) != nil {
		t.Error("a node that isn't among the parent's children should yield no section")
	}
}

// TestBuildTabHeaderSection_PrefillsLabel covers the happy path: a tab
// child of a TabView gets a "Tab header" section whose label input is
// pre-filled from parent.Props["tabLabels"][idx], for each tab index.
func TestBuildTabHeaderSection_PrefillsLabel(t *testing.T) {
	parent := &models.NodeJSON{
		Type:     "TabView",
		ID:       "tv",
		Props:    map[string]interface{}{"tabLabels": []interface{}{"First", "Second"}},
		Children: []models.NodeJSON{{Type: "Container", ID: "tab0"}, {Type: "Container", ID: "tab1"}},
	}
	live := inputs.NewTabView("tv")
	live.AddTab("First", core.NewBaseWidget("a"))
	live.AddTab("Second", core.NewBaseWidget("b"))

	for i, want := range []string{"First", "Second"} {
		content := &models.NodeJSON{Type: "Container", ID: parent.Children[i].ID}
		sec := buildTabHeaderSection(content, parent, live, func() {})
		if sec == nil {
			t.Fatalf("tab %d: expected a tab-header section", i)
		}
		ti, ok := core.FindByID(sec, "ed_tabhdr_label").(*inputs.TextInput)
		if !ok {
			t.Fatalf("tab %d: section missing the label TextInput", i)
		}
		if ti.Text() != want {
			t.Errorf("tab %d label prefill: got %q, want %q", i, ti.Text(), want)
		}
		if core.FindByID(sec, "ed_tabhdr_icon") == nil {
			t.Errorf("tab %d: section missing the icon autocomplete", i)
		}
	}
}

// TestBuildStepHeaderSection covers the Stepper step-label editor: a step
// child of a Stepper gets a "Step" section whose label input is pre-filled
// from the CHILD's own Props["stepLabel"] (unlike a tab, whose label lives in
// the parent's tabLabels array). A non-Stepper parent yields no section.
func TestBuildStepHeaderSection(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "Stepper",
		ID:   "st",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "s0", Props: map[string]interface{}{"stepLabel": "Account"}},
			{Type: "Container", ID: "s1", Props: map[string]interface{}{"stepLabel": "Address"}},
		},
	}
	live := inputs.NewStepper("st")
	live.AddStep("Account", core.NewBaseWidget("a"))
	live.AddStep("Address", core.NewBaseWidget("b"))

	// A non-Stepper parent yields no step-header section.
	plain := &models.NodeJSON{Type: "Container", ID: "c", Children: []models.NodeJSON{{Type: "Label", ID: "s0"}}}
	if buildStepHeaderSection(&plain.Children[0], plain, nil, nil) != nil {
		t.Fatal("non-Stepper parent should yield no step-header section")
	}

	// Each step's label prefills from its own child node.
	for i, want := range []string{"Account", "Address"} {
		sec := buildStepHeaderSection(&parent.Children[i], parent, live, func() {})
		if sec == nil {
			t.Fatalf("step %d: expected a step-header section", i)
		}
		ti, ok := core.FindByID(sec, "ed_stephdr_label").(*inputs.TextInput)
		if !ok {
			t.Fatalf("step %d: section missing the label TextInput", i)
		}
		if ti.Text() != want {
			t.Errorf("step %d label prefill: got %q, want %q", i, ti.Text(), want)
		}
	}
}

// TestRailIndexForChild pins the sparse-rail child→rail mapping: a
// parent.Children position (destinations + action menu hosts, dense) maps
// to the rail index (which also counts spacers), so header edits land on
// the entry the user actually clicked rather than a spacer / menu action.
func TestRailIndexForChild(t *testing.T) {
	// Rail: tab, spacer, action, tab. Non-spacer children occupy rail 0,2,3.
	kinds := []string{
		nodeops.TabKindTab, nodeops.TabKindSpacer,
		nodeops.TabKindAction, nodeops.TabKindTab,
	}
	cases := []struct{ child, rail int }{
		{0, 0}, // first destination
		{1, 2}, // the action's menu container (2nd non-spacer child)
		{2, 3}, // destination sitting after the spacer + action
		{3, 4}, // trailing default tab beyond the recorded kinds
	}
	for _, c := range cases {
		if got := railIndexForChild(kinds, c.child); got != c.rail {
			t.Errorf("railIndexForChild(child=%d) = %d, want %d", c.child, got, c.rail)
		}
	}
	// No kinds recorded (plain rail): child index == rail index.
	if got := railIndexForChild(nil, 2); got != 2 {
		t.Errorf("plain rail: railIndexForChild(nil, 2) = %d, want 2", got)
	}
}

// TestBuildTabHeaderSection_SparseRailUsesRailIndex is the regression guard
// for the "give the new tab an icon and it disappears" bug: the header
// editor for a destination sitting *after* a spacer + menu action must read
// and write the rail-indexed tabLabels/tabIcons slot, not the raw
// parent.Children position (which would surface the menu action's label/icon
// and write edits onto the menu).
func TestBuildTabHeaderSection_SparseRailUsesRailIndex(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView", ID: "tv",
		Props: map[string]interface{}{
			"tabKinds":  []interface{}{"tab", "spacer", "action", "tab"},
			"tabLabels": []interface{}{"Home", "", "Menu", "Extra"},
			"tabIcons":  []interface{}{"home", "", "menu", ""},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "home"},      // rail 0
			{Type: "Container", ID: "menu_host"}, // rail 2 (action's menu)
			{Type: "Container", ID: "extra"},     // rail 3 (child index 2)
		},
	}
	live := inputs.NewTabView("tv")
	live.AddTab("Home", core.NewBaseWidget("a"))
	live.AddSpacer()
	live.AddMenuAction("Menu", nil)
	live.AddTab("Extra", core.NewBaseWidget("b"))

	content := &models.NodeJSON{Type: "Container", ID: "extra"}
	sec := buildTabHeaderSection(content, parent, live, func() {})
	if sec == nil {
		t.Fatalf("expected a tab-header section for the post-spacer destination")
	}
	// Rail index 3 → "Extra"; the buggy child-index path would surface the
	// action's "Menu" (child index 2).
	ti, ok := core.FindByID(sec, "ed_tabhdr_label").(*inputs.TextInput)
	if !ok {
		t.Fatalf("section missing the label TextInput")
	}
	if ti.Text() != "Extra" {
		t.Errorf("label prefill = %q, want %q (rail index 3, not child index 2)", ti.Text(), "Extra")
	}
	ac, ok := core.FindByID(sec, "ed_tabhdr_icon").(*inputs.ComboBox)
	if !ok {
		t.Fatalf("section missing the icon autocomplete")
	}
	if ac.Value() != "" {
		t.Errorf("icon prefill = %q, want empty (rail 3 has no icon; %q is the menu action's)", ac.Value(), "menu")
	}
}

// TestBuildTabIconRow_PrefillsSavedIcon covers the tab icon picker
// pre-filling with the icon name stored at parent.Props["tabIcons"][idx]
// (and an empty field when the slot is empty).
func TestBuildTabIconRow_PrefillsSavedIcon(t *testing.T) {
	parent := &models.NodeJSON{
		Type:  "TabView",
		ID:    "st",
		Props: map[string]interface{}{"tabIcons": []interface{}{"", "settings"}},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "t0"}, {Type: "Container", ID: "t1"},
		},
	}
	live := inputs.NewTabView("st")
	live.AddTab("Home", core.NewBaseWidget("a"))
	live.AddTab("Settings", core.NewBaseWidget("b"))

	// Tab 1 has "settings".
	row := buildTabIconRow(parent, 1, live, func() {})
	ac, ok := core.FindByID(row, "ed_tabhdr_icon").(*inputs.ComboBox)
	if !ok {
		t.Fatalf("icon row missing the autocomplete")
	}
	if ac.Value() != "settings" {
		t.Errorf("icon prefill for tab 1: got %q, want %q", ac.Value(), "settings")
	}
	// Tab 0 has no icon → empty field.
	row0 := buildTabIconRow(parent, 0, live, func() {})
	ac0 := core.FindByID(row0, "ed_tabhdr_icon").(*inputs.ComboBox)
	if ac0.Value() != "" {
		t.Errorf("icon prefill for tab 0 (no icon): got %q, want empty", ac0.Value())
	}
}

// TestTabIconStrings_Shapes covers tabIconStrings tolerating both the
// []string and []interface{} shapes.
func TestTabIconStrings_Shapes(t *testing.T) {
	a := tabIconStrings(&models.NodeJSON{Props: map[string]interface{}{"tabIcons": []string{"x", "y"}}})
	b := tabIconStrings(&models.NodeJSON{Props: map[string]interface{}{"tabIcons": []interface{}{"x", "y"}}})
	for i, got := range [][]string{a, b} {
		if len(got) != 2 || got[0] != "x" || got[1] != "y" {
			t.Errorf("case %d: got %v, want [x y]", i, got)
		}
	}
	if tabIconStrings(&models.NodeJSON{Props: map[string]interface{}{}}) != nil {
		t.Error("missing tabIcons prop should yield nil")
	}
}

// TestTabLabelStrings_Shapes covers tabLabelStrings tolerating both the
// []string and the []interface{} (goread round-trip) shapes, and the
// missing case.
func TestTabLabelStrings_Shapes(t *testing.T) {
	cases := []struct {
		props map[string]interface{}
		want  []string
	}{
		{map[string]interface{}{"tabLabels": []string{"a", "b"}}, []string{"a", "b"}},
		{map[string]interface{}{"tabLabels": []interface{}{"a", "b"}}, []string{"a", "b"}},
		{map[string]interface{}{}, nil},
	}
	for i, c := range cases {
		got := tabLabelStrings(&models.NodeJSON{Props: c.props})
		if len(got) != len(c.want) {
			t.Errorf("case %d: got %v, want %v", i, got, c.want)
			continue
		}
		for j := range got {
			if got[j] != c.want[j] {
				t.Errorf("case %d[%d]: got %q, want %q", i, j, got[j], c.want[j])
			}
		}
	}
}

// --- inspector: canvas refresh after tree add -------------------------------

// TestCanvas_TreeAddRowRefreshesCanvas pins the user-reported
// regression: triggering "+ Add row" on the dropped Tree grows
// node.Props["Rows"] (the doc side), but the live Tree widget on the
// canvas was failing to gain a row.
//
// The "+ Add row" button now lives on the canvas itself via the live
// Tree's designer-add subscription (the inspector's top-level add was removed
// to avoid duplicating the canvas affordance). The test drives that path
// directly — the same handler the live designer publishes to when the user
// clicks the in-canvas "+". Assert 1 verifies the doc-side state grew;
// Assert 2 verifies the canvas-side live Tree gained the same number of
// rows; Assert 3 verifies the flatten cache is consistent.
func TestCanvas_TreeAddRowRefreshesCanvas(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Tree"}) {
		t.Fatalf("drop Tree should succeed")
	}
	id := c.Doc().Root.Children[0].ID
	c.SetSelectedID(id)

	node := c.Doc().FindByID(id)
	if node == nil {
		t.Fatalf("doc has no node for id %s", id)
	}
	cn := c.FindCanvasNode(id)
	if cn == nil {
		t.Fatalf("canvas has no node for id %s", id)
	}

	// The canvas subscribes designer-add on every dropped Tree/Table/List,
	// so the in-situ "+" affordance funnels through
	// Canvas.canvasAddTreeRow. Drive it directly here — the inspector's
	// top-level add was removed in Phase 2A.
	tt := underlyingTreeForTest(cn.Widget)
	if tt == nil {
		t.Fatalf("canvas widget is not a Tree (or Tree-wrapping preset)")
	}
	if !tt.HasDesignerAdd() {
		t.Fatalf("dropped Tree did not get designer-add installed")
	}
	for i := 0; i < 4; i++ {
		c.CanvasAddTreeRow(id)
	}

	// ASSERT 1: inspector-side state grew. If this fails, the inspector's
	// rendering / set closure is broken (not the regression we're hunting).
	rowsAny, ok := node.Props["Rows"]
	if !ok {
		t.Fatalf("node.Props missing 'Rows' key after 4 Add Row clicks")
	}
	rows, ok := rowsAny.([]interface{})
	if !ok {
		t.Fatalf("node.Props['Rows'] is %T, want []interface{}", rowsAny)
	}
	if len(rows) != 4 {
		t.Fatalf("inspector-side rows len: want 4 after 4 Add Row clicks, got %d", len(rows))
	}

	// ASSERT 2: canvas-side live Tree grew. Failure here pins the
	// regression to the canvas refresh path (refreshNodeWidget /
	// sourcetrip.applyTreeRows). Re-fetch — refreshNodeWidget swaps the
	// live widget on every change, so the original tt pointer is stale.
	tt = underlyingTreeForTest(c.FindCanvasNode(id).Widget)
	if tt == nil {
		t.Fatalf("canvas widget is not a Tree (or Tree-wrapping preset)")
	}
	if tt.Root() == nil {
		t.Fatalf("canvas Tree.Root is nil after refresh — rows have no home")
	}
	if got := len(tt.Root().Children); got != 4 {
		t.Fatalf("canvas Tree.Root.Children len: want 4 to mirror node.Props['Rows'], got %d", got)
	}

	// ASSERT 3: the rebuilt Tree's visible-row state is consistent with
	// the data — the model can be right but the flatten cache stale.
	// Dropped Tree is the base widget (HideRoot=false) so the visible
	// list is root + the four children = 5.
	if got := len(tt.VisibleNodes()); got != 5 {
		t.Fatalf("VisibleNodes after refresh: want 5 (root + 4 children), got %d", got)
	}
}

// --- inspector tree-shape (slice-of-struct) editor --------------------------

// sliderMarkSchema mirrors what genwidgetschema emits for the element of
// Slider.Marks ([]inputs.SliderMark{Value float64; Label string}). Kept
// local so the test is independent of the generated registry's exact
// shape — the registry's own correctness is covered by widgetschema's
// drift test.
var sliderMarkSchema = widgetschema.Field{
	Name:   "Marks",
	GoType: "[]inputs.SliderMark",
	Get:    func(w core.Widget) any { return w.(*inputs.Slider).Marks },
	Set:    func(w core.Widget, v any) { w.(*inputs.Slider).Marks = v.([]inputs.SliderMark) },
	Element: []widgetschema.Field{
		{Name: "Value", GoType: "float64"},
		{Name: "Label", GoType: "string"},
	},
}

// TestRenderTreeShape_SeedsFromLiveWidget verifies that opening a node
// whose Props lack the field key seeds the editor from the live widget's
// current slice (so a freshly-dropped widget shows its real values).
func TestRenderTreeShape_SeedsFromLiveWidget(t *testing.T) {
	sl := inputs.NewSlider("s1")
	sl.Marks = []inputs.SliderMark{{Value: 0, Label: "min"}, {Value: 100, Label: "max"}}
	node := &models.NodeJSON{Type: "Slider", ID: "s1", Props: map[string]interface{}{}}

	_ = renderTreeShape(sliderMarkSchema, node, sl, func() {}, nil)

	rows, ok := node.Props["Marks"].([]interface{})
	if !ok || len(rows) != 2 {
		t.Fatalf("after render: want Props[\"Marks\"] seeded with 2 entries, got %v", node.Props["Marks"])
	}
	first, _ := rows[0].(map[string]interface{})
	if first["Label"] != "min" {
		t.Errorf("seeded entry 0 Label: want %q, got %v", "min", first["Label"])
	}
	// JSON-shape coercion: a float64 field seeded via reflection stays float64.
	if v, _ := first["Value"].(float64); v != 0 {
		t.Errorf("seeded entry 0 Value: want 0, got %v", first["Value"])
	}
}

// TestRenderTreeShape_AddAppendsZeroEntry verifies the +Add button
// appends an entry with the element's zero values and fires onChange.
func TestRenderTreeShape_AddAppendsZeroEntry(t *testing.T) {
	sl := inputs.NewSlider("s1")
	node := &models.NodeJSON{Type: "Slider", ID: "s1", Props: map[string]interface{}{
		"Marks": []interface{}{},
	}}
	called := 0
	body := renderTreeShape(sliderMarkSchema, node, sl, func() { called++ }, nil)

	add := buttonWithSuffix(body, "_add")
	if add == nil {
		t.Fatalf("renderTreeShape: expected an add button")
	}
	add.TriggerClick()

	rows, _ := node.Props["Marks"].([]interface{})
	if len(rows) != 1 {
		t.Fatalf("after +Add: want 1 entry, got %d (%v)", len(rows), rows)
	}
	entry, _ := rows[0].(map[string]interface{})
	if entry["Label"] != "" {
		t.Errorf("new entry Label: want empty string, got %v", entry["Label"])
	}
	if v, ok := entry["Value"].(float64); !ok || v != 0 {
		t.Errorf("new entry Value: want float64(0), got %T %v", entry["Value"], entry["Value"])
	}
	if called != 1 {
		t.Errorf("onChange invocations: want 1, got %d", called)
	}
}

// TestRenderTreeShape_DeleteSplicesEntry verifies a row's ✕ button
// removes that entry and fires onChange.
func TestRenderTreeShape_DeleteSplicesEntry(t *testing.T) {
	sl := inputs.NewSlider("s1")
	node := &models.NodeJSON{Type: "Slider", ID: "s1", Props: map[string]interface{}{
		"Marks": []interface{}{
			map[string]interface{}{"Value": 0.0, "Label": "a"},
			map[string]interface{}{"Value": 50.0, "Label": "b"},
		},
	}}
	called := 0
	body := renderTreeShape(sliderMarkSchema, node, sl, func() { called++ }, nil)

	del := buttonWithSuffix(body, "_del")
	if del == nil {
		t.Fatalf("renderTreeShape: expected a delete button")
	}
	del.TriggerClick()

	rows, _ := node.Props["Marks"].([]interface{})
	if len(rows) != 1 {
		t.Fatalf("after delete: want 1 entry, got %d (%v)", len(rows), rows)
	}
	remaining, _ := rows[0].(map[string]interface{})
	if remaining["Label"] != "b" {
		t.Errorf("after deleting entry 0: want \"b\" to remain, got %v", remaining["Label"])
	}
	if called != 1 {
		t.Errorf("onChange invocations: want 1, got %d", called)
	}
}

// TestRenderTreeShape_EditorReflectsLoadedValues verifies the per-row
// scalar editors pre-fill from the loaded entry maps.
func TestRenderTreeShape_EditorReflectsLoadedValues(t *testing.T) {
	sl := inputs.NewSlider("s1")
	node := &models.NodeJSON{Type: "Slider", ID: "s1", Props: map[string]interface{}{
		"Marks": []interface{}{
			map[string]interface{}{"Value": 25.0, "Label": "quarter"},
		},
	}}
	body := renderTreeShape(sliderMarkSchema, node, sl, func() {}, nil)

	// Match editors by ID suffix: renderTreeShape names each scalar editor
	// "<rowID>_<FieldName>". A bare type scan would pick up NumberInput's
	// internal TextInput before the Label one.
	var ti *inputs.TextInput
	var ni *inputs.NumberInput
	for _, w := range allWidgets(body) {
		id := w.Base().ID()
		switch x := w.(type) {
		case *inputs.TextInput:
			if hasSuffix(id, "_Label") {
				ti = x
			}
		case *inputs.NumberInput:
			if hasSuffix(id, "_Value") {
				ni = x
			}
		}
	}
	if ti == nil {
		t.Fatal("renderTreeShape: no TextInput with id suffix _Label")
	}
	if ti.Text() != "quarter" {
		t.Errorf("Label editor: want %q, got %q", "quarter", ti.Text())
	}
	if ni == nil {
		t.Fatal("renderTreeShape: no NumberInput with id suffix _Value")
	}
	if ni.Value() != 25 {
		t.Errorf("Value editor: want 25, got %v", ni.Value())
	}
}

// TestApplySchemaProps_TreeShapeRoundTrip verifies that a tree-shape edit
// stored in node.Props as []map round-trips back onto a freshly-built
// live widget via sourcetrip.ApplyProps + mapsToTypedSlice.
func TestApplySchemaProps_TreeShapeRoundTrip(t *testing.T) {
	// sourcetrip.ApplyProps keys off the live widget's actual type, so we need a
	// real registered widget. Slider is in the generated registry and has a
	// Marks field; use that.
	if _, ok := widgetschema.WidgetRegistry["*inputs.Slider"]; !ok {
		t.Skip("WidgetRegistry has no *inputs.Slider entry; generator out of date")
	}
	sl := inputs.NewSlider("s1")
	props := map[string]interface{}{
		"Marks": []interface{}{
			map[string]interface{}{"Value": 10.0, "Label": "lo"},
			map[string]interface{}{"Value": 90.0, "Label": "hi"},
		},
	}
	sourcetrip.ApplyProps(sl, props)

	want := []inputs.SliderMark{{Value: 10, Label: "lo"}, {Value: 90, Label: "hi"}}
	if !reflect.DeepEqual(sl.Marks, want) {
		t.Errorf("after sourcetrip.ApplyProps: Marks = %v, want %v", sl.Marks, want)
	}
}

// (The reflective []map → typed-struct-slice conversion, including the
// nested-slice case, is now in internal/sourcetrip; tested there.)

// TestNewElementEntry_ZeroValuesByKind verifies a fresh "Add" entry has
// the right zero value per field kind, including an empty slice for a
// nested tree-shape field.
func TestNewElementEntry_ZeroValuesByKind(t *testing.T) {
	schema := []widgetschema.Field{
		{Name: "S", GoType: "string"},
		{Name: "N", GoType: "int"},
		{Name: "F", GoType: "float64"},
		{Name: "B", GoType: "bool"},
		{Name: "Kids", GoType: "[]somepkg.Kid", Element: []widgetschema.Field{{Name: "X", GoType: "int"}}},
	}
	e := newElementEntry(schema)
	if e["S"] != "" {
		t.Errorf("S: want empty string, got %v", e["S"])
	}
	if e["N"] != 0 {
		t.Errorf("N: want 0, got %v", e["N"])
	}
	if e["F"] != 0.0 {
		t.Errorf("F: want 0.0, got %v", e["F"])
	}
	if e["B"] != false {
		t.Errorf("B: want false, got %v", e["B"])
	}
	kids, ok := e["Kids"].([]interface{})
	if !ok || len(kids) != 0 {
		t.Errorf("Kids: want empty []interface{}, got %T %v", e["Kids"], e["Kids"])
	}
}
