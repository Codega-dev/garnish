package models_test

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// boundDoc is a master-detail page: a Table drives a record scope whose two
// fields show columns of the selected row, plus a Dataset feeding the table.
// Every reference kind a widget id can appear in is present exactly once, so a
// test that renames or deletes one widget can assert on all of them.
func boundDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tickets-table"})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "Label", ID: "title-label"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "TextInput", ID: "owner-input"})
	doc.AddChild("root", models.NodeJSON{Type: "TextInput", ID: "search-box"})
	doc.Datasets = []models.Dataset{{
		Name:   "tickets",
		Op:     ops.TableQuery{Field: "tickets"},
		Target: "tickets-table",
		Filter: map[string]models.Ref{"title": models.RefWidget("search-box", "text")},
	}}
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefWidget("tickets-table", "selectedRow"),
		Fields: []models.RecordFieldBinding{
			{Target: "title-label", Column: "title"},
			{Target: "owner-input", Column: "owner"},
		},
	}}
	return doc
}

func recordBindingFor(doc *models.Document, target string) *models.RecordBinding {
	for i := range doc.RecordBindings {
		if doc.RecordBindings[i].Target == target {
			return &doc.RecordBindings[i]
		}
	}
	return nil
}

// Deleting one bound field must take its binding with it. A field binding
// naming a widget that no longer exists is emitted into the page's bindRecords
// as a setter call on an undeclared variable — the generated file stops
// compiling, and the user's only clue is a build error in generated code.
func TestPruneRefs_DropsFieldBindingForDeletedField(t *testing.T) {
	doc := boundDoc()
	doc.RemoveByID("owner-input")
	doc.PruneRefs(map[string]bool{"owner-input": true})

	rb := recordBindingFor(doc, "detail-card")
	if rb == nil {
		t.Fatal("the scope binding was dropped; only the deleted field's binding should go")
	}
	for _, f := range rb.Fields {
		if f.Target == "owner-input" {
			t.Errorf("field binding for the deleted widget survived: %+v", rb.Fields)
		}
	}
	if len(rb.Fields) != 1 || rb.Fields[0].Target != "title-label" {
		t.Errorf("the surviving field binding changed: %+v", rb.Fields)
	}
}

// Deleting the scope container drops the whole binding — including the field
// bindings underneath it, which are meaningless without their scope.
func TestPruneRefs_DropsRecordBindingForDeletedScope(t *testing.T) {
	doc := boundDoc()
	deleted := models.SubtreeIDs(doc.FindByID("detail-card"))
	doc.RemoveByID("detail-card")
	doc.PruneRefs(deleted)

	if rb := recordBindingFor(doc, "detail-card"); rb != nil {
		t.Errorf("record binding survived its deleted scope container: %+v", *rb)
	}
}

// Deleting the master whose selection keys the record leaves the scope and its
// fields intact — the user still has a form, it just has nothing driving it —
// but the dangling widget reference must go, the same way a Dataset filter
// operand pointing at a deleted widget is dropped.
func TestPruneRefs_ClearsRecordKeyForDeletedMaster(t *testing.T) {
	doc := boundDoc()
	doc.RemoveByID("tickets-table")
	doc.PruneRefs(map[string]bool{"tickets-table": true})

	rb := recordBindingFor(doc, "detail-card")
	if rb == nil {
		t.Fatal("deleting the master must not delete the detail form")
	}
	if rb.Key.Kind == models.RefKindWidget && rb.Key.Source == "tickets-table" {
		t.Errorf("record key still points at the deleted master: %+v", rb.Key)
	}
	if len(rb.Fields) != 2 {
		t.Errorf("field bindings should be untouched, got %+v", rb.Fields)
	}
}

// Renaming a widget must carry every reference to it. The designer renames from
// the inspector's ID field, so this is a two-keystroke path to a page whose
// bindings all point at a widget id that no longer exists.
func TestRenameRefs_CarriesRecordAndDatasetReferences(t *testing.T) {
	doc := boundDoc()
	doc.RenameRefs("owner-input", "assignee")
	doc.RenameRefs("detail-card", "detail-panel")
	doc.RenameRefs("tickets-table", "ticket-list")
	doc.RenameRefs("search-box", "search-field")

	rb := recordBindingFor(doc, "detail-panel")
	if rb == nil {
		t.Fatalf("record binding lost its scope on rename; bindings = %+v", doc.RecordBindings)
	}
	if rb.Key.Source != "ticket-list" {
		t.Errorf("record key = %q, want the renamed master %q", rb.Key.Source, "ticket-list")
	}
	found := false
	for _, f := range rb.Fields {
		if f.Target == "owner-input" {
			t.Errorf("field binding kept the old id: %+v", rb.Fields)
		}
		if f.Target == "assignee" && f.Column == "owner" {
			found = true
		}
	}
	if !found {
		t.Errorf("renamed field binding missing; fields = %+v", rb.Fields)
	}

	if doc.Datasets[0].Target != "ticket-list" {
		t.Errorf("dataset target = %q, want %q", doc.Datasets[0].Target, "ticket-list")
	}
	if ref := doc.Datasets[0].Filter["title"]; ref.Source != "search-field" {
		t.Errorf("dataset filter operand = %q, want %q", ref.Source, "search-field")
	}
}

// A rename must not rewrite a reference that merely shares the name with a
// context key or a constant — only widget references name widgets.
func TestRenameRefs_LeavesConstantAndContextRefsAlone(t *testing.T) {
	doc := boundDoc()
	doc.Datasets[0].Filter["state"] = models.Ref{Kind: models.RefKindConstant, Source: "search-box"}
	doc.Datasets[0].Filter["owner"] = models.Ref{Kind: models.RefKindContext, Source: "search-box"}

	doc.RenameRefs("search-box", "search-field")

	if got := doc.Datasets[0].Filter["state"].Source; got != "search-box" {
		t.Errorf("constant operand was rewritten to %q — a constant is a value, not a widget id", got)
	}
	if got := doc.Datasets[0].Filter["owner"].Source; got != "search-box" {
		t.Errorf("context operand was rewritten to %q — a context key is not a widget id", got)
	}
	if got := doc.Datasets[0].Filter["title"].Source; got != "search-field" {
		t.Errorf("widget operand = %q, want it renamed", got)
	}
}
