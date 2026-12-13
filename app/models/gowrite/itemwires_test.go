package gowrite

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
)

// An item wire on a stamped container emits its subscription inside the
// item-template closure, with the instance's row captured: one wire serves
// every stamped row.
func TestEmitFile_ContainerItemWire(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "cards",
		Children: []models.NodeJSON{{
			Type: "Accordion", ID: "card",
			Children: []models.NodeJSON{
				{Type: "Button", ID: "kill"},
			},
		}},
	})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "pluginRegistrations"},
		ItemWires: []models.ItemWire{
			{Sender: "kill", Signal: "Clicked", Method: "OnKill", PassKey: true},
		},
	}}
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"kill.SubscribeClicked(func() { page.OnKill(string(rowData.Key)) })",
		"var rowData data.Row",
		"innerUpdate :=",
		"return card, func(r data.Row) { rowData = r; innerUpdate(r) }",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
}

// A wire naming a sender outside the template fails the binding with a
// comment, not a broken subscription — Build() must stay compilable.
func TestEmitFile_ContainerItemWireOutsideTemplate(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "cards",
		Children: []models.NodeJSON{{
			Type: "Accordion", ID: "card",
		}},
	})
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "orphan"})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "pluginRegistrations"},
		ItemWires: []models.ItemWire{
			{Sender: "orphan", Signal: "Clicked", Method: "OnKill"},
		},
	}}
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if strings.Contains(got, "orphan.SubscribeClicked") {
		t.Errorf("outside-template sender must not emit a subscription:\n%s", got)
	}
	if !strings.Contains(got, "data binding skipped") {
		t.Errorf("bad wires should skip the binding with a comment:\n%s", got)
	}
}

// TestRoundTrip_FuncsAndItemWires: a dataset carrying a func column, a func
// item binding, and item wires parses back identically and re-emits
// byte-stable — authored behaviour survives saves.
func TestRoundTrip_FuncsAndItemWires(t *testing.T) {
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name: "rtTitle", Args: []string{"string"}, Returns: "string", GoName: "rtTitle",
	})
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "cards",
		Children: []models.NodeJSON{{
			Type: "Accordion", ID: "card",
			Children: []models.NodeJSON{
				{Type: "Button", ID: "kill"},
			},
		}},
	})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{
			{Field: "name"},
			{Func: &models.FuncCall{Func: "rtTitle", Args: []string{"name"}}},
		},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "card", Func: &models.FuncCall{Func: "rtTitle", Args: []string{"name"}}},
		},
		ItemWires: []models.ItemWire{
			{Sender: "kill", Signal: "Clicked", Method: "OnKill", PassKey: true},
		},
	}}
	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(parsed.Datasets))
	}
	want, gotDs := doc.Datasets[0], parsed.Datasets[0]
	if !reflect.DeepEqual(gotDs.Columns, want.Columns) {
		t.Errorf("Columns = %#v, want %#v", gotDs.Columns, want.Columns)
	}
	if !reflect.DeepEqual(gotDs.ItemBindings, want.ItemBindings) {
		t.Errorf("ItemBindings = %#v, want %#v", gotDs.ItemBindings, want.ItemBindings)
	}
	if !reflect.DeepEqual(gotDs.ItemWires, want.ItemWires) {
		t.Errorf("ItemWires = %#v, want %#v", gotDs.ItemWires, want.ItemWires)
	}
	again, err := EmitFile(catalog.New(), parsed, "pages", "Board")
	if err != nil {
		t.Fatalf("re-EmitFile: %v", err)
	}
		if string(again) != string(src) {
		t.Errorf("second emit differs from first:\n--- first ---\n%s\n--- second ---\n%s", src, again)
	}
}

// TestItemWirePassesPayload covers an editable cell whose new value reaches
// the page method through the signal payload.
func TestItemWirePassesPayload(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "cards",
		Children: []models.NodeJSON{{
			Type: "Accordion", ID: "card",
			Children: []models.NodeJSON{
				{Type: "TextInput", ID: "title"},
			},
		}},
	})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "pluginRegistrations"},
		ItemWires: []models.ItemWire{
			{Sender: "title", Signal: "Changed", Method: "SetLaneTitle", PassKey: true, PassPayload: true},
		},
	}}
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	want := `title.SubscribeChanged(func(v0 string) { page.SetLaneTitle(string(rowData.Key), v0) })`
	if !strings.Contains(got, want) {
		t.Errorf("missing %q:\n%s", want, got)
	}
}
