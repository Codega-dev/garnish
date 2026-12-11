package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

// A record field bound to a FOREIGN KEY holds an id. Without a list to resolve
// it against, the control renders empty — a ComboBox whose SetValue matches
// none of its (zero) options sits at "nothing selected", which reads as broken
// rather than unbound. These pin the half that turns the id into a name.

// fkSchema: bugs with two foreign keys, and the tables they point at.
var fkSchema = map[string][]schemaColumn{
	"bugs": {
		{Name: "id", Base: "uuid"},
		{Name: "title", Base: "text"},
		{Name: "assigneeId", Base: "uuid", IsFK: true, FKTable: "users"},
		{Name: "stateId", Base: "uuid", IsFK: true, FKTable: "workflowStates"},
	},
	"users": {
		{Name: "id", Base: "uuid"},
		{Name: "name", Base: "text", Nullable: true},
		{Name: "email", Base: "text"},
	},
	"workflowStates": {
		{Name: "id", Base: "uuid"},
		{Name: "name", Base: "text"},
	},
}

func fkColumnsFor(table string) []schemaColumn { return fkSchema[table] }

// fkDoc is a detail form over bugs with a combo per foreign key.
func fkDoc() *models.Document {
	doc := models.New()
	doc.Root.ID = "bug"
	doc.AddChild("bug", models.NodeJSON{Type: "TextInput", ID: "title"})
	doc.AddChild("bug", models.NodeJSON{Type: "ComboBox", ID: "assignee"})
	doc.AddChild("bug", models.NodeJSON{Type: "ComboBox", ID: "state"})
	return doc
}

func optionsFor(doc *models.Document, scope, field string) *models.ColumnFilterSource {
	rb := recordForTarget(doc, scope)
	if rb == nil {
		return nil
	}
	for _, f := range rb.Fields {
		if f.Target == field {
			return f.Options
		}
	}
	return nil
}

// Picking a foreign-key column in the Bind field combo attaches the list the
// field needs: the related table, and the field its rows read as.
func TestFieldOptions_PickingAForeignKeyAttachesItsList(t *testing.T) {
	reg := recordReg()
	doc := fkDoc()
	doc.FindByID("assignee").Type = "SynthText"
	setRecordSource(doc, "bug", "bugs")

	scope := recordForTarget(doc, "bug")
	w := buildFieldBindSection(doc, doc.FindByID("assignee"), reg, scope,
		fkColumnsFor("bugs"), fkColumnsFor, func() {})
	cmb := comboIn(t, w)

	if indexOfString(cmb.Options(), "assigneeId") < 0 {
		t.Fatalf("options = %v, want the raw foreign key offered", cmb.Options())
	}
	// What the combo's subscriber does on a pick. (The pages tests exercise the
	// document mutation rather than driving the widget — a ComboBox's commit
	// path is internal to glimmer.)
	setFieldBinding(doc, "bug", "assignee", "assigneeId")
	refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor)

	src := optionsFor(doc, "bug", "assignee")
	if src == nil {
		t.Fatal("the field bound a foreign key with no option list — the combo will render empty")
	}
	if src.Kind != "relation" || src.Table != "users" {
		t.Errorf("source = %+v, want a relation on users", src)
	}
	if src.FKField != "assigneeId" {
		t.Errorf("FKField = %q, want assigneeId — the id is what gets committed", src.FKField)
	}
	if src.LabelField == "" {
		t.Error("no label field: the picker would list rows by uuid")
	}
	// users.name is nullable, so a fallback is what stops a list of blank rows.
	if src.LabelFallback == "" {
		t.Error("no fallback for a nullable label column — rows with no name list blank")
	}
}

// Re-pointing the same field at a plain column clears the list. Leaving it
// would keep fetching a table of users for a field showing a title.
func TestFieldOptions_MovingOffAForeignKeyClearsTheList(t *testing.T) {
	doc := fkDoc()
	setRecordSource(doc, "bug", "bugs")
	setFieldBinding(doc, "bug", "assignee", "assigneeId")
	refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor)
	if optionsFor(doc, "bug", "assignee") == nil {
		t.Fatal("precondition: no list attached")
	}

	setFieldBinding(doc, "bug", "assignee", "title")
	if !refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor) {
		t.Error("clearing the list reported no change")
	}
	if src := optionsFor(doc, "bug", "assignee"); src != nil {
		t.Errorf("a plain column kept a relation list: %+v", src)
	}
}

// A relationship PATH needs no list: "assignee.name" already carries the name.
func TestFieldOptions_ARelationPathNeedsNoList(t *testing.T) {
	doc := fkDoc()
	setRecordSource(doc, "bug", "bugs")
	setFieldBinding(doc, "bug", "assignee", "assignee.name")
	refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor)

	if src := optionsFor(doc, "bug", "assignee"); src != nil {
		t.Errorf("a path that already carries the name got a list: %+v", src)
	}
}

