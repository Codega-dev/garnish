package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// A foreign key holds an id, which is never what a column should show. These
// tests pin the wizard offering the fields on the far side of the join instead
// — "assignee.name", not "assigneeId".

// ticketsSchemaMeta is a tickets table with two foreign keys, one of them to a
// table that itself has a foreign key (so the one-level rule has something to
// stop at).
func ticketsSchemaMeta(table string) []schemaColumn {
	switch table {
	case "persons":
		return []schemaColumn{
			{Name: "email", Base: "text"},
			{Name: "id", Base: "uuid"},
			{Name: "name", Base: "text"},
			{Name: "orgId", Base: "uuid", IsFK: true, FKTable: "orgs"},
			{Name: "seats", Base: "int"},
		}
	case "workflowStates":
		return []schemaColumn{
			{Name: "id", Base: "uuid"},
			{Name: "name", Base: "text"},
		}
	case "tickets":
		return []schemaColumn{
			{Name: "assigneeId", Base: "uuid", IsFK: true, FKTable: "persons"},
			{Name: "createdAt", Base: "timestamptz"},
			{Name: "stateId", Base: "uuid", IsFK: true, FKTable: "workflowStates"},
			{Name: "title", Base: "text"},
		}
	}
	return nil
}

func ticketsRelationContext(doc *models.Document, committed *int) bindingContext {
	cx := testBindingContext(doc, "grid", bindRows, committed)
	cx.columnsFor = func(table string) []string { return columnNames(ticketsSchemaMeta(table)) }
	cx.columnsMeta = ticketsSchemaMeta
	return cx
}

func ticketsRelationDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "grid"})
	doc.Datasets = []models.Dataset{{Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "tickets"}}}
	return doc
}

func relationWizard(t *testing.T) (*ConfigureData, *models.Document) {
	t.Helper()
	doc := ticketsRelationDoc()
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", ticketsRelationContext(doc, &committed))
	return ct, doc
}

func findRow(rows []columnRow, label string) (columnRow, bool) {
	for _, r := range rows {
		if r.Label == label {
			return r, true
		}
	}
	return columnRow{}, false
}

// TestColumnRows_ForeignKeyBecomesRelationGroup: the Columns list must not
// offer the raw id. Each foreign key contributes a group of the joined table's
// readable fields, bound to dotted paths.
func TestColumnRows_ForeignKeyBecomesRelationGroup(t *testing.T) {
	ct, doc := relationWizard(t)
	rows := ct.columnRows(datasetForTarget(doc, "grid"))

	if r, ok := findRow(rows, "assigneeId"); ok {
		t.Errorf("raw foreign key offered as a column: %+v", r)
	}
	g, ok := findRow(rows, "assignee")
	if !ok {
		t.Fatalf("no relation group for assigneeId; rows=%+v", rows)
	}
	if !g.Rel || g.Field != "" {
		t.Errorf("relation group binds something itself: %+v", g)
	}
	if g.Badge != "rel" {
		t.Errorf("relation group badge = %q, want rel", g.Badge)
	}

	want := map[string]string{"assignee.email": "text", "assignee.name": "text", "assignee.seats": "int"}
	got := map[string]string{}
	for _, c := range g.Children {
		got[c.Field] = c.Badge
	}
	if len(got) != len(want) {
		t.Fatalf("relation children = %v, want %v", got, want)
	}
	for f, badge := range want {
		if got[f] != badge {
			t.Errorf("child %q badge = %q, want %q", f, got[f], badge)
		}
	}
}

// The related row's own id and its own foreign keys are not display fields: an
// id is not readable and a nested FK would need a second hop the query doesn't
// make.
func TestColumnRows_RelationSkipsIdsAndNestedKeys(t *testing.T) {
	ct, doc := relationWizard(t)
	g, ok := findRow(ct.columnRows(datasetForTarget(doc, "grid")), "assignee")
	if !ok {
		t.Fatal("no relation group for assigneeId")
	}
	for _, c := range g.Children {
		if c.Field == "assignee.id" || c.Field == "assignee.orgId" {
			t.Errorf("relation group offers %q, which no column should show", c.Field)
		}
	}
}

// A joined field already in use is a column, so it belongs in the used run at
// the top — not offered a second time inside its group.
func TestColumnRows_UsedRelationPathLeavesItsGroup(t *testing.T) {
	ct, doc := relationWizard(t)
	ct.toggleField("assignee.name", true)

	rows := ct.columnRows(datasetForTarget(doc, "grid"))
	used, ok := findRow(rows, "assignee.name")
	if !ok || used.ColIdx < 0 {
		t.Fatalf("included relation path is not a used row: %+v", rows)
	}
	g, ok := findRow(rows, "assignee")
	if !ok {
		t.Fatal("relation group vanished once one of its fields was used")
	}
	for _, c := range g.Children {
		if c.Field == "assignee.name" {
			t.Error("used relation path is still offered inside its group")
		}
	}
}

