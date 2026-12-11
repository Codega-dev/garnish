package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
)

var stateColumns = []schemaColumn{
	{Name: "id", Base: "uuid"},
	{Name: "name", Base: "text"},
	{Name: "kind", Base: "text"},
}

func stateColumnsFor(table string) []schemaColumn {
	if table == "workflowStates" {
		return stateColumns
	}
	return nil
}

// scopedAccordion builds a doc with a record scope on the Accordion itself —
// the forcing scenario: Record on the Accordion, name → its Title.
func scopedAccordion(t *testing.T) (*models.Document, *models.NodeJSON, *models.RecordBinding) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "scope"})
	doc.AddChild("scope", models.NodeJSON{Type: "Accordion", ID: "acc1"})
	setRecordSource(doc, "acc1", "workflowStates")
	node := doc.FindByID("acc1")
	scope := enclosingRecordScope(doc, "acc1")
	if scope == nil {
		t.Fatal("scope-root Accordion sees no enclosing scope")
	}
	return doc, node, scope
}

// TestPropertyBindOptions_PerPropertyCells: an Accordion in scope offers the
// scope columns for its bindable properties' tree cells (Title + IconName —
// two bindable props); a stored binding reads back through fieldBindingFor,
// which is what seeds the cell's value.
func TestPropertyBindOptions_PerPropertyCells(t *testing.T) {
	doc, node, scope := scopedAccordion(t)
	if !propBindable(node.Type, "Title") || !propBindable(node.Type, "IconName") {
		t.Fatalf("Accordion bindables = %v, want Title + IconName", bindableProps(node.Type))
	}
	options, _ := propertyBindOptions(stateColumnsFor("workflowStates"), stateColumnsFor)
	for _, want := range []string{"name", "kind"} {
		if indexOfString(options, want) < 0 {
			t.Errorf("property options = %v, want column %q", options, want)
		}
	}
	// A stored binding reads back — the cell seeds its value from this.
	setFieldBindingFor(doc, "acc1", "acc1", "Title", "name")
	col, _, ok := fieldBindingFor(scope, "acc1", "Title", primaryProperty(node.Type))
	if !ok || col != "name" {
		t.Errorf("bound Title reads back %q, %v; want name, true", col, ok)
	}
	if _, _, ok := fieldBindingFor(scope, "acc1", "IconName", primaryProperty(node.Type)); ok {
		t.Error("unbound Icon must read back unbound (blank cell)")
	}
}

// TestPropertyBindSections_HidesPrimaryCombo: a type with bindable
// properties binds per property from the Fields tree INSTEAD of the
// widget-level Bind field combo — one widget never offers two paths to the
// same slot.
func TestPropertyBindSections_HidesPrimaryCombo(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, node, scope := scopedAccordion(t)
	if sec := buildFieldBindSection(doc, node, reg, scope, stateColumnsFor("workflowStates"), stateColumnsFor, func() {}); sec != nil {
		t.Error("Bind field combo must yield to per-property tree cells on Accordion")
	}
}

// TestCheckboxBindableProps_SkipsOptionList: a Checkbox's Options is an
// option list, not a scalar a column can feed — so it must not count as a
// bindable property. Otherwise the widget-level "Bind field" combo yields
// to per-property cells that can never feed its Checked bool, and the bool
// has no bind path in the inspector at all.
func TestCheckboxBindableProps_SkipsOptionList(t *testing.T) {
	for _, p := range bindableProps("Checkbox") {
		if p.Name == "Options" {
			t.Errorf("bindableProps(Checkbox) must skip the Options list (got %v)", bindableProps("Checkbox"))
		}
	}
	if propBindable("Checkbox", "Options") {
		t.Error("propBindable(Checkbox, Options) = true, want false (list, not a scalar)")
	}
}

// TestCheckboxBindField_OffersBoolColumn: a Checkbox inside a record scope
// binds its Checked bool per property (Plans 8/9 ConfigureBinding shell:
// free-solo bind cells in the Fields tree replaced the widget-level Bind
// field combo, which now yields whenever bindable properties exist). The
// Checked cell offers bool columns only, and a stored bool binding reads
// back through the primary property.
func TestCheckboxBindField_OffersBoolColumn(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "Checkbox", ID: "archived"})
	setRecordSource(doc, "detail-card", "tickets")
	scope := recordForTarget(doc, "detail-card")
	node := doc.FindByID("archived")
	// The widget-level Bind combo yields to per-property cells now.
	if sec := buildFieldBindSection(doc, node, reg, scope, pickerColumnsFor("tickets"), pickerColumnsFor, func() {}); sec != nil {
		t.Fatal("Bind field combo must yield to per-property cells on Checkbox (Checked owns the bool)")
	}
	if !propBindable("Checkbox", "Checked") {
		t.Fatal("Checkbox.Checked must be bindable (the bool record sink)")
	}
	options, _ := propertyBindOptionsFor("bool", pickerColumnsFor("tickets"), pickerColumnsFor)
	if indexOfString(options, "archived") < 0 {
		t.Errorf("bool options = %v, want bool column archived", options)
	}
	if indexOfString(options, "title") >= 0 {
		t.Errorf("bool options = %v, must not offer text column title to a bool sink", options)
	}
	// A stored bool binding commits through the per-property route and reads
	// back through the primary property.
	if !commitPropertyValue(doc, scope, "archived", "Checked", "archived", pickerColumnsFor("tickets"), pickerColumnsFor) {
		t.Fatal("committing Checked=archived should change the document")
	}
	col, _, ok := fieldBindingFor(scope, "archived", primaryProperty(node.Type), primaryProperty(node.Type))
	if !ok || col != "archived" {
		t.Errorf("bound Checked reads back %q, %v; want archived, true", col, ok)
	}
}

// TestPropertyBindSections_NothingWithoutProps: types without bindable
// properties, and nodes outside any scope, author nothing — no dead
// controls. The tree cells consult the same gates (options empty without
// a scope, propBindable false for plain types).
func TestPropertyBindSections_NothingWithoutProps(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "scope"})
	doc.AddChild("scope", models.NodeJSON{Type: "Accordion", ID: "acc1"})
	if commitPropertyValue(doc, nil, "acc1", "Title", "name", stateColumnsFor("workflowStates"), stateColumnsFor) {
		t.Error("no scope must mean no commit")
	}
	setRecordSource(doc, "scope", "workflowStates")
	scope := enclosingRecordScope(doc, "acc1")
	container := doc.FindByID("scope")
	if propBindable(container.Type, "Title") {
		t.Error("Container has no bindable properties")
	}
	if commitPropertyValue(doc, scope, "scope", "Title", "name", stateColumnsFor("workflowStates"), stateColumnsFor) {
		t.Error("commit must refuse a property its type cannot bind")
	}
	// With no columns only zero-arg ƒ functions survive (columns come from
	// the schema; the function registry is process-global, so other tests
	// may have seeded it) — never a column option with nothing behind it.
	options, _ := propertyBindOptions(nil, nil)
	for _, o := range options {
		if !strings.HasPrefix(o, "ƒ ") {
			t.Errorf("column option %q offered with no schema behind it", o)
		}
	}
}
