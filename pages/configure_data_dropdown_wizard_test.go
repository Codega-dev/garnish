package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// bugsSchemaMeta mirrors what /schema/describe reports for the bugs ticket kind
// (post ticket-kind expansion): stateId is an FK to workflowStates, severity is
// an enum, the rest are plain.
func bugsSchemaMeta() []schemaColumn {
	return []schemaColumn{
		{Name: "title", Base: "text"},
		{Name: "stateId", Base: "uuid", IsFK: true, FKTable: "workflowStates"},
		{Name: "severity", Base: "enum", EnumValues: []string{"low", "medium", "high", "critical"}},
		{Name: "createdAt", Base: "timestamptz"},
	}
}

func bugsBindingContext(doc *models.Document, committed *int) bindingContext {
	cx := testBindingContext(doc, "grid", bindRows, committed)
	cx.columnsFor = func(string) []string { return []string{"title", "stateId", "severity", "createdAt"} }
	cx.columnsMeta = func(string) []schemaColumn { return bugsSchemaMeta() }
	return cx
}

func bugsDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "grid"})
	doc.Datasets = []models.Dataset{{Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "bugs"}}}
	return doc
}

func stateColIndex(t *testing.T, ds *models.Dataset) int {
	t.Helper()
	for i, c := range ds.Columns {
		if c.Field == "stateId" {
			return i
		}
	}
	t.Fatalf("stateId column absent; columns=%+v", ds.Columns)
	return -1
}

// TestWizardAddColumn_SeedsFilterSource is the integration regression for the
// "the state column won't turn into a dropdown" report: including a field
// through the wizard must seed its FilterSource from the schema, exactly as the
// canvas kebab does. Without it the column is plain text, so its in-cell
// dropdown (and filter funnel) never light up. The prior TestColumnDropdownKind
// pre-set FilterSource by hand, so it passed while this whole path was broken —
// this test exercises the include itself, through both of its gestures.
func TestWizardAddColumn_SeedsFilterSource(t *testing.T) {
	for _, tc := range []struct {
		name string
		add  func(ct *ConfigureData)
	}{
		{"tick", func(ct *ConfigureData) { ct.toggleField("stateId", true) }},
		{"row double-click", func(ct *ConfigureData) {
			ct.toggleField("stateId", !ct.fieldIncluded("stateId"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := bugsDoc()
			committed := 0
			ct := NewConfigureData()
			ct.Configure("grid", bugsBindingContext(doc, &committed))

			tc.add(ct)

			ds := datasetForTarget(doc, "grid")
			col := stateColIndex(t, ds)
			fs := ds.Columns[col].FilterSource
			if fs == nil {
				t.Fatal("state column has no FilterSource after wizard add — dropdown can never appear")
			}
			if fs.Kind != "relation" || fs.Table != "workflowStates" {
				t.Errorf("state FilterSource = %+v, want relation→workflowStates", fs)
			}
			if got := columnDropdownKind(ds, col); got != "transitions" {
				t.Errorf("columnDropdownKind = %q, want transitions", got)
			}
			if types := ct.cellTypesForColumn(ds, col); !contains(types, dropdownCellType) {
				t.Errorf("Dropdown cell type not offered for the state column: %v", types)
			}
		})
	}
}

// TestWizardAddColumn_EnumAndPlain rounds out the classifier over a wizard add:
// an enum column offers the full-value "options" dropdown, a plain text column
// offers none.
func TestWizardAddColumn_EnumAndPlain(t *testing.T) {
	doc := bugsDoc()
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", bugsBindingContext(doc, &committed))

	ct.toggleField("severity", true)
	ct.toggleField("title", true)
	ds := datasetForTarget(doc, "grid")

	sev, title := -1, -1
	for i, c := range ds.Columns {
		switch c.Field {
		case "severity":
			sev = i
		case "title":
			title = i
		}
	}
	if sev < 0 || title < 0 {
		t.Fatalf("columns not added: %+v", ds.Columns)
	}
	if got := columnDropdownKind(ds, sev); got != "options" {
		t.Errorf("severity dropdown kind = %q, want options", got)
	}
	if got := columnDropdownKind(ds, title); got != "" {
		t.Errorf("plain title dropdown kind = %q, want empty", got)
	}
}
