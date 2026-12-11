package pages

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// tableColumnsWizard opens a ConfigureData over a Table bound to tickets with
// title + state columns (the rest of the schema unused).
func tableColumnsWizard(t *testing.T) (*ConfigureData, *models.Document) {
	t.Helper()
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}, {Field: "state"}}
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))
	return ct, doc
}

// rowLabels is the Columns list in display order.
func rowLabels(tree *inputs.Tree) []string {
	var out []string
	for _, n := range tree.Root().Children {
		out = append(out, n.Label)
	}
	return out
}

// TestConfigureData_ColumnsListShape: one list holding every field the source
// offers — the used ones first, in column order, the rest after — with the
// reorder drag enabled only for the used run.
func TestConfigureData_ColumnsListShape(t *testing.T) {
	ct, _ := tableColumnsWizard(t)

	got := rowLabels(ct.colsTree)
	want := []string{"title", "state", "createdAt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("columns list = %v, want used fields first then the rest: %v", got, want)
	}
	if ct.includedRows != 2 {
		t.Errorf("includedRows = %d, want 2", ct.includedRows)
	}
	if !ct.colsTree.RowDragAlways || ct.colsTree.RowReorder != inputs.RowReorderFlat {
		t.Error("the used run is not reorderable")
	}
	if !ct.fieldIncluded("title") || ct.fieldIncluded("createdAt") {
		t.Error("fieldIncluded disagrees with the list's own ordering")
	}
}

// TestConfigureData_ColumnsListSingleColumnNoReorder: one used field has no
// order to change, so the grips are off rather than dead.
func TestConfigureData_ColumnsListSingleColumnNoReorder(t *testing.T) {
	ct, doc := tableColumnsWizard(t)
	ct.toggleField("state", false)
	if got := datasetForTarget(doc, "grid").Fields(); !reflect.DeepEqual(got, []string{"title"}) {
		t.Fatalf("fields = %v, want just title", got)
	}
	if ct.colsTree.RowDragAlways || ct.colsTree.RowReorder != inputs.RowReorderOff {
		t.Error("reorder left enabled with a single used field — a dead affordance")
	}
}

// TestConfigureData_ColumnsListOps: include, unticking, and reorder keep
// ds.Columns and the authored header maps index-aligned.
func TestConfigureData_ColumnsListOps(t *testing.T) {
	ct, doc := tableColumnsWizard(t)

	ct.toggleField("createdAt", true)
	ds := datasetForTarget(doc, "grid")
	if got := ds.Fields(); !reflect.DeepEqual(got, []string{"title", "state", "createdAt"}) {
		t.Fatalf("after including createdAt: fields = %v", got)
	}
	node := doc.FindByID("grid")
	if maps := colMaps(node); len(maps) != 3 || entryString(maps, 2, "Title") != humanizeField("createdAt") {
		t.Fatalf("authored maps not aligned after include: %+v", maps)
	}

	// Including a field already used is a no-op, not a duplicate.
	ct.toggleField("createdAt", true)
	if got := datasetForTarget(doc, "grid").Fields(); len(got) != 3 {
		t.Fatalf("duplicate include: fields = %v", got)
	}

	// Move "title" to the end of the used run.
	ct.reorderColumns(0, 2)
	if got := datasetForTarget(doc, "grid").Fields(); !reflect.DeepEqual(got, []string{"state", "createdAt", "title"}) {
		t.Fatalf("after reorder to end: fields = %v", got)
	}

	ct.toggleField("state", false)
	if got := datasetForTarget(doc, "grid").Fields(); !reflect.DeepEqual(got, []string{"createdAt", "title"}) {
		t.Fatalf("after unticking: fields = %v", got)
	}
}

// TestConfigureData_ReorderClampsToUsedRun: a used row dragged down past the
// unused fields lands at the end of the used run rather than silently doing
// nothing — the unused rows have no column position to take.
func TestConfigureData_ReorderClampsToUsedRun(t *testing.T) {
	ct, doc := tableColumnsWizard(t)
	row := ct.colsTree.Root().Children[0] // "title", column 0
	ct.onColumnRowMoved(row, nil, 4)      // dropped among the unused fields
	if got := datasetForTarget(doc, "grid").Fields(); !reflect.DeepEqual(got, []string{"state", "title"}) {
		t.Errorf("after dropping past the used run: fields = %v, want title clamped to the end of it", got)
	}
}

