package datasetio

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

func wireTestReg() (*catalog.Registry, func(string) string) {
	reg := catalog.New()
	types := map[string]string{"kill": "Button", "title": "Label"}
	return reg, func(id string) string { return types[id] }
}

func TestValidateItemWires(t *testing.T) {
	reg, nodeType := wireTestReg()
	inTemplate := func(id string) bool { return id == "kill" || id == "title" }
	ok := models.Dataset{ItemWires: []models.ItemWire{
		{Sender: "kill", Signal: "Clicked", Method: "OnKill", PassKey: true},
	}}
	if err := ValidateItemWires(ok, reg, nodeType, inTemplate); err != nil {
		t.Errorf("valid wires rejected: %v", err)
	}
	if err := ValidateItemWires(models.Dataset{}, reg, nodeType, inTemplate); err != nil {
		t.Errorf("wireless dataset rejected: %v", err)
	}
	for _, tc := range []struct {
		name string
		wire models.ItemWire
		nt   func(string) string
		it   func(string) bool
	}{
		{"no sender", models.ItemWire{Signal: "Clicked", Method: "M"}, nodeType, inTemplate},
		{"outside template", models.ItemWire{Sender: "elsewhere", Signal: "Clicked", Method: "M"}, nodeType, func(id string) bool { return true }},
		{"unknown type", models.ItemWire{Sender: "ghost", Signal: "Clicked", Method: "M"}, func(id string) string { return "Nope" }, func(id string) bool { return true }},
		{"no signal", models.ItemWire{Sender: "kill", Method: "M"}, nodeType, inTemplate},
		{"unknown signal", models.ItemWire{Sender: "kill", Signal: "Exploded", Method: "M"}, nodeType, inTemplate},
		{"no method", models.ItemWire{Sender: "kill", Signal: "Clicked"}, nodeType, inTemplate},
		{"empty arg", models.ItemWire{Sender: "kill", Signal: "Clicked", Method: "M", Args: []string{""}}, nodeType, inTemplate},
		{"payload on a payload-less signal", models.ItemWire{Sender: "kill", Signal: "Clicked", Method: "M", PassPayload: true}, nodeType, inTemplate},
	} {
		ds := models.Dataset{ItemWires: []models.ItemWire{tc.wire}}
		if err := ValidateItemWires(ds, reg, tc.nt, tc.it); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
}

// The template closure wraps the updater with row capture when wires exist:
// handlers read rowData while content refreshes through the inner updater.
func TestEmitBindData_ContainerItemWiresWrapUpdater(t *testing.T) {
	types := map[string]string{"cards": "Container", "title": "Label", "kill": "Button"}
	bc := containerContextWithTemplate(types)
	bc.EmitItemWires = func(ds models.Dataset) (string, error) {
		return "\t\tkill.SubscribeClicked(func() { p.OnKill(string(rowData.Key)) })\n", nil
	}
	datasets := []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "pluginRegistrations"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "title", Column: "name", Field: "Text"},
		},
		ItemWires: []models.ItemWire{
			{Sender: "kill", Signal: "Clicked", Method: "OnKill", PassKey: true},
		},
	}}
	got, err := EmitBindData(datasets, bc)
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		"var rowData data.Row",
		"kill.SubscribeClicked(func() { p.OnKill(string(rowData.Key)) })",
		"innerUpdate :=",
		"return acc, func(r data.Row) { rowData = r; innerUpdate(r) }",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", got, got)
		}
	}
}

// TestItemWirePassPayloadRoundTrips pins parse/emit parity for PassPayload.
func TestItemWirePassPayloadRoundTrips(t *testing.T) {
	want := models.Dataset{
		Name:   "cards",
		Target: "cards",
		ItemWires: []models.ItemWire{
			{Sender: "kill", Signal: "Clicked", Method: "M", PassKey: true, PassPayload: true},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].ItemWires, want.ItemWires) {
		t.Errorf("ItemWires = %#v, want %#v", got[0].ItemWires, want.ItemWires)
	}
}

// Without wires (nil callback) the closure keeps its unwrapped shape.
func TestEmitBindData_ContainerNoWiresUnwrapped(t *testing.T) {
	types := map[string]string{"cards": "Container", "title": "Label"}
	datasets := []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "pluginRegistrations"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "title", Column: "name", Field: "Text"},
		},
	}}
	got, err := EmitBindData(datasets, containerContextWithTemplate(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if strings.Contains(got, "rowData") {
		t.Errorf("wireless closure should not capture rows:\n%s", got)
	}
}
