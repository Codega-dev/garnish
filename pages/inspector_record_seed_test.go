package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

// seedDoc builds a scope bound to "persons" with the given children under it.
func seedDoc(children ...models.NodeJSON) *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	for _, c := range children {
		doc.AddChild("card", c)
	}
	setRecordSource(doc, "card", "persons")
	return doc
}

func TestBindNameKey_FoldsCaseAndSeparators(t *testing.T) {
	for _, s := range []string{"filePath", "file-path", "file_path", "File Path", "FILE__PATH"} {
		if got := bindNameKey(s); got != "filepath" {
			t.Errorf("bindNameKey(%q) = %q, want filepath", s, got)
		}
	}
	if got := bindNameKey("state2"); got != "state2" {
		t.Errorf("digits should survive: got %q", got)
	}
}

// seededColumn reads the column a seeding pass bound to target, whatever
// address form it took (property or legacy primary): prop names the
// property the test's subjects feed (Text for Labels, Checked for Switch).
func seededColumn(rb *models.RecordBinding, target, prop string) string {
	col, _, _ := fieldBindingFor(rb, target, prop, prop)
	return col
}

// The separator style a control is named in is an authoring habit; the schema's
// is a schema habit. Neither should decide whether a name matches.
func TestSeedRecordFields_MatchesAcrossSeparatorStyles(t *testing.T) {
	doc := seedDoc(
		models.NodeJSON{Type: "Label", ID: "file-path"},
		models.NodeJSON{Type: "Label", ID: "created_at"},
		models.NodeJSON{Type: "Label", ID: "StateID"},
	)
	cols := []schemaColumn{
		{Name: "filePath", Base: "string"},
		{Name: "createdAt", Base: "string"},
		{Name: "stateId", Base: "string"},
	}
	if n := seedRecordFields(doc, catalog.New(), "card", cols); n != 3 {
		t.Fatalf("seeded %d, want 3", n)
	}
	rb := recordForTarget(doc, "card")
	for id, want := range map[string]string{
		"file-path":  "filePath",
		"created_at": "createdAt",
		"StateID":    "stateId",
	} {
		if got := seededColumn(rb, id, "Text"); got != want {
			t.Errorf("seededColumn(%q) = %q, want %q", id, got, want)
		}
	}
}

// Two controls claiming one column can't both have it and neither should win by
// document order, so the convention withdraws and says so.
func TestSeedRecordFields_AmbiguousNameBindsNothing(t *testing.T) {
	doc := seedDoc(
		models.NodeJSON{Type: "Label", ID: "title"},
		models.NodeJSON{Type: "Label", ID: "Title"},
		models.NodeJSON{Type: "Label", ID: "city"},
	)
	cols := []schemaColumn{{Name: "title", Base: "string"}, {Name: "city", Base: "string"}}
	rep := seedRecordFieldsReport(doc, catalog.New(), "card", cols)

	if len(rep.Bound) != 1 || rep.Bound[0].Target != "city" {
		t.Errorf("bound = %+v, want city only", rep.Bound)
	}
	if len(rep.Ambiguous) != 1 || rep.Ambiguous[0] != "title" {
		t.Errorf("ambiguous = %v, want [title]", rep.Ambiguous)
	}
	rb := recordForTarget(doc, "card")
	if fieldColumn(rb, "title") != "" || fieldColumn(rb, "Title") != "" {
		t.Error("an ambiguous name should leave both controls unbound")
	}
}

// Two columns of one table that fold together make that name unusable from
// either side.
func TestSeedRecordFields_AmbiguousColumnsWithdrawTheName(t *testing.T) {
	doc := seedDoc(models.NodeJSON{Type: "Label", ID: "filePath"})
	cols := []schemaColumn{{Name: "filePath", Base: "string"}, {Name: "file_path", Base: "string"}}
	rep := seedRecordFieldsReport(doc, catalog.New(), "card", cols)

	if len(rep.Bound) != 0 {
		t.Errorf("bound %+v, want nothing", rep.Bound)
	}
	if len(rep.Ambiguous) != 2 {
		t.Errorf("ambiguous = %v, want both column names", rep.Ambiguous)
	}
}