// TestConfigureData_DragUnusedRowIncludesItThere: every row is grabbable, so
// dragging an unused field into the used run includes it at that position
// rather than doing nothing.
func TestConfigureData_DragUnusedRowIncludesItThere(t *testing.T) {
	ct, doc := tableColumnsWizard(t)
	unused := ct.colsTree.Root().Children[2] // "createdAt", not a column
	ct.onColumnRowMoved(unused, nil, 0)
	if got := datasetForTarget(doc, "grid").Fields(); !reflect.DeepEqual(got, []string{"createdAt", "title", "state"}) {
		t.Errorf("dragging an unused row to the top: fields = %v, want createdAt included first", got)
	}
	if !ct.fieldIncluded("createdAt") {
		t.Error("dragged-in field does not read as used")
	}
}

// TestConfigureData_DragUnusedRowToEndIncludesLast: the same gesture aimed
// past the used run appends rather than clamping into the middle.
func TestConfigureData_DragUnusedRowToEndIncludesLast(t *testing.T) {
	ct, doc := tableColumnsWizard(t)
	unused := ct.colsTree.Root().Children[2]
	ct.onColumnRowMoved(unused, nil, 2)
	if got := datasetForTarget(doc, "grid").Fields(); !reflect.DeepEqual(got, []string{"title", "state", "createdAt"}) {
		t.Errorf("dragging an unused row to the end: fields = %v", got)
	}
}

