package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/uml"
)

// newUmlForImportTest builds a Uml page with a wired binder and document but
// WITHOUT the network-backed importServerSchema path, so a test can drive
// pollImport directly by pushing a schemaImport onto the channel.
func newUmlForImportTest(doc *models.Document) *Uml {
	u := &Uml{
		BaseWidget:    core.NewBaseWidget("uml"),
		autoArranged:  map[*models.Document]bool{},
		pendingImport: make(chan schemaImport, 1),
	}
	d := uml.NewDiagram("d")
	u.doc = doc
	u.binder = NewUMLBinder(d, doc, nil, nil)
	return u
}

func nodesAllAtOrigin(u *Uml) bool {
	for _, n := range u.binder.diagram.Graph().Nodes() {
		if n.X != 0 || n.Y != 0 {
			return false
		}
	}
	return true
}

// TestUml_AutoArrangesFreshDiagramOnFirstLoad verifies that a diagram whose
// tables all load at the origin (never arranged, no persisted positions) is
// auto-arranged the first time its document loads — so the page opens readable
// without the user clicking "Auto arrange".
func TestUml_AutoArrangesFreshDiagramOnFirstLoad(t *testing.T) {
	doc := models.New()
	u := newUmlForImportTest(doc)

	// NodeIDs are what seedFromDocument keys graph nodes on; positions start at
	// the origin so the diagram reads as "never arranged".
	tables := []models.Table{
		{Name: "A", NodeID: "A"},
		{Name: "B", NodeID: "B"},
		{Name: "C", NodeID: "C"},
	}
	u.pendingImport <- schemaImport{dsl: "schema", tables: tables, doc: doc}
	u.pollImport()

	if !u.autoArranged[doc] {
		t.Fatal("document not marked auto-arranged after first import")
	}
	if got := len(u.binder.diagram.Graph().Nodes()); got != 3 {
		t.Fatalf("expected 3 seeded nodes, got %d", got)
	}
	if nodesAllAtOrigin(u) {
		t.Fatal("fresh diagram was not auto-arranged: every node still at the origin")
	}
}

// TestUml_ReimportDoesNotReArrange verifies the once-per-document guard: a
// second import for the same document must not re-run auto-arrange and stomp a
// layout the user may have adjusted since first load.
func TestUml_ReimportDoesNotReArrange(t *testing.T) {
	doc := models.New()
	u := newUmlForImportTest(doc)

	u.pendingImport <- schemaImport{dsl: "schema",
		tables: []models.Table{{Name: "A", NodeID: "A"}, {Name: "B", NodeID: "B"}}, doc: doc}
	u.pollImport()

	// Simulate the user having dragged the tables to a deliberate layout: move
	// the graph nodes AND sync the document, exactly as a real drag does
	// (graph move + SubscribeNodeMoved syncing the new positions into doc).
	g := u.binder.diagram.Graph()
	for i, id := range []string{"A", "B"} {
		g.SetNodePosition(id, 10000+i*500, 20000)
		for j := range u.doc.Tables {
			if u.doc.Tables[j].NodeID == id {
				u.doc.Tables[j].X = 10000 + i*500
				u.doc.Tables[j].Y = 20000
			}
		}
	}

	// Re-import the same document, carrying those positions (as a real
	// re-import does via the existing-position merge).
	reimport := make([]models.Table, len(u.doc.Tables))
	copy(reimport, u.doc.Tables)
	u.pendingImport = make(chan schemaImport, 1)
	u.pendingImport <- schemaImport{dsl: "schema", tables: reimport, doc: doc}
	u.pollImport()

	// Guard held: nodes reseed at the user's positions, not a fresh layered pass.
	if got := g.Node("A"); got == nil || got.X != 10000 || got.Y != 20000 {
		t.Fatalf("re-import re-arranged the diagram: node A left its pinned (10000,20000), got %v", got)
	}
}
