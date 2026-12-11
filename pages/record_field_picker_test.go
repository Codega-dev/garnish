package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A tickets table with two foreign keys, and the tables they point at. Mirrors
// the shape a ticket-kind row has after omni flattens anchor ∪ extension: the
// anchor's columns are local, and only real relationships need a join.
var pickerSchema = map[string][]schemaColumn{
	"tickets": {
		{Name: "id", Base: "uuid"},
		{Name: "title", Base: "text"},
		{Name: "archived", Base: "bool"},
		{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users"},
		{Name: "stateId", Base: "uuid", IsFK: true, FKTable: "states"},
	},
	"users": {
		{Name: "id", Base: "uuid"},
		{Name: "name", Base: "text"},
		{Name: "email", Base: "text"},
		{Name: "active", Base: "bool"},
		{Name: "teamId", Base: "uuid", IsFK: true, FKTable: "teams"},
	},
	"states": {
		{Name: "id", Base: "uuid"},
		{Name: "label", Base: "text"},
	},
}

func pickerColumnsFor(table string) []schemaColumn { return pickerSchema[table] }

// pickerFor builds the Bind-field combo for one field widget inside a scope
// bound to `tickets`, returning the combo plus the doc so a caller can assert
// on what a pick would store. The subjects are synthetic value sinks with no
// Fields-list properties, so the primary combo (not the per-property twins)
// renders: SynthText takes strings, SynthBool takes bools.
func pickerFor(t *testing.T, fieldType, fieldID string) (*inputs.ComboBox, *models.Document) {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	reg.Register(&catalog.Entry{Type: "SynthText", Inputs: []catalog.BindInput{{Field: "value", Type: "string", Setter: "SetValue"}}})
	reg.Register(&catalog.Entry{Type: "SynthBool", Inputs: []catalog.BindInput{{Field: "value", Type: "bool", Setter: "SetValue"}}})
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: fieldType, ID: fieldID})
	setRecordSource(doc, "detail-card", "tickets")

	scope := recordForTarget(doc, "detail-card")
	node := doc.FindByID(fieldID)
	w := buildFieldBindSection(doc, node, reg, scope, pickerColumnsFor("tickets"), pickerColumnsFor, func() {})
	if w == nil {
		t.Fatalf("no Bind field control for a %s inside a scope", fieldType)
	}
	cmb, _ := w.(*inputs.ComboBox)
	if cmb == nil {
		cmb, _ = core.FindByID(w, "ed_recordField").(*inputs.ComboBox)
	}
	if cmb == nil {
		t.Fatalf("Bind field control is %T, not a ComboBox", w)
	}
	return cmb, doc
}

func optionIndex(cmb *inputs.ComboBox, want string) int {
	return indexOfString(cmb.Options(), want)
}

// The feature: a text field can bind a joined column, offered as a dotted path
// and grouped under the relationship it crosses. Without this the only way to
// show an owner's name was to bind the raw uuid.
func TestFieldPicker_OffersRelationPathsGroupedByRelationship(t *testing.T) {
	cmb, _ := pickerFor(t, "SynthText", "owner-name")

	for _, want := range []string{"title", "owner.name", "owner.email", "state.label"} {
		if optionIndex(cmb, want) < 0 {
			t.Errorf("missing option %q; got %v", want, cmb.Options())
		}
	}
	if cmb.GroupBy == nil {
		t.Fatal("options are not grouped — a joined field would read as a column of the table itself")
	}
	if got := cmb.GroupBy(0, "title"); got != "tickets" {
		t.Errorf("local column grouped under %q, want the table name", got)
	}
	if got := cmb.GroupBy(0, "owner.name"); got != "owner" {
		t.Errorf("joined column grouped under %q, want the relationship name", got)
	}
	if got := cmb.GroupBy(0, "(none)"); got != "" {
		t.Errorf("(none) grouped under %q, want no group", got)
	}
}

// Groups only work if same-group options are adjacent — the subheader is
// emitted when the group key changes, so an interleaved list would repeat
// headers (or bury an option under someone else's).
func TestFieldPicker_GroupedOptionsAreContiguous(t *testing.T) {
	cmb, _ := pickerFor(t, "SynthText", "owner-name")

	seen := map[string]bool{}
	prev := ""
	for _, opt := range cmb.Options() {
		g := cmb.GroupBy(0, opt)
		if g == prev {
			continue
		}
		if seen[g] {
			t.Errorf("group %q is split across the list: %v", g, cmb.Options())
		}
		seen[g] = true
		prev = g
	}
}

// The type gate has to hold across the join too: a Switch is offered the bool
// columns on both sides and nothing else, or the form seeds a checkbox from a
// name.
func TestFieldPicker_RelationPathsRespectTheWidgetsInputType(t *testing.T) {
	cmb, _ := pickerFor(t, "SynthBool", "flag")

	if optionIndex(cmb, "archived") < 0 {
		t.Errorf("local bool column not offered to a Switch; got %v", cmb.Options())
	}
	if optionIndex(cmb, "owner.active") < 0 {
		t.Errorf("joined bool column not offered to a Switch; got %v", cmb.Options())
	}
	for _, unwanted := range []string{"title", "owner.name", "owner.email", "state.label"} {
		if optionIndex(cmb, unwanted) >= 0 {
			t.Errorf("text column %q offered to a Switch; got %v", unwanted, cmb.Options())
		}
	}
	// "states" has no bool column, so it contributes nothing — and a subheader
	// over no options is worse than no subheader.
	if got := cmb.GroupBy(0, "state.label"); got != "" {
		t.Errorf("a relationship with no compatible field still produced group %q", got)
	}
}

