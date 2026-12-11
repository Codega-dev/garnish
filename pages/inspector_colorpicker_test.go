package pages

import (
	"image/color"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// firstColorField returns the first ColorField in w's subtree, or nil.
func firstColorField(w core.Widget) *inputs.ColorField {
	if cf, ok := w.(*inputs.ColorField); ok {
		return cf
	}
	for _, ch := range w.Children() {
		if cf := firstColorField(ch); cf != nil {
			return cf
		}
	}
	return nil
}

// TestDesigner_InspectorSwatchSurvivesMutationMidPick is the regression for
// "the inspector colour swatch doesn't change when I pick a new colour."
//
// A canvas mutation that fires while a ColorField's picker dialog is open used
// to route onMutate → refreshInspector, which rebuilt the inspector and
// discarded the field that owned the open dialog. The dialog (a screen-rooted
// overlay) outlived the rebuild, so its OK committed onto the now-detached
// field: the model + canvas updated, but the freshly-built *visible* field was
// seeded from the pre-edit value and never re-seeded — its swatch kept the old
// colour. refreshInspector now defers a rebuild while a picker is open.
//
// The colour control lives in the inspector's Style table, whose cells only
// exist once the panel has actually been laid out — so this drives the real
// shell: open the Designer page, switch the side panel to Properties, and run
// frames. A hand-built Designer never reaches the field at all, which is how
// the guard could rot unnoticed.
func TestDesigner_InspectorSwatchSurvivesMutationMidPick(t *testing.T) {
	theme.SetTheme(themes.Light())
	disp := dispatch.NewDispatcher()
	prev := dispatch.SetActiveDispatcher(disp)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prev) })

	f := newFakeOmni(t, smokeDSL)
	useFakeOmni(t, f)

	shell, page, viewport := openPage(t, "designer")
	d, ok := page.(*Designer)
	if !ok {
		t.Fatalf("designer page is %T, want *Designer", page)
	}
	mw := newTestWindow(t, shell)
	mw.MeasureAndLayout(viewport.W, viewport.H)

	d.OpenCanvasTab("")
	c := d.ActiveCanvas()
	if c == nil {
		t.Fatal("OpenCanvasTab did not produce an active canvas")
	}
	doc := c.Doc()
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: "Container", ID: "box1"})
	c.Reset(doc)
	pump(mw, viewport, 5)

	// The side panel opens on the Palette; Properties is where the inspector is.
	selectSideTab(t, d, "inspector-slot")
	c.SelectNode("box1")
	d.RefreshInspector()
	pump(mw, viewport, 20)

	cf := firstColorField(d.inspectorBody)
	if cf == nil {
		t.Fatal("inspector should show a ColorField for the Container's background")
	}

	cf.DesignActivate() // open the modal picker
	if !cf.DialogOpen() {
		t.Fatal("DesignActivate should open the picker dialog")
	}

	// The trigger: a canvas mutation while the picker is open. Pre-fix this
	// rebuilt the inspector and orphaned cf.
	c.FireMutate()
	pump(mw, viewport, 3)
	if got := firstColorField(d.inspectorBody); got != cf {
		t.Fatal("refreshInspector must not rebuild (orphan) a ColorField while its picker is open")
	}

	// Commit a new colour (the OK path: dialog dismiss → ColorField.SetColor).
	// The field the user still sees must show it.
	want := color.RGBA{B: 0xff, A: 0xff}
	cf.SetColor(want)
	pump(mw, viewport, 3)
	if got := firstColorField(d.inspectorBody); got == nil || got.Color() != want {
		t.Errorf("after commit the visible inspector swatch should show %v, got %v", want, got)
	}
	// ...and the model carries it too, in the canonical alpha-carrying form.
	if got := containerFillProp(doc.FindByID("box1")); got != "#0000ffff" {
		t.Errorf("model background should be committed too, got %q", got)
	}
}

// containerFillProp reads the node's persisted background, whichever of the two
// representations it lives in: the unified style FIELD ("Fill", how the Style
// table writes it) or the legacy style sub-map.
func containerFillProp(n *models.NodeJSON) string {
	if n == nil {
		return ""
	}
	if v, ok := n.Props["Fill"].(string); ok {
		return v
	}
	if sm, ok := n.Props["style"].(map[string]interface{}); ok {
		if v, ok := sm["background"].(string); ok {
			return v
		}
	}
	return ""
}

// selectSideTab activates the designer's side-panel tab whose page has the
// given widget ID. Addressed by page ID rather than index so re-ordering the
// tabs doesn't silently point the test at a different panel.
func selectSideTab(t *testing.T, d *Designer, pageID string) {
	t.Helper()
	tabs, ok := core.FindByID(d, "canvas-page-side-tabs").(*inputs.TabView)
	if !ok {
		t.Fatal("designer has no canvas-page-side-tabs")
	}
	for i := 0; i < tabs.Stack().Count(); i++ {
		if p := tabs.Stack().PageAt(i); p != nil && p.Base().ID() == pageID {
			tabs.Select(i)
			return
		}
	}
	t.Fatalf("no side tab hosting %q", pageID)
}
