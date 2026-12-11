package widgetembed_test

import (
	"testing"

	"example.com/garnish/app/widgetembed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/gpu"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"

	"github.com/hajimehoshi/ebiten/v2"
)

// buildGDocEditor constructs an editor with the .gdoc flavor + the
// widget kind registered, parses src, and runs one Layout/Draw pass so
// embedBounds get populated. Helper for the integration tests below.
func buildGDocEditor(t *testing.T, src string, seeds map[string]map[string]any) (*editors.Editor, *editors.GlimmerDocFlavor) {
	t.Helper()
	fl := editors.NewGlimmerDocFlavor()
	fl.EmbedRegistry["widget"] = func(id string, attrs map[string]any) editors.EmbedRenderer {
		return widgetembed.New(id, attrs)
	}
	for id, attrs := range seeds {
		fl.SeedEmbedAttrs(id, attrs)
	}
	ed := editors.NewEditorFromSource("ed-test", src, fl)
	ed.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300})
	img := ebiten.NewImage(600, 300)
	ed.Draw(gpu.NewEbitenSurface(img))
	return ed, fl
}

// findEmbedNode walks the editor's doc and returns the first EmbedNode
// whose Attrs()["id"] matches id. Tests use this to grab the node for
// follow-up assertions without depending on the auto-generated NodeID.
func findEmbedNode(ed *editors.Editor, id string) *editors.EmbedNode {
	for _, leaf := range editors.LeavesInOrder(ed.Doc) {
		eb, ok := leaf.(*editors.EmbedNode)
		if !ok {
			continue
		}
		if got, _ := eb.Attr("id").(string); got == id {
			return eb
		}
	}
	return nil
}

func TestWidgetEmbed_GDocMaterializesButton(t *testing.T) {
	seeds := map[string]map[string]any{
		"btn-1": {
			widgetembed.AttrTypeName: "*inputs.Button",
			widgetembed.AttrProps:    map[string]interface{}{"text": "Go"},
		},
	}
	ed, _ := buildGDocEditor(t, "Before {{widget:btn-1}} after", seeds)

	eb := findEmbedNode(ed, "btn-1")
	if eb == nil {
		t.Fatal("EmbedNode for btn-1 not found in parsed doc")
	}
	we, ok := eb.Renderer.(*widgetembed.WidgetEmbed)
	if !ok {
		t.Fatalf("Renderer = %T, want *widgetembed.WidgetEmbed", eb.Renderer)
	}
	b, ok := we.Widget().(*inputs.Button)
	if !ok {
		t.Fatalf("Widget() = %T, want *inputs.Button", we.Widget())
	}
	if b.Text != "Go" {
		t.Errorf("Button.Text = %q, want %q (props didn't reach Construct)", b.Text, "Go")
	}
}

func TestWidgetEmbed_PresentModeExposesWidgetToDispatcher(t *testing.T) {
	// In present mode the embedded widget appears in Editor.Children()
	// at its painted bounds so the dispatcher's HitTest finds it and
	// routes clicks through normally. Edit mode hides this exposure —
	// that's the mode switch.
	seeds := map[string]map[string]any{
		"btn-1": {
			widgetembed.AttrTypeName: "*inputs.Button",
			widgetembed.AttrProps:    map[string]interface{}{"text": "Click"},
		},
	}
	ed, _ := buildGDocEditor(t, "{{widget:btn-1}}", seeds)
	ed.SetEditable(false) // present mode

	eb := findEmbedNode(ed, "btn-1")
	we := eb.Renderer.(*widgetembed.WidgetEmbed)
	b := we.Widget().(*inputs.Button)

	kids := ed.Children()
	found := false
	for _, w := range kids {
		if w == core.Widget(b) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("present mode: Editor.Children() should include the embedded Button")
	}
	if b.Bounds().W == 0 || b.Bounds().H == 0 {
		t.Errorf("present mode: Button bounds should be set after Children() sync, got %+v", b.Bounds())
	}

	// Flip to edit mode — same Children() walk must NOT expose the widget.
	ed.SetEditable(true)
	for _, w := range ed.Children() {
		if w == core.Widget(b) {
			t.Fatal("edit mode: Editor.Children() should not expose the embedded Button")
		}
	}
}

