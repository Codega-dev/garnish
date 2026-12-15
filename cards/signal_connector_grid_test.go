package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/popup"
)

// TestConnector_GridRowsFollowWires pins the Connect panel's grid against its
// wires: a heading counting the handlers, a row per handler with its delete
// action and typed slot editors, constant edits writing through without a
// rebuild, the add row opening the picker card in a popover, and the rows
// following the wires as they grow, shrink and clear.
func TestConnector_GridRowsFollowWires(t *testing.T) {
	// The picker popover needs popup and overlay layers.
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prev) })
	d := dispatch.ActiveDispatcher()
	d.AttachPopupLayer(popup.NewLayer())
	d.AttachOverlayLayer(overlay.NewLayer())

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "btn"})
	recv := doc.Root.ID
	wire := func(method string, args ...models.Arg) models.Wire {
		return models.Wire{
			SenderID: "btn", SenderType: "Button", SignalName: "Clicked",
			ReceiverID: recv, ReceiverType: doc.Root.Type, Method: method, Args: args,
		}
	}
	doc.Wires = []models.Wire{
		wire("HandleClick"),
		wire("SetErrorCount", models.Arg{Type: "int", Value: 0}),
		wire("SetColor", models.Arg{Type: "color.RGBA", Value: "#ff0000ff"}),
	}
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "HandleClick"},
		{Name: "SetErrorCount", ParamTypes: []string{"int"}},
		{Name: "SetColor", ParamTypes: []string{"color.RGBA"}},
		{Name: "HandleSave"},
	})
	sc.SetSource("btn", "Button")
	var added, removed, edited, structure int
	sc.OnWireAdded = func(models.Wire) { added++ }
	sc.OnWireRemoved = func([]models.Wire) { removed++ }
	sc.OnWireEdited = func([]models.Wire) { edited++ }
	sc.OnStructureChanged = func() { structure++ }
	layoutConnector(sc)

	cell := func(key data.Key, part string) core.Widget {
		return findCell(sc, "Connections-"+string(key)+"-"+part)
	}

	// Several: three handlers (HandleClick(), SetErrorCount(int) and
	// SetColor(color.RGBA)); HandleSave() is left unwired under the Clicked heading.
	sec := findHeading(sc, "Clicked")
	if sec == nil {
		t.Fatal("Clicked heading missing")
	}
	if sec.row.Note != "3 handlers" {
		t.Errorf("heading note = %q, want 3 handlers", sec.row.Note)
	}
	sig := sec.row.Key
	hClick := sig + "/h:" + data.Key(recv) + ".HandleClick"
	hCount := sig + "/h:" + data.Key(recv) + ".SetErrorCount"
	hColor := sig + "/h:" + data.Key(recv) + ".SetColor"
	addKey := sig + "/add"
	for _, k := range []data.Key{hClick, hCount, hColor} {
		if _, ok := sc.wireByKey[k]; !ok {
			t.Fatalf("no handler row %s; rows %+v", k, sec.kids)
		}
		if cell(k, "name") == nil {
			t.Errorf("grid shows no name cell for %s", k)
		}
		if cell(k, "act-delete") == nil {
			t.Errorf("grid shows no delete action for %s", k)
		}
	}
	if _, ok := cell(hCount+"/a0/v", "val").(*inputs.TextInput); !ok {
		t.Errorf("int slot cell = %T, want *inputs.TextInput", cell(hCount+"/a0/v", "val"))
	}
	if _, ok := cell(hColor+"/a0/v", "val").(*inputs.ColorField); !ok {
		t.Errorf("colour slot cell = %T, want *inputs.ColorField", cell(hColor+"/a0/v", "val"))
	}

	// A constant edit writes through without a rebuild.
	sc.OnConnectionsEdited(inputs.PropertyEdited{Key: hCount + "/a0/v", Field: "value", Value: 7})
	if got := doc.Wires[1].Args[0].Value; got != 7 {
		t.Errorf("int arg = %v, want 7", got)
	}
	if edited != 1 || structure != 0 {
		t.Errorf("int edit fired OnWireEdited %d, OnStructureChanged %d; want 1, 0", edited, structure)
	}

	// The add row opens the picker card over the one unwired handler.
	anchor := cell(addKey, "val")
	if anchor == nil {
		anchor = sc.grid()
	}
	sc.OnConnectionsActivated(inputs.PropertyActivated{Key: addKey, Anchor: anchor})
	if sc.pickerPop == nil {
		t.Fatal("add command opened no popover")
	}
	card, ok := sc.pickerPop.Content().(*HandlerPickerCard)
	if !ok {
		t.Fatalf("popover content = %T, want *HandlerPickerCard", sc.pickerPop.Content())
	}
	if opts := card.combo.Options(); len(opts) != 1 || opts[0] != "HandleSave()" {
		t.Fatalf("picker options = %v, want exactly HandleSave()", opts)
	}
	card.OnPicked(inputs.ComboChangeEvent{Index: 0, Value: "HandleSave()"})
	if len(doc.Wires) != 4 || doc.Wires[3].Method != "HandleSave" {
		t.Fatalf("pick did not add the HandleSave wire: %+v", doc.Wires)
	}
	if added != 1 || structure != 1 {
		t.Errorf("pick fired OnWireAdded %d, OnStructureChanged %d; want 1, 1", added, structure)
	}
	sec = findHeading(sc, "Clicked")
	last := sec.kids[len(sec.kids)-1]
	if last.Key != addKey || last.Kind != inputs.PropertyNote || !last.Muted || last.Note != "No other handler fits" {
		t.Errorf("add row after the last pick = %+v, want the muted no-fit note", last)
	}

	// Fewer: deleting two handlers leaves two handler rows and their cells.
	sc.OnConnectionsAction(inputs.PropertyActionEvent{Key: hCount, Action: "delete"})
	sc.OnConnectionsAction(inputs.PropertyActionEvent{Key: hColor, Action: "delete"})
	layoutConnector(sc)
	if removed != 2 {
		t.Errorf("deletes fired OnWireRemoved %d times, want 2", removed)
	}
	sec = findHeading(sc, "Clicked")
	hSave := sig + "/h:" + data.Key(recv) + ".HandleSave"
	if len(sec.kids) != 3 || sec.kids[0].Key != hClick || sec.kids[1].Key != hSave {
		t.Fatalf("rows after deletes = %+v, want HandleClick, HandleSave, add", sec.kids)
	}
	for _, k := range []data.Key{hClick, hSave} {
		if cell(k, "name") == nil {
			t.Errorf("grid lost the name cell of %s", k)
		}
	}
	for _, k := range []data.Key{hCount, hColor} {
		if cell(k, "name") != nil {
			t.Errorf("deleted handler %s still has a cell", k)
		}
	}

	// None: clearing the source leaves no rows and no cells.
	sc.SetSource("", "")
	layoutConnector(sc)
	if rows := connRows(sc, ""); len(rows) != 0 {
		t.Fatalf("cleared connector still pages rows: %+v", rows)
	}
	if cell(sig, "name") != nil || cell(hClick, "name") != nil {
		t.Error("cleared connector still shows cells")
	}
}