// A relation whose fields are all used has nothing left to disclose; a caret
// that opens onto nothing is a dead control.
func TestColumnRows_ExhaustedRelationGroupDisappears(t *testing.T) {
	ct, doc := relationWizard(t)
	for _, f := range []string{"assignee.email", "assignee.name", "assignee.seats"} {
		ct.toggleField(f, true)
	}
	if g, ok := findRow(ct.columnRows(datasetForTarget(doc, "grid")), "assignee"); ok {
		t.Errorf("empty relation group still offered: %+v", g)
	}
}

// TestIncludeRelationPath_SeedsRelationSource is the load-bearing one. The
// column displays the far-side label but the funnel predicate, the dropdown's
// committed value and the query's extra FK selection all key off the near-side
// foreign key — none of which happen without the FilterSource.
func TestIncludeRelationPath_SeedsRelationSource(t *testing.T) {
	ct, doc := relationWizard(t)
	ct.toggleField("assignee.name", true)

	ds := datasetForTarget(doc, "grid")
	if len(ds.Columns) != 1 || ds.Columns[0].Field != "assignee.name" {
		t.Fatalf("columns = %+v, want one bound to assignee.name", ds.Columns)
	}
	fs := ds.Columns[0].FilterSource
	if fs == nil {
		t.Fatal("relation column has no FilterSource: no funnel, no dropdown, and the FK is never selected")
	}
	if fs.Kind != "relation" || fs.Table != "persons" || fs.LabelField != "name" || fs.FKField != "assigneeId" {
		t.Errorf("FilterSource = %+v, want relation persons.name via assigneeId", fs)
	}
}

// A relation path is the one picker-backed column with a meaningful read-only
// form: Label shows the joined name, Dropdown additionally re-points the row.
// An enum has no such split and stays picker-only.
func TestCellTypesForColumn_RelationPathOffersLabelAndDropdown(t *testing.T) {
	ct, doc := relationWizard(t)
	ct.toggleField("assignee.name", true)
	ds := datasetForTarget(doc, "grid")

	got := ct.cellTypesForColumn(ds, 0)
	if len(got) != 3 || got[0] != labelCellType || got[1] != dropdownCellType || got[2] != richTextCellType {
		t.Errorf("relation path cell types = %v, want [Label Dropdown Rich text]", got)
	}
}

// A workflow-state relation keeps its transitions dropdown: the options are the
// legal next states, which is a stricter set than "every row of that table".
func TestIncludeRelationPath_WorkflowStateKeepsTransitions(t *testing.T) {
	ct, doc := relationWizard(t)
	ct.toggleField("state.name", true)
	ds := datasetForTarget(doc, "grid")
	if got := columnDropdownKind(ds, 0); got != "transitions" {
		t.Errorf("state.name dropdown kind = %q, want transitions", got)
	}
}

// Without the typed schema — offline, or a host that wires no columnsMeta —
// the list degrades to the flat name vocabulary rather than showing nothing.
func TestColumnRows_NoSchemaFallsBackToFlatNames(t *testing.T) {
	doc := ticketsRelationDoc()
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsFor = func(string) []string { return []string{"title", "assigneeId"} }
	cx.columnsMeta = nil
	ct := NewConfigureData()
	ct.Configure("grid", cx)

	rows := ct.columnRows(datasetForTarget(doc, "grid"))
	if _, ok := findRow(rows, "assigneeId"); !ok {
		t.Errorf("without a schema the flat field list should still be offered: %+v", rows)
	}
	for _, r := range rows {
		if r.Rel {
			t.Errorf("relation group invented without schema metadata: %+v", r)
		}
	}
}

// populateColumns rebuilds every node on each commit, so ticking a field inside
// a relation group would snap that group shut under the pointer if the open
// state weren't carried across.
func TestPopulateColumns_RelationGroupStaysOpenAcrossRebuilds(t *testing.T) {
	ct, doc := relationWizard(t)
	ct.rebuildColumns(datasetForTarget(doc, "grid"))

	// A group row carries no Label (the Tree would paint it into column 0), so
	// its identity comes from relNodeName.
	var found bool
	for n, name := range ct.relNodeName {
		if name == "assignee" {
			n.Expanded = true
			found = true
		}
	}
	if !found {
		t.Fatal("no assignee group row in the rebuilt list")
	}

	ct.toggleField("assignee.name", true)

	found = false
	for n, name := range ct.relNodeName {
		if name != "assignee" {
			continue
		}
		found = true
		if !n.Expanded {
			t.Error("relation group collapsed when a field inside it was ticked")
		}
	}
	if !found {
		t.Fatal("assignee group row gone after the rebuild")
	}
}

// A relation group must not carry a bindable field: every row is grabbable, and
// a drag reads rowField to decide what to include. With the relation's name
// there, dragging the group row would author a column bound to "assignee",
// which is not a field.
func TestPopulateColumns_RelationGroupRowBindsNothing(t *testing.T) {
	ct, doc := relationWizard(t)
	ct.rebuildColumns(datasetForTarget(doc, "grid"))

	for n, name := range ct.relNodeName {
		if got := ct.rowField(n, n.Label); got != "" {
			t.Errorf("relation group %q reports field %q; a drag would bind it", name, got)
		}
	}
}
