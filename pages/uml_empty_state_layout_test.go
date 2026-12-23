package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/uml"
)

// TestEmptyStateLabelFollowsCanvasAcrossLayout reproduces the frame where
// the async import lands: the label is placed while the groups row is hidden
// and the canvas sits high, then the row appears and the page is laid out
// again. The label must be repositioned from the canvas's new bounds.
func TestEmptyStateLabelFollowsCanvasAcrossLayout(t *testing.T) {
	doc := models.New()
	doc.ShownGroups = []string{} // a set-but-empty filter: groups exist, no table is shown
	doc.ShownTables = []string{}
	u := &Uml{
		BaseWidget:    core.NewBaseWidget("uml"),
		autoArranged:  map[*models.Document]bool{},
		pendingImport: make(chan schemaImport, 1),
		pendingUI:     make(chan func(), 16),
	}
	u.Build()
	u.buildGroupRow()
	d, ok := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if !ok {
		t.Fatal("setup: uml-canvas missing from the page")
	}
	u.doc = doc
	u.binder = NewUMLBinder(d, doc, nil, nil)
	base := "# --- g1.dsl ---\ntable A {\n}\n\n# --- g2.dsl ---\ntable B {\n}\ntable C {\n}\n"
	importFixture(u, doc, base, nil, []models.Table{
		{NodeID: "A", Name: "A"}, {NodeID: "B", Name: "B"}, {NodeID: "C", Name: "C"},
	})
	if len(u.groups) == 0 {
		t.Fatal("setup: import derived no groups")
	}

	// The canvas was laid out while the groups row was hidden (as before the
	// first import reveals it).
	u.groupRow.SetVisible(false)
	page := render.Rect{X: 0, Y: 0, W: 1000, H: 700}
	u.Layout(page)
	u.refreshEmptyState()
	if u.emptyState == nil || !u.emptyState.IsVisible() {
		t.Fatal("setup: empty-state label is not shown")
	}

	// The import lands and reveals the groups row; the canvas shifts down.
	u.rebuildGroupChips()
	if u.groupRow == nil || !u.groupRow.IsVisible() {
		t.Fatal("setup: groups row did not become visible")
	}
	u.Layout(page)

	cb := u.diagramWidget().Bounds()
	lb := u.emptyState.Bounds()
	if lb.X < cb.X || lb.Y < cb.Y || lb.X+lb.W > cb.X+cb.W || lb.Y+lb.H > cb.Y+cb.H {
		t.Fatalf("uml-empty-state bounds %+v escape uml-canvas %+v", lb, cb)
	}
}
