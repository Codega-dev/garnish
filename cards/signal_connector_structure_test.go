package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// structureDoc is a Button with one handler wire carrying a string arg —
// enough surface to add, remove, and re-point args through the connector.
func structureDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "btn"})
	doc.Wires = []models.Wire{{
		SenderID: "btn", SenderType: "Button",
		SignalName: "Clicked",
		ReceiverID: "page", ReceiverType: "Page", Method: "ShowToast",
		Args: []models.Arg{{Type: "string", Value: "hi"}},
	}}
	return doc
}

func structureConnector(t *testing.T, doc *models.Document, fired *int) *SignalConnector {
	t.Helper()
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetPageHandlers([]catalog.MethodEntry{{Name: "ShowToast", ParamTypes: []string{"string"}}})
	sc.OnStructureChanged = func() { *fired++ }
	sc.SetSource("btn", "Button")
	if *fired != 0 {
		t.Fatalf("programmatic Configure-time refreshes must not fire the hook, got %d", *fired)
	}
	return sc
}

// Adding a handler rebuilds the tree: the host must re-measure or the new
// rows paint blank.
func TestStructureChanged_FiresOnAdd(t *testing.T) {
	doc := structureDoc()
	doc.Wires = nil
	fired := 0
	sc := structureConnector(t, doc, &fired)
	sc.addWire(models.Wire{
		SenderID: "btn", SenderType: "Button", SignalName: "Clicked",
		ReceiverID: "page", ReceiverType: "Page", Method: "ShowToast",
		Args: []models.Arg{{Type: "string", Value: "hi"}},
	})
	if fired != 1 {
		t.Fatalf("add fired %d times, want 1", fired)
	}
	if len(doc.Wires) != 1 {
		t.Fatalf("wire not appended: %+v", doc.Wires)
	}
}

// Removing a handler rebuilds the tree too.
func TestStructureChanged_FiresOnDelete(t *testing.T) {
	doc := structureDoc()
	fired := 0
	sc := structureConnector(t, doc, &fired)
	sec := findHeading(sc, "Clicked")
	if sec == nil || len(sec.kids) == 0 {
		t.Fatal("setup: no handler row to delete")
	}
	sc.OnConnectionsAction(inputs.PropertyActionEvent{Key: sec.kids[0].Key, Action: "delete"})
	if fired != 1 {
		t.Fatalf("delete fired %d times, want 1", fired)
	}
	if len(doc.Wires) != 0 {
		t.Fatalf("wire not removed: %+v", doc.Wires)
	}
}

// Switching an arg slot between a signal source and a constant swaps that
// row's editors — a rebuild the host must re-measure for.
func TestStructureChanged_FiresOnArgSwitch(t *testing.T) {
	doc := structureDoc()
	fired := 0
	sc := structureConnector(t, doc, &fired)
	sources := []argSource{{label: "arg0", arg: models.Arg{Type: "string", FromSignal: true}}}
	sc.switchArgSource("btn", "Clicked", "page", "ShowToast", "", 0, "string", sources, 0)
	if fired != 1 {
		t.Fatalf("switch fired %d times, want 1", fired)
	}
	if !doc.Wires[0].Args[0].FromSignal {
		t.Errorf("slot should be signal-bound after switch, got %+v", doc.Wires[0].Args[0])
	}
	sc.switchArgSource("btn", "Clicked", "page", "ShowToast", "", 0, "string", sources, -1)
	if fired != 2 {
		t.Fatalf("Other-path switch fired %d times total, want 2", fired)
	}
	if doc.Wires[0].Args[0].FromSignal {
		t.Errorf("slot should be constant after Other, got %+v", doc.Wires[0].Args[0])
	}
}

// Keystroke arg edits (setArg) and programmatic refreshes rebuild nothing,
// so they must stay silent — a re-measure there would steal typing focus or
// cycle the dialog for no reason.
func TestStructureChanged_SilentOnKeystrokeAndProgrammatic(t *testing.T) {
	doc := structureDoc()
	fired := 0
	sc := structureConnector(t, doc, &fired)
	sc.setArg("btn", "Clicked", "page", "ShowToast", "", 0, models.Arg{Value: "typed"})
	sc.Refresh()
	sc.SetSignalFilter(nil)
	sc.SetPageHandlers([]catalog.MethodEntry{{Name: "ShowToast", ParamTypes: []string{"string"}}})
	sc.UpdateDocument(doc)
	if fired != 0 {
		t.Fatalf("non-structural paths fired %d times, want 0", fired)
	}
	if doc.Wires[0].Args[0].Value != "typed" {
		t.Errorf("keystroke edit should still land, got %+v", doc.Wires[0].Args[0])
	}
}
