package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

// A Stepper's CompletedThrough is a whole-number Fields property: it is
// bindable like the string/icon/bool properties, so its row offers int
// columns inside a record scope.
func TestBindableProps_IncludesInt(t *testing.T) {
	if !propBindable("Stepper", "CompletedThrough") {
		t.Fatal("Stepper.CompletedThrough (FieldInt) should be bindable")
	}
}

func intCommitTestDoc() (*models.Document, *models.RecordBinding, []schemaColumn) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "Stepper", ID: "step1"})
	setRecordSource(doc, "card", "tickets")
	scope := enclosingRecordScope(doc, "step1")
	cols := []schemaColumn{
		{Name: "stage", Base: "int"},
		{Name: "name", Base: "text"},
	}
	return doc, scope, cols
}

// Picking an int column binds CompletedThrough, clearing removes the
// binding, and a numeric literal writes the static int prop.
func TestCommitPropertyValue_IntBindsAndTypes(t *testing.T) {
	doc, scope, cols := intCommitTestDoc()
	if scope == nil {
		t.Fatal("no record scope enclosing step1")
	}
	options, _ := propertyBindOptionsFor("int", cols, nil)
	found := false
	for _, o := range options {
		if o == "stage" {
			found = true
		}
		if o == "name" {
			t.Errorf("int bind options offer text column name: %v", options)
		}
	}
	if !found {
		t.Fatalf("int bind options %v do not offer stage", options)
	}

	if !commitPropertyValue(doc, scope, "step1", "CompletedThrough", "stage", cols, nil) {
		t.Fatal("committing an int column should change the document")
	}
	var binding *models.RecordFieldBinding
	for i := range scope.Fields {
		if scope.Fields[i].Target == "step1" && scope.Fields[i].Field == "CompletedThrough" {
			binding = &scope.Fields[i]
		}
	}
	if binding == nil || binding.Column != "stage" {
		t.Fatalf("binding = %+v, want CompletedThrough bound to stage", binding)
	}

	if !commitPropertyValue(doc, scope, "step1", "CompletedThrough", "", cols, nil) {
		t.Fatal("clearing the binding should change the document")
	}
	for _, f := range scope.Fields {
		if f.Target == "step1" && f.Field == "CompletedThrough" {
			t.Fatalf("clearing left binding %+v", f)
		}
	}

	if !commitPropertyValue(doc, scope, "step1", "CompletedThrough", "2", cols, nil) {
		t.Fatal("committing a numeric literal should change the document")
	}
	if got := doc.FindByID("step1").Props["CompletedThrough"]; got != 2 {
		t.Errorf("static CompletedThrough = %v (%T), want int 2", got, got)
	}
	for _, f := range scope.Fields {
		if f.Target == "step1" && f.Field == "CompletedThrough" {
			t.Errorf("numeric literal left binding %+v, want none", f)
		}
	}
}
