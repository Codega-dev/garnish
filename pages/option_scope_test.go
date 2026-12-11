package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// A picker over a table that holds more than one kind of row offers rows that
// make no sense in the slot: a Users table carrying service accounts alongside
// people lists "Wiki Plugin" as a candidate assignee. These tests pin the
// authored narrowing that fixes it — authored, because which rows are eligible
// is a product decision the schema can't answer.

// assigneeSchemaMeta mirrors the live omni shape: bugs joining users (which
// classifies its rows by an enum) and workflowStates (which classifies nothing).
func assigneeSchemaMeta(table string) []schemaColumn {
	switch table {
	case "users":
		return []schemaColumn{
			{Name: "email", Base: "text"},
			{Name: "id", Base: "uuid"},
			{Name: "kind", Base: "enum", EnumValues: []string{"human", "plugin"}},
			{Name: "name", Base: "text", Nullable: true},
			{Name: "planId", Base: "uuid", IsFK: true, FKTable: "plans"},
		}
	case "workflowStates":
		return []schemaColumn{
			{Name: "id", Base: "uuid"},
			{Name: "name", Base: "text"},
		}
	case "bugs":
		return []schemaColumn{
			{Name: "assigneeId", Base: "uuid", IsFK: true, FKTable: "users"},
			{Name: "stateId", Base: "uuid", IsFK: true, FKTable: "workflowStates"},
			{Name: "title", Base: "text"},
		}
	}
	return nil
}

// scopeWizard is a wizard over the bugs table with one column already bound to
// the assignee's name, the column the narrowing is authored on.
func scopeWizard(t *testing.T) (*ConfigureData, *models.Dataset) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{{
			Field: "assignee.name",
			FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name",
				LabelFallback: "email", FKField: "assigneeId",
			},
		}},
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsFor = func(table string) []string { return columnNames(assigneeSchemaMeta(table)) }
	cx.columnsMeta = assigneeSchemaMeta
	ct := NewConfigureData()
	ct.Configure("grid", cx)
	return ct, datasetForTarget(doc, "grid")
}

// Only enum columns can narrow an option list. A row is picked by class, not by
// a predicate over its text — offering "email" or "name" here would be offering
// to author a query, which is not what the control is.
func TestRelationFilterFields_OnlyEnums(t *testing.T) {
	got := relationFilterFields(assigneeSchemaMeta("users"))
	if len(got) != 1 || got[0].Name != "kind" {
		names := make([]string, len(got))
		for i, c := range got {
			names[i] = c.Name
		}
		t.Errorf("classifiers = %v, want [kind]", names)
	}
}

// An enum column with no declared values can't narrow anything — offering it
// would produce a picker whose value list is empty.
func TestRelationFilterFields_SkipsValuelessEnum(t *testing.T) {
	cols := []schemaColumn{{Name: "kind", Base: "enum"}}
	if got := relationFilterFields(cols); len(got) != 0 {
		t.Errorf("classifiers = %+v, want none", got)
	}
}

// A relation column offers the classifying fields of the table it joins to.
// Values stay empty until a field is chosen: they belong to the field, and
// there is no field yet.
func TestOptionScopeFor_OffersClassifiersOfTheJoinedTable(t *testing.T) {
	ct, ds := scopeWizard(t)
	fields, values, curField, curValue := ct.optionScopeFor(ds, 0, "assignee.name")
	if len(fields) != 1 || fields[0] != "kind" {
		t.Errorf("fields = %v, want [kind]", fields)
	}
	if len(values) != 0 {
		t.Errorf("values = %v, want none before a field is chosen", values)
	}
	if curField != "" || curValue != "" {
		t.Errorf("current = %q/%q, want empty", curField, curValue)
	}
}

// Once a field is authored, its values are offered — read off the schema, not
// off a list anyone typed.
func TestOptionScopeFor_OffersTheChosenFieldsValues(t *testing.T) {
	ct, ds := scopeWizard(t)
	ds.Columns[0].FilterSource.OptionFilterField = "kind"
	ds.Columns[0].FilterSource.OptionFilterValue = "human"

	fields, values, curField, curValue := ct.optionScopeFor(ds, 0, "assignee.name")
	if len(fields) != 1 || fields[0] != "kind" {
		t.Errorf("fields = %v, want [kind]", fields)
	}
	if len(values) != 2 || values[0] != "human" || values[1] != "plugin" {
		t.Errorf("values = %v, want [human plugin]", values)
	}
	if curField != "kind" || curValue != "human" {
		t.Errorf("current = %q/%q, want kind/human", curField, curValue)
	}
}

// A plain column has no option list to narrow, and a relation to a table that
// classifies nothing has no way to narrow one. Both report nothing, which hides
// the control rather than showing an empty picker.
func TestOptionScopeFor_EmptyWhenNothingToNarrowBy(t *testing.T) {
	ct, ds := scopeWizard(t)
	for _, field := range []string{"title", "state.name"} {
		fields, _, _, _ := ct.optionScopeFor(ds, 0, field)
		if len(fields) != 0 {
			t.Errorf("%s: fields = %v, want none", field, fields)
		}
	}
}

// Changing the classifying field clears the value beside it. A value belongs to
// the field it came from; carried across, it filters against a field with no
// such value and the picker comes back empty — the exact failure the control
// exists to prevent.
func TestSetColumnOptionScope_ChangingFieldClearsTheValue(t *testing.T) {
	ct, ds := scopeWizard(t)
	ct.setColumnOptionScope(0, "OptionScopeField", "kind")
	ct.setColumnOptionScope(0, "OptionScopeValue", "human")
	if fs := ds.Columns[0].FilterSource; fs.OptionFilterField != "kind" || fs.OptionFilterValue != "human" {
		t.Fatalf("scope = %q/%q, want kind/human", fs.OptionFilterField, fs.OptionFilterValue)
	}

	ct.setColumnOptionScope(0, "OptionScopeField", "status")
	fs := ds.Columns[0].FilterSource
	if fs.OptionFilterField != "status" {
		t.Errorf("field = %q, want status", fs.OptionFilterField)
	}
	if fs.OptionFilterValue != "" {
		t.Errorf("value = %q, want cleared when the field changes", fs.OptionFilterValue)
	}
}

// Re-picking the same field must not clear the value — the form re-seeds the
// pair after every change, and a no-op re-pick that wiped the value would make
// the setting impossible to keep.
func TestSetColumnOptionScope_SameFieldKeepsTheValue(t *testing.T) {
	ct, ds := scopeWizard(t)
	ct.setColumnOptionScope(0, "OptionScopeField", "kind")
	ct.setColumnOptionScope(0, "OptionScopeValue", "human")
	ct.setColumnOptionScope(0, "OptionScopeField", "kind")
	if got := ds.Columns[0].FilterSource.OptionFilterValue; got != "human" {
		t.Errorf("value = %q, want it kept at human", got)
	}
}

// Clearing the field stops the narrowing outright, so a column can go back to
// offering every row.
func TestSetColumnOptionScope_ClearingFieldStopsNarrowing(t *testing.T) {
	ct, ds := scopeWizard(t)
	ct.setColumnOptionScope(0, "OptionScopeField", "kind")
	ct.setColumnOptionScope(0, "OptionScopeValue", "human")
	ct.setColumnOptionScope(0, "OptionScopeField", "")
	fs := ds.Columns[0].FilterSource
	if fs.OptionFilterField != "" || fs.OptionFilterValue != "" {
		t.Errorf("scope = %q/%q, want both cleared", fs.OptionFilterField, fs.OptionFilterValue)
	}
}
