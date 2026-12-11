package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// hierarchyTestContext is testBindingContext with a Tree target type, so
// the Hierarchy step applies.
func hierarchyTestContext(doc *models.Document, committed *int) bindingContext {
	cx := testBindingContext(doc, "grid", bindRows, committed)
	cx.targetType = "Tree"
	return cx
}

func hierarchyDoc() *models.Document {
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}, {Field: "state"}}
	return doc
}

// TestHierarchyStep_TreeOnly: the Hierarchy step appears for a rows-bound
// Tree with a dataset — and nowhere else (Table targets, missing
// datasets, value sinks stay on the four classic steps).
func TestHierarchyStep_TreeOnly(t *testing.T) {
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", hierarchyTestContext(hierarchyDoc(), &committed))
	if !ct.stepPresent("Hierarchy") {
		t.Fatal("Hierarchy step missing for a bound Tree")
	}

	table := NewConfigureData()
	cx := hierarchyTestContext(hierarchyDoc(), &committed)
	cx.targetType = "Table"
	table.Configure("grid", cx)
	if table.stepPresent("Hierarchy") {
		t.Fatal("Hierarchy step must not appear for a Table target")
	}

	nods := NewConfigureData()
	empty := models.New()
	nods.Configure("grid", hierarchyTestContext(empty, &committed))
	if nods.stepPresent("Hierarchy") {
		t.Fatal("Hierarchy step must not appear with no dataset")
	}
}

// TestHierarchyStep_SeedAddFlatten walks the level lifecycle on the live
// dataset: Nest seeds L0 from the query, Add appends, Remove drops, and
// Flatten returns to the flat binding with Source/Filter/Bind untouched.
func TestHierarchyStep_SeedAddFlatten(t *testing.T) {
	doc := hierarchyDoc()
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", hierarchyTestContext(doc, &committed))
	ds := ct.dataset()

	if len(ds.Levels) != 0 {
		t.Fatalf("Levels = %+v, want flat start", ds.Levels)
	}
	ct.seedHierarchyLevels()
	if len(ds.Levels) != 1 || ds.Levels[0].Table == "" {
		t.Fatalf("seeded Levels = %+v, want one rooted level", ds.Levels)
	}
	opTable := ds.Op.(ops.TableQuery).Field
	if ds.Levels[0].Table != opTable {
		t.Fatalf("seeded table = %q, want the dataset query %q", ds.Levels[0].Table, opTable)
	}

	ct.addHierarchyLevel()
	ct.addHierarchyLevel()
	if len(ds.Levels) != 3 {
		t.Fatalf("Levels = %d, want 3 after two adds", len(ds.Levels))
	}
	// Rebuild stamps one editor row per level.
	rows := 0
	if ct.hierarchyHost != nil {
		rows = len(ct.hierarchyHost.Children())
	}
	if rows != 3 {
		t.Fatalf("hierarchy host children = %d, want 3 level rows", rows)
	}

	// Remove the middle level; neighbours keep their picks.
	ds.Levels[1].Table = "users"
	ds.Levels[1].Label = "email"
	ct.removeHierarchyLevel(0)
	if len(ds.Levels) != 2 || ds.Levels[0].Table != "users" {
		t.Fatalf("Levels after remove = %+v", ds.Levels)
	}

	ct.flattenHierarchy()
	if len(ds.Levels) != 0 {
		t.Fatalf("Levels after flatten = %+v, want flat", ds.Levels)
	}
	if ds.Op == nil || len(ds.Columns) == 0 {
		t.Fatal("flatten must keep Source/Filter/Bind state")
	}
	if committed == 0 {
		t.Fatal("edits must commit live")
	}
}