// The report's job is to say what the convention noticed and would not decide.
// An unshown column is the half nothing else can surface: an unbound control is
// visible on the canvas, a column nothing displays is invisible everywhere.
func TestSeedRecordFieldsReport_MismatchAndUnshown(t *testing.T) {
	doc := seedDoc(
		models.NodeJSON{Type: "Label", ID: "name"},
		models.NodeJSON{Type: "ButtonGroup", ID: "city"}, // bool sink, text column
		models.NodeJSON{Type: "Container", ID: "inner"},  // no input at all: silent
	)
	cols := []schemaColumn{
		{Name: "name", Base: "string"},
		{Name: "city", Base: "string"},
		{Name: "age", Base: "int"},
	}
	rep := seedRecordFieldsReport(doc, catalog.New(), "card", cols)

	if len(rep.Bound) != 1 || rep.Bound[0].Column != "name" {
		t.Errorf("bound = %+v, want name only", rep.Bound)
	}
	if len(rep.Mismatched) != 1 || rep.Mismatched[0].Target != "city" || rep.Mismatched[0].Base != "string" {
		t.Errorf("mismatched = %+v, want the switch group on city", rep.Mismatched)
	}
	if len(rep.Unshown) != 2 || rep.Unshown[0] != "city" || rep.Unshown[1] != "age" {
		t.Errorf("unshown = %v, want [city age]", rep.Unshown)
	}
	if notes := recordSeedNotes(rep); len(notes) != 2 {
		t.Errorf("notes = %+v, want a mismatch line and an unshown line", notes)
	}
}

// A column an existing binding already displays is spoken for, so a control
// that happens to be named after it doesn't take it away.
func TestSeedRecordFields_LeavesATakenColumnAlone(t *testing.T) {
	doc := seedDoc(
		models.NodeJSON{Type: "Label", ID: "heading"},
		models.NodeJSON{Type: "Label", ID: "title"},
	)
	setFieldBinding(doc, "card", "heading", "title")

	cols := []schemaColumn{{Name: "title", Base: "string"}}
	if n := seedRecordFields(doc, catalog.New(), "card", cols); n != 0 {
		t.Errorf("seeded %d, want 0 — the column is already shown", n)
	}
	rb := recordForTarget(doc, "card")
	if fieldColumn(rb, "title") != "" || fieldColumn(rb, "heading") != "title" {
		t.Error("the binding that had the column should keep it")
	}
}

// Rendering the inspector draws the standing report on every rebuild, so
// computing it must not bind anything.
func TestPreviewRecordSeed_LeavesTheDocumentAlone(t *testing.T) {
	doc := seedDoc(models.NodeJSON{Type: "Label", ID: "name"})
	cols := []schemaColumn{{Name: "name", Base: "string"}}

	rep := previewRecordSeed(doc, catalog.New(), "card", cols)
	if len(rep.Bound) != 1 {
		t.Fatalf("preview should report the binding it would make, got %+v", rep.Bound)
	}
	if fieldColumn(recordForTarget(doc, "card"), "name") != "" {
		t.Error("preview bound a field")
	}
	if n := seedRecordFields(doc, catalog.New(), "card", cols); n != 1 {
		t.Errorf("the real pass should then bind %d, want 1", n)
	}
}

func seedRename(doc *models.Document, oldID, newID string) {
	if n := doc.FindByID(oldID); n != nil {
		n.ID = newID
	}
	doc.RenameRefs(oldID, newID)
}

// Naming a control after a column is the gesture the convention exists for.
func TestSeedRenamedRecordField_BindsOnRename(t *testing.T) {
	doc := seedDoc(models.NodeJSON{Type: "Label", ID: "Label3"})
	cols := func(string) []schemaColumn { return []schemaColumn{{Name: "title", Base: "string"}} }

	seedRename(doc, "Label3", "title")
	if !seedRenamedRecordField(doc, catalog.New(), "Label3", "title", cols) {
		t.Fatal("renaming a control onto a column name should bind it")
	}
	if got := fieldColumn(recordForTarget(doc, "card"), "title"); got != "title" {
		t.Errorf("bound column = %q, want title", got)
	}
}