// Every route to a binding ends in the same state — the naming convention seeds
// bindings without ever passing through the picker, so the pass has to run over
// the whole scope rather than only the field just edited.
func TestFieldOptions_SeededForeignKeyBindingsGetTheirListToo(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.Root.ID = "bug"
	doc.AddChild("bug", models.NodeJSON{Type: "ComboBox", ID: "assigneeId-input"})
	doc.AddChild("bug", models.NodeJSON{Type: "TextInput", ID: "title"})

	applyRecordTable(doc, reg, "bug", "bugs", fkColumnsFor)

	if col := seededColumn(recordForTarget(doc, "bug"), "assigneeId-input", "Value"); col != "assigneeId" {
		t.Fatalf("precondition: seeding bound %q, want assigneeId", col)
	}
	if src := optionsFor(doc, "bug", "assigneeId-input"); src == nil {
		t.Error("a seeded foreign-key field has no option list — only picker-made bindings would work")
	}
}

// Re-pointing the scope at another table re-settles the lists against the NEW
// schema: a surviving binding whose column is a foreign key on both tables must
// point at whatever the new table references.
func TestFieldOptions_RetargetingTheTableResettlesTheLists(t *testing.T) {
	reg := recordReg()
	doc := fkDoc()
	applyRecordTable(doc, reg, "bug", "bugs", fkColumnsFor)
	setFieldBinding(doc, "bug", "assignee", "assigneeId")
	refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor)

	// A second table with the same column name pointing somewhere else.
	other := map[string][]schemaColumn{
		"tasks": {{Name: "assigneeId", Base: "uuid", IsFK: true, FKTable: "teams"}},
		"teams": {{Name: "id", Base: "uuid"}, {Name: "name", Base: "text"}},
	}
	columnsFor := func(table string) []schemaColumn {
		if c, ok := other[table]; ok {
			return c
		}
		return fkSchema[table]
	}
	applyRecordTable(doc, reg, "bug", "tasks", columnsFor)

	src := optionsFor(doc, "bug", "assignee")
	if src == nil {
		t.Fatal("the surviving binding lost its list on retarget")
	}
	if src.Table != "teams" {
		t.Errorf("list table = %q, want teams — it still points at the old table's relation", src.Table)
	}
}

// The list is idempotent: settling twice reports no second change, so the
// inspector doesn't loop rebuilding itself.
func TestFieldOptions_SettlingIsIdempotent(t *testing.T) {
	doc := fkDoc()
	setRecordSource(doc, "bug", "bugs")
	setFieldBinding(doc, "bug", "assignee", "assigneeId")

	if !refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor) {
		t.Fatal("the first pass reported no change")
	}
	if refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor) {
		t.Error("a second pass reported a change — the inspector would rebuild forever")
	}
}

// With the schema unreadable, nothing is settled at all — least of all cleared.
// The table list and the per-table columns are two independent best-effort
// loads, so "no columns" routinely means "I could not read them", and stripping
// every field's option list on that is the same silent loss the retarget pass
// guards against.
func TestFieldOptions_AnUnreadableSchemaSettlesNothing(t *testing.T) {
	doc := fkDoc()
	setRecordSource(doc, "bug", "bugs")
	setFieldBinding(doc, "bug", "assignee", "assigneeId")
	refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor)
	before := optionsFor(doc, "bug", "assignee")
	if before == nil {
		t.Fatal("precondition: no list attached")
	}

	if refreshRecordFieldOptions(doc, "bug", nil, nil) {
		t.Error("settling against an unreadable schema reported a change")
	}
	if got := optionsFor(doc, "bug", "assignee"); got == nil {
		t.Error("the field's option list was stripped because the schema could not be read")
	}
}

// A binding naming a column this table doesn't have — mid-re-point, or a schema
// that moved — keeps whatever it had. There is nothing to decide from.
func TestFieldOptions_AnUnknownColumnIsLeftAlone(t *testing.T) {
	doc := fkDoc()
	setRecordSource(doc, "bug", "bugs")
	setFieldBinding(doc, "bug", "assignee", "assigneeId")
	refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), fkColumnsFor)

	// The same scope, settled against a table that has no such column.
	other := []schemaColumn{{Name: "title", Base: "text"}}
	refreshRecordFieldOptions(doc, "bug", other, fkColumnsFor)
	if optionsFor(doc, "bug", "assignee") == nil {
		t.Error("a binding whose column the table lacks lost its list")
	}
}

// With the schema unreadable there is no label field to pick, so no list is
// attached rather than one that would list every row blank.
func TestFieldOptions_UnreadableFarSideAttachesNothing(t *testing.T) {
	doc := fkDoc()
	setRecordSource(doc, "bug", "bugs")
	setFieldBinding(doc, "bug", "assignee", "assigneeId")

	blind := func(table string) []schemaColumn {
		if table == "bugs" {
			return fkSchema["bugs"]
		}
		return nil
	}
	refreshRecordFieldOptions(doc, "bug", fkColumnsFor("bugs"), blind)
	if src := optionsFor(doc, "bug", "assignee"); src != nil {
		t.Errorf("attached %+v against a far side with no readable columns", src)
	}
}
