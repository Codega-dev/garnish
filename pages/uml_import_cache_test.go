package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

// TestDeltaEqual compares delta snapshots by content, never by map order.
func TestDeltaEqual(t *testing.T) {
	a := map[string]dslBlock{"T": {name: "T", text: "table T {\n}"}}
	b := map[string]dslBlock{"T": {name: "T", text: "table T {\n}"}}
	if !deltaEqual(a, b) {
		t.Error("identical snapshots should be equal")
	}
	if !deltaEqual(nil, nil) {
		t.Error("two empty snapshots should be equal")
	}
	if deltaEqual(a, map[string]dslBlock{"T": {name: "T", text: "table T {\n  f text\n}"}}) {
		t.Error("changed block text should not be equal")
	}
	if deltaEqual(a, map[string]dslBlock{"U": {name: "U", text: "table T {\n}"}}) {
		t.Error("different block names should not be equal")
	}
	if deltaEqual(a, nil) {
		t.Error("snapshot vs empty should not be equal")
	}
}

// importFixture drives one pollImport with an explicit base and delta, so a
// test can re-import the identical schema and exercise the unchanged skip.
func importFixture(u *Uml, doc *models.Document, base string, delta map[string]dslBlock, tables []models.Table) {
	u.pendingImport = make(chan schemaImport, 1)
	u.pendingImport <- schemaImport{
		dsl: base, base: base, delta: delta,
		tables: tables, doc: doc,
	}
	u.pollImport()
}

func fixtureTables() []models.Table {
	return []models.Table{{Name: "A", NodeID: "A"}, {Name: "B", NodeID: "B"}}
}

// TestPollImport_UnchangedReimportSkipsReseed: a second import with the same
// base and delta and no schema edits must leave the diagram untouched —
// re-seeding would rebuild every card and invalidate every edge route for an
// identical diagram. The card widget pointer is the tell: a reseed builds new
// cards, a skip keeps the old ones.
func TestPollImport_UnchangedReimportSkipsReseed(t *testing.T) {
	doc := models.New()
	u := newUmlForImportTest(doc)

	delta := map[string]dslBlock{"L": {name: "L", text: "table L {\n}"}}
	importFixture(u, doc, "base", delta, fixtureTables())
	if u.lastDoc != doc || u.schemaEdited {
		t.Fatalf("setup: import did not record clean cache state (lastDoc=%v edited=%v)", u.lastDoc != nil, u.schemaEdited)
	}
	before := u.binder.diagram.Graph().Node("A").Widget

	importFixture(u, doc, "base", delta, fixtureTables())
	if got := u.binder.diagram.Graph().Node("A").Widget; got != before {
		t.Error("unchanged re-import reseeded the diagram; identical schema must be a no-op")
	}
}

// TestPollImport_ChangedReimportReseeds: a new base, a changed delta, or a
// schema edit since import must all defeat the skip and reseed.
func TestPollImport_ChangedReimportReseeds(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(u *Uml, doc *models.Document, base *string, delta *map[string]dslBlock)
	}{
		{"new base", func(u *Uml, doc *models.Document, base *string, delta *map[string]dslBlock) {
			*base = "base v2"
		}},
		{"changed delta", func(u *Uml, doc *models.Document, base *string, delta *map[string]dslBlock) {
			*delta = map[string]dslBlock{"L": {name: "L", text: "table L {\n  f text\n}"}}
		}},
		{"schema edit", func(u *Uml, doc *models.Document, base *string, delta *map[string]dslBlock) {
			u.schemaEdited = true
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := models.New()
			u := newUmlForImportTest(doc)
			base := "base"
			delta := map[string]dslBlock{"L": {name: "L", text: "table L {\n}"}}
			importFixture(u, doc, base, delta, fixtureTables())
			before := u.binder.diagram.Graph().Node("A").Widget

			c.mutate(u, doc, &base, &delta)
			importFixture(u, doc, base, delta, fixtureTables())
			if got := u.binder.diagram.Graph().Node("A").Widget; got == before {
				t.Error("changed re-import skipped its reseed; the diagram would show a stale schema")
			}
		})
	}
}

// TestImportServerSchema_AnnouncesLoadingOnEmptyDiagram: the fetch is async
// and used to leave a first visit blank with no status until it landed.
func TestImportServerSchema_AnnouncesLoadingOnEmptyDiagram(t *testing.T) {
	isolateAppSettings(t) // tokenless: the fetch fails fast, after the status is set

	doc := models.New()
	u := newUmlForImportTest(doc)
	u.Build()

	u.importServerSchema()
	if got := umlStatus(u); got != "Loading schema…" {
		t.Errorf("empty diagram should announce its load, status=%q", got)
	}
	// Settle the doomed fetch so no goroutine outlives the test.
	u.pollImport()
}

// TestPollImport_RevealsEdgesAfterSeed: a successful seed hides edges for a
// fast first node paint; the next Update must reveal them.
func TestPollImport_RevealsEdgesAfterSeed(t *testing.T) {
	doc := models.New()
	u := newUmlForImportTest(doc)

	importFixture(u, doc, "base", nil, fixtureTables())
	g := u.binder.diagram.Graph()
	if g.EdgesVisible {
		t.Fatal("seeded import should hide edges until the next Update")
	}
	if !u.deferEdges {
		t.Fatal("seeded import should arm the deferred-edges reveal")
	}
	u.Update()
	if !g.EdgesVisible || u.deferEdges {
		t.Error("the frame after a seed must reveal the diagram's edges")
	}
}