func TestWidgetEmbed_EditModeClickFiresSelectionInsteadOfClick(t *testing.T) {
	clicks := 0
	seeds := map[string]map[string]any{
		"btn-1": {
			widgetembed.AttrTypeName: "*inputs.Button",
			widgetembed.AttrProps:    map[string]interface{}{"text": "Click"},
		},
	}
	ed, _ := buildGDocEditor(t, "{{widget:btn-1}}", seeds)
	ed.SetEditable(true) // edit mode

	eb := findEmbedNode(ed, "btn-1")
	we := eb.Renderer.(*widgetembed.WidgetEmbed)
	b := we.Widget().(*inputs.Button)
	b.SubscribeClicked(func() { clicks++ })

	var selected []string
	ed.SubscribeEmbedSelected(func(id string) { selected = append(selected, id) })

	// In edit mode Children() doesn't expose the widget; dispatcher
	// reaches the editor instead. Simulate that by firing the editor's
	// OnMouseDown at the embed's painted bounds.
	if ed.OnMouseDown == nil {
		t.Fatal("editor OnMouseDown not wired")
	}
	// embedBounds were populated by the Draw inside buildGDocEditor.
	// Read the bounds via a small synthetic click in the middle of the
	// editor's first line — the embed sits there.
	pad := theme.EditorPadding(theme.Active().Tokens)
	abs := render.Point{X: ed.Bounds().X + pad.Left + 20, Y: ed.Bounds().Y + pad.Top + 8}
	ed.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: abs})

	if clicks != 0 {
		t.Errorf("edit-mode click should not reach Button click (got %d clicks)", clicks)
	}
	if ed.SelectedEmbedID() != eb.NodeID() {
		t.Errorf("SelectedEmbedID = %q, want %q", ed.SelectedEmbedID(), eb.NodeID())
	}
	if len(selected) != 1 || selected[0] != eb.NodeID() {
		t.Errorf("embedSelected fires: got %v, want [%q]", selected, eb.NodeID())
	}
}

func TestWidgetEmbed_InspectorBridge_SetAttrRebuildsWidget(t *testing.T) {
	// Simulates the inspector flow: a prop change writes back via
	// OpSetAttr, then the host rebuilds the renderer from refreshed
	// attrs and the widget reflects the new value.
	seeds := map[string]map[string]any{
		"btn-1": {
			widgetembed.AttrTypeName: "*inputs.Button",
			widgetembed.AttrProps:    map[string]interface{}{"text": "Old"},
		},
	}
	ed, fl := buildGDocEditor(t, "{{widget:btn-1}}", seeds)
	eb := findEmbedNode(ed, "btn-1")

	// 1. Inspector mutates the props (typeName unchanged; text updated).
	newProps := map[string]interface{}{"text": "New"}
	if err := ed.SetEmbedAttr(eb.NodeID(), widgetembed.AttrProps, newProps); err != nil {
		t.Fatalf("SetEmbedAttr: %v", err)
	}

	// 2. Host rebuilds the renderer with the refreshed attrs. The
	//    factory is the same one registered on the flavor.
	factory := fl.EmbedRegistry["widget"]
	refreshedAttrs := map[string]any{}
	for k, v := range eb.Attrs() {
		refreshedAttrs[k] = v
	}
	ed.RebuildEmbedRenderer(eb.NodeID(), factory(eb.NodeID(), refreshedAttrs))

	// 3. The new renderer's widget reflects the updated prop.
	we, ok := eb.Renderer.(*widgetembed.WidgetEmbed)
	if !ok {
		t.Fatalf("Renderer after rebuild = %T, want *widgetembed.WidgetEmbed", eb.Renderer)
	}
	b, ok := we.Widget().(*inputs.Button)
	if !ok {
		t.Fatalf("Widget() = %T, want *inputs.Button", we.Widget())
	}
	if b.Text != "New" {
		t.Errorf("After SetEmbedAttr + Rebuild: Button.Text = %q, want %q", b.Text, "New")
	}
}