// One level, not a tree: users.teamId is a foreign key of the far side, so
// "owner.team.name" is not offered. It also means the walk can't cycle.
func TestFieldPicker_StopsAtOneJoin(t *testing.T) {
	cmb, _ := pickerFor(t, "SynthText", "owner-name")

	for _, opt := range cmb.Options() {
		if opt == "owner.teamId" || opt == "owner.team.name" {
			t.Errorf("picker crossed a second join: %q", opt)
		}
	}
}

// With no foreign keys there is nothing to distinguish, so the list stays flat —
// grouping every option under one header would be noise.
func TestFieldPicker_NoRelationsMeansNoGrouping(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "SynthText", ID: "label-field"})
	setRecordSource(doc, "detail-card", "states")

	w := buildFieldBindSection(doc, doc.FindByID("label-field"), reg,
		recordForTarget(doc, "detail-card"), pickerColumnsFor("states"), pickerColumnsFor, func() {})
	cmb, _ := w.(*inputs.ComboBox)
	if cmb == nil {
		t.Fatalf("Bind field control is %T, not a ComboBox", w)
	}
	if cmb.GroupBy != nil {
		t.Error("a table with no relationships should render a flat list")
	}
	if optionIndex(cmb, "label") < 0 {
		t.Errorf("local column missing: %v", cmb.Options())
	}
}

// Without a schema connection the picker degrades to the local columns it was
// given rather than offering relationships it cannot resolve.
func TestFieldPicker_WithoutSchemaAccessOffersOnlyLocalColumns(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "SynthText", ID: "owner-name"})
	setRecordSource(doc, "detail-card", "tickets")

	w := buildFieldBindSection(doc, doc.FindByID("owner-name"), reg,
		recordForTarget(doc, "detail-card"), pickerColumnsFor("tickets"), nil, func() {})
	cmb, _ := w.(*inputs.ComboBox)
	if cmb == nil {
		t.Fatalf("Bind field control is %T, not a ComboBox", w)
	}
	if cmb.GroupBy != nil {
		t.Error("no schema access, so nothing to group")
	}
	if optionIndex(cmb, "title") < 0 {
		t.Errorf("local columns should still be offered: %v", cmb.Options())
	}
	for _, opt := range cmb.Options() {
		if opt == "owner.name" {
			t.Error("offered a relationship path with no way to resolve the far table")
		}
	}
}

// A binding already made shows as the selection when the picker reopens —
// including a joined one, which is the case that has to survive the grouping.
func TestFieldPicker_PreselectsAnExistingRelationBinding(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "SynthText", ID: "owner-name"})
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBinding(doc, "detail-card", "owner-name", "owner.name")

	w := buildFieldBindSection(doc, doc.FindByID("owner-name"), reg,
		recordForTarget(doc, "detail-card"), pickerColumnsFor("tickets"), pickerColumnsFor, func() {})
	cmb := w.(*inputs.ComboBox)
	if got := cmb.Options()[cmb.Selected]; got != "owner.name" {
		t.Errorf("selection = %q, want the stored relation path", got)
	}
	if cmb.GroupBy(cmb.Selected, "owner.name") != "owner" {
		t.Error("the selected relation path lost its group")
	}
}

// A binding the schema no longer offers is kept — but ungrouped and up front,
// not trailing the last relationship where it would render as one of its fields.
func TestFieldPicker_StaleBindingIsKeptOutsideTheGroups(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "SynthText", ID: "owner-name"})
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBinding(doc, "detail-card", "owner-name", "owner.formerHandle") // column since dropped

	w := buildFieldBindSection(doc, doc.FindByID("owner-name"), reg,
		recordForTarget(doc, "detail-card"), pickerColumnsFor("tickets"), pickerColumnsFor, func() {})
	cmb := w.(*inputs.ComboBox)

	idx := optionIndex(cmb, "owner.formerHandle")
	if idx < 0 {
		t.Fatalf("stale binding was silently dropped: %v", cmb.Options())
	}
	if cmb.Selected != idx {
		t.Errorf("stale binding is not the selection (%d, want %d)", cmb.Selected, idx)
	}
	if got := cmb.GroupBy(idx, "owner.formerHandle"); got != "" {
		t.Errorf("stale binding grouped under %q — it would read as a live field of that relationship", got)
	}
	if idx > optionIndex(cmb, "title") {
		t.Errorf("stale binding sits at %d, after the grouped options — it belongs up front", idx)
	}
}

// Re-pointing a scope has to judge a relationship path on the same terms as a
// local column: the new table keeps it only if it carries the same foreign key
// AND the far side still has that field. Checking only local columns would drop
// every joined binding on any table change, including a change between two
// tables that both have an owner.
func TestRetarget_RelationPathSurvivesWhenTheNewTableHasTheSameJoin(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "SynthText", ID: "owner-name"})
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBinding(doc, "detail-card", "owner-name", "owner.name")

	// "incidents" is a different table with the same ownerId → users edge.
	schema := map[string][]schemaColumn{
		"incidents": {
			{Name: "id", Base: "uuid"},
			{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users"},
		},
		"audits": { // no owner at all
			{Name: "id", Base: "uuid"},
			{Name: "note", Base: "text"},
		},
		"users": pickerSchema["users"],
	}
	columnsFor := func(table string) []schemaColumn { return schema[table] }

	applyRecordTable(doc, reg, "detail-card", "incidents", columnsFor)
	if got := fieldColumn(recordForTarget(doc, "detail-card"), "owner-name"); got != "owner.name" {
		t.Errorf("joined binding dropped by a table change that kept the relationship: %q", got)
	}

	applyRecordTable(doc, reg, "detail-card", "audits", columnsFor)
	if got := fieldColumn(recordForTarget(doc, "detail-card"), "owner-name"); got != "" {
		t.Errorf("joined binding survived onto a table with no such relationship: %q", got)
	}
}