// TestConfigureDataWizardTick_TableSource_RealLoop is the table-source twin of
// TestConfigureDataWizardTick_RealLoop: the wizard open as a modal over a
// tickets-bound Table, and a click on the unused "createdAt" field's tick
// driven through the real per-frame loop.
func TestConfigureDataWizardTick_TableSource_RealLoop(t *testing.T) {
	host := core.NewBaseWidget("approot")
	g := newGestureHarness(t, host, 1400, 900)

	ct, doc := tableColumnsWizard(t)
	ct.stepper.SetActiveStep(2) // the Bind step, where the list lives
	modal := configureDataModal(ct, host, 1400, 900)
	defer modal.Close()

	if ct.colsTree.RowIndexByLabel("createdAt") < 0 {
		t.Fatal("columns list does not offer createdAt")
	}
	g.tickField(t, ct, "createdAt")

	got := datasetForTarget(doc, "grid").Fields()
	want := []string{"title", "state", "createdAt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("after tick: fields = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}

// TestConfigureDataWizardDrag_TableSource_RealLoop reorders a used row by its
// grip through the real per-frame loop — the list's one drag gesture.
func TestConfigureDataWizardDrag_TableSource_RealLoop(t *testing.T) {
	host := core.NewBaseWidget("approot")
	g := newGestureHarness(t, host, 1400, 900)

	ct, doc := tableColumnsWizard(t)
	ct.stepper.SetActiveStep(2)
	modal := configureDataModal(ct, host, 1400, 900)
	defer modal.Close()

	cols := ct.colsTree
	sy, ok := cols.RowCenterY(cols.RowIndexByLabel("state"))
	if !ok {
		t.Fatal("row 'state' has no laid-out center")
	}
	ty, ok := cols.RowCenterY(cols.RowIndexByLabel("title"))
	if !ok {
		t.Fatal("row 'title' has no laid-out center")
	}
	// Grab state's grip and drop it on the upper half of title — the slot opens
	// before the first row and holds (deterministic under the live gap preview).
	g.drag(render.Point{X: cols.Bounds().X + 10, Y: sy},
		render.Point{X: cols.Bounds().X + 10, Y: ty - 6}, 6)

	got := datasetForTarget(doc, "grid").Fields()
	want := []string{"state", "title"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("after grip reorder: fields = %v, want %v\ndnd trace:\n  %s",
			got, want, strings.Join(g.trace, "\n  "))
	}
}

// TestConfigureData_AddActionColumn: the Columns step can author an unbound
// per-row Button column. It starts as a row-delete — the one kind that needs
// no further wiring — so it is valid the moment it is added.
func TestConfigureData_AddActionColumn(t *testing.T) {
	ct, doc := tableColumnsWizard(t)

	ct.addActionColumn()

	ds := datasetForTarget(doc, "grid")
	if len(ds.Columns) != 3 {
		t.Fatalf("columns = %d, want the two fields plus an action column", len(ds.Columns))
	}
	act := ds.Columns[2].Action
	if act == nil {
		t.Fatal("added column carries no Action")
	}
	// The behaviour is a cased RowAction wire, not a field on the column: the
	// seed is delete-the-row, scoped to the new column's index.
	var wire *models.Wire
	for i := range doc.Wires {
		if doc.Wires[i].SenderID == "grid" && doc.Wires[i].SignalName == "RowAction" {
			wire = &doc.Wires[i]
			break
		}
	}
	if wire == nil {
		t.Fatal("adding an action column authored no RowAction wire")
	}
	if wire.Method != "DeleteRow" || wire.Case != "2" {
		t.Errorf("seed wire = %s/%s (case %s), want DeleteRow scoped to column 2",
			wire.Method, wire.OpenDialog, wire.Case)
	}
	if ds.Columns[2].Field != "" {
		t.Errorf("an action column binds no field, got %q", ds.Columns[2].Field)
	}
	// The authored Columns prop stays index-aligned so the heading round-trips.
	if maps := colMaps(doc.FindByID("grid")); len(maps) != 3 || entryString(maps, 2, "Title") == "" {
		t.Errorf("authored maps not aligned for the action column: %+v", maps)
	}

	// It shows on the list, labelled by its button, and is the last used row.
	labels := rowLabels(ct.colsTree)
	if len(labels) < 3 || labels[2] != "Delete" {
		t.Errorf("columns list = %v, want the action column third, labelled Delete", labels)
	}
	if ct.includedRows != 3 {
		t.Errorf("includedRows = %d, want 3", ct.includedRows)
	}
}

// TestConfigureData_ActionColumnRowShape: an action row carries the same
// controls as a field row, minus the type it doesn't have.
func TestConfigureData_ActionColumnRowShape(t *testing.T) {
	ct, _ := tableColumnsWizard(t)
	ct.addActionColumn()

	row := ct.colsTree.Root().Children[2]
	if len(row.Cells) != 5 {
		t.Fatalf("action row cells = %d, want 5", len(row.Cells))
	}
	if _, ok := row.Cells[0].(*inputs.Checkbox); !ok {
		t.Errorf("action row should lead with a tick, got %T", row.Cells[0])
	}
	if chip, ok := row.Cells[2].(*inputs.Chip); !ok || chip.Text != "action" {
		t.Errorf("action row should be badged \"action\", got %T", row.Cells[2])
	}
	if _, ok := row.Cells[4].(*inputs.Button); !ok {
		t.Errorf("action row should carry a gear, got %T", row.Cells[4])
	}
}

// TestConfigureData_UntickActionColumnRemovesIt: an action column is not a
// schema field, so there is nothing to re-tick it from — unticking drops it.
func TestConfigureData_UntickActionColumnRemovesIt(t *testing.T) {
	ct, doc := tableColumnsWizard(t)
	ct.addActionColumn()

	ct.removeColumnAt(2)

	ds := datasetForTarget(doc, "grid")
	if len(ds.Columns) != 2 {
		t.Fatalf("columns = %d, want the action column gone", len(ds.Columns))
	}
	for _, c := range ds.Columns {
		if c.Action != nil {
			t.Error("an action column survived the removal")
		}
	}
	if maps := colMaps(doc.FindByID("grid")); len(maps) != 2 {
		t.Errorf("authored maps not trimmed with the column: %+v", maps)
	}
}

// TestConfigureData_ActionColumnHiddenForFence: a fence block's body cannot
// persist an action column, so the affordance is absent rather than inert.
func TestConfigureData_ActionColumnHiddenForFence(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.fenceTable = true
	ct := NewConfigureData()
	ct.Configure("grid", cx)

	if ct.addActionCol == nil {
		t.Fatal("AddActionCol button not resolved from Build()")
	}
	if ct.addActionCol.IsVisible() {
		t.Error("a fence block cannot persist an action column, so the button must be hidden")
	}
}