// Ids arrive a keystroke at a time, so typing "identifier" passes through "id"
// — a column on nearly every table. A binding that says exactly what the old
// name said goes with the old name, which is what makes the convention safe to
// run mid-word.
func TestSeedRenamedRecordField_TransientIdIsGivenBack(t *testing.T) {
	doc := seedDoc(models.NodeJSON{Type: "Label", ID: "Label3"})
	reg := catalog.New()
	cols := func(string) []schemaColumn {
		return []schemaColumn{{Name: "id", Base: "string"}, {Name: "title", Base: "string"}}
	}
	rb := recordForTarget(doc, "card")

	for _, step := range []struct{ from, to string }{{"Label3", "id"}, {"id", "ide"}, {"ide", "identifier"}} {
		seedRename(doc, step.from, step.to)
		seedRenamedRecordField(doc, reg, step.from, step.to, cols)
	}
	if got := fieldColumn(rb, "identifier"); got != "" {
		t.Errorf("typing through %q left the control bound to %q", "id", got)
	}
}

// A control the author bound against its name is a disagreement on purpose, and
// renaming it must not overrule that.
func TestSeedRenamedRecordField_LeavesAnAuthoredBindingAlone(t *testing.T) {
	doc := seedDoc(models.NodeJSON{Type: "Label", ID: "summary"})
	reg := catalog.New()
	cols := func(string) []schemaColumn {
		return []schemaColumn{{Name: "title", Base: "string"}, {Name: "blurb", Base: "string"}}
	}
	setFieldBinding(doc, "card", "summary", "title")

	seedRename(doc, "summary", "blurb")
	if seedRenamedRecordField(doc, reg, "summary", "blurb", cols) {
		t.Error("an authored binding should not move")
	}
	if got := fieldColumn(recordForTarget(doc, "card"), "blurb"); got != "title" {
		t.Errorf("bound column = %q, want the authored title", got)
	}
}

// One column can't be two controls by convention.
func TestSeedRenamedRecordField_ColumnAlreadyTaken(t *testing.T) {
	doc := seedDoc(
		models.NodeJSON{Type: "Label", ID: "heading"},
		models.NodeJSON{Type: "Label", ID: "Label7"},
	)
	reg := catalog.New()
	cols := func(string) []schemaColumn { return []schemaColumn{{Name: "title", Base: "string"}} }
	setFieldBinding(doc, "card", "heading", "title")

	seedRename(doc, "Label7", "title")
	if seedRenamedRecordField(doc, reg, "Label7", "title", cols) {
		t.Error("the column is already shown; the rename should bind nothing")
	}
	rb := recordForTarget(doc, "card")
	if fieldColumn(rb, "title") != "" {
		t.Error("second control should be unbound")
	}
	if fieldColumn(rb, "heading") != "title" {
		t.Error("the control that already had the column should keep it")
	}
}

// The seed action is an offer to do something, so it only exists while there is
// something to do: once every matching control is bound it has no effect, and a
// control with no effect is one the panel shouldn't render.
func TestBuildRecordSeedRow_ButtonOnlyWhileThereIsSomethingToBind(t *testing.T) {
	doc := seedDoc(models.NodeJSON{Type: "Label", ID: "name"})
	reg := catalog.New()
	cols := []schemaColumn{{Name: "name", Base: "string"}, {Name: "age", Base: "int"}}

	row := buildRecordSeedRow(doc, reg, "card", cols, nil)
	if btn, _ := core.FindByID(row, "ed_recordSeedBtn").(interface{ IsVisible() bool }); btn == nil || !btn.IsVisible() {
		t.Fatal("an unbound match should offer the seed action")
	}
	seedRecordFields(doc, reg, "card", cols)
	if btn, _ := core.FindByID(buildRecordSeedRow(doc, reg, "card", cols, nil), "ed_recordSeedBtn").(interface{ IsVisible() bool }); btn != nil && btn.IsVisible() {
		t.Error("with nothing left to bind the action should not render")
	}
}

// A widget outside any record scope is simply not the convention's business.
func TestSeedRenamedRecordField_NoScope(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "Label3"})
	cols := func(string) []schemaColumn { return []schemaColumn{{Name: "title", Base: "string"}} }

	seedRename(doc, "Label3", "title")
	if seedRenamedRecordField(doc, catalog.New(), "Label3", "title", cols) {
		t.Error("no scope, nothing to bind")
	}
}
