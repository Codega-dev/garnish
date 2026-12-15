package pages

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"example.com/garnish/app/models"
)

// umlViewFixture builds a Uml page without preset shown sets — the caller
// controls doc.ShownGroups/ShownTables/HiddenGroups to exercise the
// first-open and legacy paths. The base carries frag:g1=[A] and
// frag:g2=[B,C].
func umlViewFixture(t *testing.T, doc *models.Document) *Uml {
	t.Helper()
	u := newUmlForImportTest(doc)
	u.pendingUI = make(chan func(), 16)
	u.Build()
	u.buildGroupRow()
	return u
}

const viewBase = "# --- g1.dsl ---\ntable A {\n}\n\n# --- g2.dsl ---\ntable B {\n}\ntable C {\n}\n"

func viewTables() []models.Table {
	return []models.Table{
		{NodeID: "A", Name: "A"}, {NodeID: "B", Name: "B"}, {NodeID: "C", Name: "C"},
	}
}

// TestUmlFirstOpenShowsAlterableFragments: a never-set filter opens on
// exactly the fragments the caller may alter, and writes the result to
// the document as set.
func TestUmlFirstOpenShowsAlterableFragments(t *testing.T) {
	old := fragmentLister
	fragmentLister = func(ctx context.Context) ([]string, error) { return []string{"g2"}, nil }
	defer func() { fragmentLister = old }()

	doc := models.New()
	u := umlViewFixture(t, doc)
	importFixture(u, doc, viewBase, nil, viewTables())

	if nodeHidden(t, u, "A") == false {
		t.Error("A (non-alterable frag:g1) is visible on first open")
	}
	if nodeHidden(t, u, "B") || nodeHidden(t, u, "C") {
		t.Error("B/C (alterable frag:g2) are hidden on first open")
	}
	if doc.ShownGroups == nil {
		t.Fatal("doc.ShownGroups is nil after first open, want set")
	}
	if !reflect.DeepEqual(doc.ShownGroups, []string{"frag:g2"}) {
		t.Errorf("doc.ShownGroups = %v, want [frag:g2]", doc.ShownGroups)
	}
	if u.emptyState != nil && u.emptyState.IsVisible() {
		t.Error("empty-state label visible while tables are shown")
	}
}

// TestUmlFirstOpenNoAlterableShowsEmptyState: a never-set filter whose
// fragment listing fails opens with nothing shown and the empty-state
// label visible; showing one table hides the label again.
func TestUmlFirstOpenNoAlterableShowsEmptyState(t *testing.T) {
	old := fragmentLister
	fragmentLister = func(ctx context.Context) ([]string, error) { return nil, errors.New("offline") }
	defer func() { fragmentLister = old }()

	doc := models.New()
	u := umlViewFixture(t, doc)
	importFixture(u, doc, viewBase, nil, viewTables())

	for _, id := range []string{"A", "B", "C"} {
		if !nodeHidden(t, u, id) {
			t.Errorf("%s visible after a failed first-open listing", id)
		}
	}
	if doc.ShownGroups == nil {
		t.Fatal("doc.ShownGroups is nil after first open, want set-but-empty")
	}
	if u.emptyState == nil || !u.emptyState.IsVisible() {
		t.Fatal("uml-empty-state label is not visible over the empty view")
	}
	if got := u.emptyState.Text; got != emptyStateText {
		t.Errorf("empty-state text = %q, want the chip-row pointer", got)
	}

	u.showTable("A")
	if u.emptyState.IsVisible() {
		t.Error("empty-state label still visible after a table was shown")
	}
}

// TestUmlLegacyHiddenGroupsConvert: a document with legacy HiddenGroups
// converts on import — every group except the hidden ones is shown, and
// HiddenGroups is cleared.
func TestUmlLegacyHiddenGroupsConvert(t *testing.T) {
	doc := models.New()
	doc.HiddenGroups = []string{"frag:g1"}
	u := umlViewFixture(t, doc)
	importFixture(u, doc, viewBase, nil, viewTables())

	if !nodeHidden(t, u, "A") {
		t.Error("A visible after legacy conversion hid frag:g1")
	}
	if nodeHidden(t, u, "B") || nodeHidden(t, u, "C") {
		t.Error("B/C hidden after legacy conversion; frag:g2 should show")
	}
	if doc.HiddenGroups != nil {
		t.Errorf("doc.HiddenGroups = %v after conversion, want nil", doc.HiddenGroups)
	}
	if !reflect.DeepEqual(doc.ShownGroups, []string{"frag:g2"}) {
		t.Errorf("doc.ShownGroups = %v, want [frag:g2]", doc.ShownGroups)
	}
}

// TestUmlNewGroupStartsHidden: a group that appears after the filter was
// set starts hidden, because only listed IDs are shown.
func TestUmlNewGroupStartsHidden(t *testing.T) {
	doc := models.New()
	doc.ShownGroups = []string{"frag:g1"}
	u := umlViewFixture(t, doc)

	importFixture(u, doc, "# --- g1.dsl ---\ntable A {\n}\n", nil, []models.Table{
		{NodeID: "A", Name: "A"},
	})
	if nodeHidden(t, u, "A") {
		t.Fatal("setup: A should be visible (frag:g1 shown)")
	}

	importFixture(u, doc, viewBase, nil, []models.Table{
		{NodeID: "A", Name: "A"}, {NodeID: "B", Name: "B"}, {NodeID: "C", Name: "C"},
	})
	if nodeHidden(t, u, "A") {
		t.Error("A hidden after re-import added frag:g2")
	}
	if !nodeHidden(t, u, "B") || !nodeHidden(t, u, "C") {
		t.Error("new frag:g2 tables visible; a later group must start hidden")
	}
}

// TestUmlGhostRevealAddsOneTable: activating a hidden node shows exactly
// that table and leaves ShownGroups unchanged — its group-mates stay
// hidden.
func TestUmlGhostRevealAddsOneTable(t *testing.T) {
	doc := models.New()
	doc.ShownGroups = []string{"frag:g1"}
	u := umlViewFixture(t, doc)
	importFixture(u, doc, viewBase, nil, viewTables())

	before := append([]string(nil), doc.ShownGroups...)
	u.showTable("B")

	if nodeHidden(t, u, "B") {
		t.Error("ghost reveal left B hidden")
	}
	if !nodeHidden(t, u, "C") {
		t.Error("ghost reveal showed C too; exactly one table may appear")
	}
	if !reflect.DeepEqual(doc.ShownGroups, before) {
		t.Errorf("doc.ShownGroups changed %v -> %v on ghost reveal", before, doc.ShownGroups)
	}
	if !reflect.DeepEqual(doc.ShownTables, []string{"B"}) {
		t.Errorf("doc.ShownTables = %v, want [B]", doc.ShownTables)
	}
	if got := umlStatus(u); got != "Added B." {
		t.Errorf("status = %q, want the added-table notice", got)
	}
}
