package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// TestFuncSourceDataset_RoundTripsThroughSave is the regression for the
// configure-data binding evaporating between sessions: the user's
// variants.glimmer.go ended up saved WITHOUT its Tree's function-source
// binding, so every later wizard session opened unbound (and un-draggable).
// A doc carrying a SourceFunc dataset plus wizard-authored Columns must emit
// the binding into the file and survive a goread parse intact.
func TestFuncSourceDataset_RoundTripsThroughSave(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "Tree1", Props: map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{"Field": "Show", "Title": "Show", "CellType": "Checkbox"},
			map[string]interface{}{"Field": "Value", "Title": "Value", "CellType": "TextInput"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:       "Tree1",
		Target:     "Tree1",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
	}}

	src, err := EmitFile(catalog.New(), doc, "widgets", "Variants")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "FieldsSource()") {
		t.Fatalf("emitted file lost the function-source binding:\n%s", got)
	}

	back, err := goread.ParseSource("variants.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(back.Datasets) != 1 || back.Datasets[0].SourceFunc == nil ||
		back.Datasets[0].SourceFunc.Name != "FieldsSource" {
		t.Fatalf("function-source dataset did not survive the round-trip: %+v", back.Datasets)
	}
	n := back.FindByID("Tree1")
	if n == nil {
		t.Fatal("Tree1 lost in the round-trip")
	}
	cols, _ := n.Props["Columns"].([]interface{})
	if len(cols) != 2 {
		t.Fatalf("authored Columns did not survive the round-trip: %+v", n.Props["Columns"])
	}
	first, _ := cols[0].(map[string]interface{})
	if first["Field"] != "Show" || first["CellType"] != "Checkbox" {
		t.Fatalf("column 0 lost Field/CellType: %+v", first)
	}
}

// TestFuncSourcePropertyGrid_RoundTripsThroughSave: a PropertyGrid's function
// source is a PropertySource handed straight to SetSource, with no template and
// no columns. A document carrying that dataset plus an Edited wire must emit
// the binding and the subscription, and goread must parse both back.
func TestFuncSourcePropertyGrid_RoundTripsThroughSave(t *testing.T) {
	doc := models.New()
	if !doc.AddChild("root", models.NodeJSON{Type: "PropertyGrid", ID: "props"}) {
		t.Fatal("add props")
	}
	doc.Datasets = []models.Dataset{{
		Name:       "props",
		Target:     "props",
		SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "PropsSource"},
	}}
	doc.Wires = []models.Wire{{
		SenderID: "props", SenderType: "PropertyGrid", SignalName: "Edited",
		ReceiverID: "inspector", ReceiverType: "Inspector", Method: "OnPropertyEdited",
	}}

	src, err := EmitFile(catalog.New(), doc, "widgets", "Inspector")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{"props.SetSource(", "PropsSource()", "SubscribeEdited("} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	back, err := goread.ParseSource("inspector.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(back.Datasets) != 1 || back.Datasets[0].SourceFunc == nil ||
		back.Datasets[0].SourceFunc.Name != "PropsSource" {
		t.Fatalf("function-source dataset did not survive the round-trip: %+v", back.Datasets)
	}
	if len(back.Wires) != 1 {
		t.Fatalf("wire did not survive the round-trip: %+v", back.Wires)
	}
	w := back.Wires[0]
	if w.SenderID != "props" || w.SignalName != "Edited" || w.Method != "OnPropertyEdited" {
		t.Errorf("wire = %+v, want props.Edited -> Inspector.OnPropertyEdited", w)
	}
}

// TestFuncSourceContainerTemplate_RoundTripsThroughSave: a document whose
// Container lanes has one template child (a Container holding a TextInput
// title and a Button rm), a dataset with SourceFunc plus one ItemBinding and
// one ItemWire; save, re-read, and assert the dataset (SourceFunc,
// ItemBindings, ItemWires) and the template child survive and the emitted
// bindData contains SetSource( followed by the template constructor of title.
func TestFuncSourceContainerTemplate_RoundTripsThroughSave(t *testing.T) {
	doc := models.New()
	if !doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "lanes"}) {
		t.Fatal("add lanes")
	}
	if !doc.AddChild("lanes", models.NodeJSON{
		Type: "Container", ID: "row",
		Children: []models.NodeJSON{
			{Type: "TextInput", ID: "title"},
			{Type: "Button", ID: "rm"},
		},
	}) {
		t.Fatal("add template")
	}
	doc.Datasets = []models.Dataset{{
		Name:         "lanes",
		Target:       "lanes",
		SourceFunc:   &models.FuncSource{Recv: "Variants", Name: "LanesSource"},
		ItemBindings: []models.RecordFieldBinding{{Target: "title", Column: "title", Field: "Text"}},
		ItemWires:    []models.ItemWire{{Sender: "rm", Signal: "Clicked", Method: "RemoveLane", PassKey: true}},
	}}

	src, err := EmitFile(catalog.New(), doc, "widgets", "Variants")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "SetSource(") {
		t.Fatalf("emitted file lost the function-source binding:\n%s", got)
	}
	if !strings.Contains(got, "inputs.NewTextInput(\"title\")") {
		t.Fatalf("emitted file lost the template constructor of title:\n%s", got)
	}

	back, err := goread.ParseSource("variants.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(back.Datasets) != 1 || back.Datasets[0].SourceFunc == nil ||
		back.Datasets[0].SourceFunc.Name != "LanesSource" {
		t.Fatalf("function-source dataset did not survive the round-trip: %+v", back.Datasets)
	}
	if len(back.Datasets[0].ItemBindings) != 1 {
		t.Fatalf("ItemBindings did not survive: %+v", back.Datasets[0].ItemBindings)
	}
	if len(back.Datasets[0].ItemWires) != 1 {
		t.Fatalf("ItemWires did not survive: %+v", back.Datasets[0].ItemWires)
	}
	n := back.FindByID("lanes")
	if n == nil || len(n.Children) == 0 {
		t.Fatal("lanes template child lost in the round-trip")
	}
}