// TestHierarchyStep_AddCapsAtFour: the dialog never authors deeper than
// the runtime cap — deeper nesting belongs in a dedicated view.
func TestHierarchyStep_AddCapsAtFour(t *testing.T) {
	doc := hierarchyDoc()
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", hierarchyTestContext(doc, &committed))
	ct.seedHierarchyLevels()
	for i := 0; i < 6; i++ {
		ct.addHierarchyLevel()
	}
	if len(ct.dataset().Levels) != 4 {
		t.Fatalf("Levels = %d, want cap 4", len(ct.dataset().Levels))
	}
}

// TestHierarchyStep_LevelRowIDs: every stamped row carries stable control
// IDs so shots and gear tests can drive the pickers by ID.
func TestHierarchyStep_LevelRowIDs(t *testing.T) {
	doc := hierarchyDoc()
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", hierarchyTestContext(doc, &committed))
	ct.seedHierarchyLevels()
	ct.addHierarchyLevel()
	for _, id := range []string{
		"HierarchyLevel0-table", "HierarchyLevel0-label",
		"HierarchyLevel1-table", "HierarchyLevel1-parent", "HierarchyLevel1-label",
		"HierarchyLevel0-remove", "HierarchyLevel1-remove",
	} {
		if core.FindByID(ct, id) == nil {
			t.Fatalf("missing hierarchy control %q", id)
		}
	}
	parent, ok := core.FindByID(ct, "HierarchyLevel0-parent").(*inputs.ComboBox)
	if !ok || parent == nil || parent.IsVisible() {
		t.Fatal("root level must keep its parent-field picker hidden")
	}
}

// TestHierarchyStep_PerLevelColumnsAndReadOnly: each level row carries a
// column picker and a read-only toggle wired to the live dataset; a click on
// the toggle flips ReadOnly and commits, picks survive a rebuild, and a
// change of the level's table clears the column picks.
func TestHierarchyStep_PerLevelColumnsAndReadOnly(t *testing.T) {
	doc := hierarchyDoc()
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", hierarchyTestContext(doc, &committed))
	ct.seedHierarchyLevels()
	ct.addHierarchyLevel()
	for _, id := range []string{"HierarchyLevel0-columns", "HierarchyLevel0-readonly", "HierarchyLevel1-columns", "HierarchyLevel1-readonly"} {
		if core.FindByID(ct, id) == nil {
			t.Fatalf("missing hierarchy control %q", id)
		}
	}

	// A real click on the toggle reaches the dataset.
	ro, _ := core.FindByID(ct, "HierarchyLevel1-readonly").(*inputs.Checkbox)
	if ro == nil {
		t.Fatal("HierarchyLevel1-readonly is not a Checkbox")
	}
	ro.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 40})
	r, ok := ro.OptionRect(0)
	if !ok {
		t.Fatal("read-only toggle has no laid-out option")
	}
	before := committed
	ro.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}})
	if !ct.dataset().Levels[1].ReadOnly || ct.dataset().Levels[0].ReadOnly {
		t.Fatalf("ReadOnly = %v/%v, want false on level 0 and true on level 1",
			ct.dataset().Levels[0].ReadOnly, ct.dataset().Levels[1].ReadOnly)
	}
	if committed == before {
		t.Error("the read-only toggle must commit live")
	}

	ct.setLevelColumns(0, []string{"title", "state"})
	if got := ct.dataset().Levels[0].Columns; len(got) != 2 || got[0] != "title" || got[1] != "state" {
		t.Fatalf("Columns = %v, want [title state]", got)
	}

	// A rebuild re-stamps the pickers from the dataset.
	ct.Rebuild()
	cols, _ := core.FindByID(ct, "HierarchyLevel0-columns").(*inputs.ComboBox)
	if cols == nil {
		t.Fatal("rebuild dropped the column picker")
	}
	if v := cols.Values(); len(v) != 2 || v[0] != "title" {
		t.Errorf("rebuilt column picker shows %v, want [title state]", v)
	}
	ro, _ = core.FindByID(ct, "HierarchyLevel1-readonly").(*inputs.Checkbox)
	if ro == nil || !ro.Selected[0] {
		t.Error("rebuilt read-only toggle lost its state")
	}
}
