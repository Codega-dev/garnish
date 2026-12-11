package pages

import (
	"example.com/garnish/app/sourcetrip"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/conformance/pagecheck"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// The inspector shows "Record" only for a node that can host a scope, and
// "Bind field" only for a value sink inside one. Both gates were closed for a
// garnish widget's own file: the project-widget registration (an opaque atom,
// AcceptsChildren=false, so it drops onto other pages as one node) wins over
// the root stand-in when its OWN .glimmer.go is opened, so the root could not
// be a scope — and with no scope, no child could offer "Bind field" either.
func TestRecordInspector_RootOfAGarnishWidgetIsScopeable(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("../cards/column_display_form.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse column_display_form.glimmer.go: %v", err)
	}

	if e := reg.Get(doc.Root.Type); e == nil || e.AcceptsChildren {
		t.Fatalf("precondition changed: %s is no longer an opaque atom; this test guards the case where it is", doc.Root.Type)
	}
	if !canBeRecordScope(doc, reg, &doc.Root) {
		t.Errorf("the document root (%s) must be able to host a record scope — the widget sets the resource, its fields route columns", doc.Root.Type)
	}

	// Once the root is a scope, every field widget under it is inside one.
	setRecordSource(doc, doc.Root.ID, "bugs")
	for _, child := range doc.Root.Children {
		if scope := enclosingRecordScope(doc, child.ID); scope == nil {
			t.Errorf("child %q sees no enclosing scope after the root was bound", child.ID)
		}
	}
}

// A scope container feeds its own properties too: enclosingRecordScope
// matches the node itself when it hosts a scope, not only its
// descendants. This is what lets a record-scoped Accordion bind name →
// its own Title — the scope root is structurally eligible to be a field.
func TestRecordInspector_ScopeRootSeesItself(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("../cards/column_display_form.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse column_display_form.glimmer.go: %v", err)
	}
	setRecordSource(doc, doc.Root.ID, "bugs")
	if scope := enclosingRecordScope(doc, doc.Root.ID); scope == nil {
		t.Fatal("a scope root sees no enclosing scope — it cannot feed its own properties")
	}
	// Descendants still resolve to the same scope (self wins by proximity).
	for _, child := range doc.Root.Children {
		if scope := enclosingRecordScope(doc, child.ID); scope == nil || scope.Target != doc.Root.ID {
			t.Errorf("child %q should resolve to the root scope, got %+v", child.ID, scope)
		}
	}
}

// Every field of the column display form must be bindable — the header
// TextInput, the ComboBoxes, and the number input. Containers are skipped
// rather than required: a container is a record *scope*, not a field, and
// the form groups its fields in them. The walk recurses so a grouped
// field is still held to the rule.
func TestRecordInspector_FormFieldsAreAllValueSinks(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("../cards/column_display_form.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var check func(n *models.NodeJSON)
	check = func(n *models.NodeJSON) {
		for i := range n.Children {
			child := &n.Children[i]
			if e := reg.Get(child.Type); e != nil && e.AcceptsChildren {
				check(child)
				continue
			}
			if child.Type == sourcetrip.OpaqueType {
				// An embedded card (the Editing card) is a whole
				// sub-form with its own change event, not a field.
				continue
			}
			in, ok := valueSinkInput(reg, child.Type)
			if !ok {
				// A collection shows rows from a source rather than
				// sinking a single value, so it takes no "Bind field"
				// entry. The collection predicate is the one the
				// unbound-collection check uses, shared here so the
				// two rules cannot drift apart.
				if collectionWithoutInput(reg, child.Type, child.ID) {
					continue
				}
				t.Errorf("%s (%s) is not a value sink — its \"Bind field\" combo never renders", child.ID, child.Type)
				continue
			}
			if in.Setter == "" {
				t.Errorf("%s (%s) declares an input with no setter", child.ID, child.Type)
			}
		}
	}
	check(&doc.Root)
}

// collectionWithoutInput reports whether nodeType names a widget that shows
// rows from a source (a collection in pagecheck's sense) while declaring no
// value-sink input. It names no widget: the collection predicate lives in
// pagecheck beside the unbound-collection check that uses it, and the probe
// is built from the catalog entry for whatever type the document declares.
func collectionWithoutInput(reg *catalog.Registry, nodeType, nodeID string) bool {
	if _, ok := valueSinkInput(reg, nodeType); ok {
		return false
	}
	e, ok := glimcat.Get(nodeType)
	if !ok || e.New == nil {
		return false
	}
	var probe core.Widget
	func() {
		defer func() { _ = recover() }()
		probe = e.New(nodeID)
	}()
	return probe != nil && pagecheck.IsCollectionView(probe)
}

// A control that is neither a collection nor a value sink must still fail:
// the exemption above is for row-backed collections only, not a blanket
// amnesty for every input-less widget.
func TestRecordInspector_NonCollectionNonSinkStillFails(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	if pagecheck.IsCollectionView(core.NewBaseWidget("probe")) {
		t.Error("a plain widget must not count as a collection")
	}
	if collectionWithoutInput(reg, "DefinitelyNotAWidgetType", "probe") {
		t.Error("a control that is neither a collection nor a value sink must not be excused from the value-sink rule")
	}
}

// A custom garnish widget becomes bindable by declaring its scalar from its own
// file; the synthesised project-widget entry picks the declaration up. Without
// this a custom widget could never be a record field at all.
func TestRecordInspector_CustomWidgetOptsInToBinding(t *testing.T) {
	catalog.DeclareRecordInput("CreateTicket", catalog.BindInput{
		Field: "severity", Type: "string", Setter: "SetSeverity",
	})
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	in, ok := valueSinkInput(reg, "CreateTicket")
	if !ok {
		t.Fatal("a declared record input did not reach the project widget's catalog entry")
	}
	if in.Field != "severity" || in.Setter != "SetSeverity" || in.Type != "string" {
		t.Errorf("declared input = {%s %s %s}, want {severity string SetSeverity}", in.Field, in.Type, in.Setter)
	}

	// And it is usable as a field: a scope binds it to a matching column.
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "CreateTicket", ID: "severity"})
	setRecordSource(doc, "card", "bugs")
	if n := seedRecordFields(doc, reg, "card", []schemaColumn{{Name: "severity", Base: "string"}}); n != 1 {
		t.Errorf("seeded %d bindings for the custom widget, want 1", n)
	}
}
