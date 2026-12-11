package models

import "testing"

// TestNew_HasRootContainer covers the New() constructor: a fresh
// Document should be at CurrentVersion and have a Vertical-layout root
// Container so dropped widgets stack the way the canvas arranges them.
//
// The encode/decode round-trip and Save/Load tests that used to live
// here moved to internal/project/garnishemit/garnishemit_test.go after
// JSON persistence was retired.
func TestNew_HasRootContainer(t *testing.T) {
	d := New()
	if d.Version != CurrentVersion {
		t.Fatalf("expected Version=%d, got %d", CurrentVersion, d.Version)
	}
	if d.Root.Type != "Container" {
		t.Fatalf("expected root type Container, got %q", d.Root.Type)
	}
	if d.Root.ID != "root" {
		t.Fatalf("expected root ID root, got %q", d.Root.ID)
	}
}

// TestDocument_PruneRefs covers reference pruning after a widget delete: wires
// whose sender or receiver was deleted are dropped, a dataset bound to a
// deleted Target is dropped wholesale, and a surviving dataset's filter
// operands that named a deleted widget are stripped (constants survive).
func TestDocument_PruneRefs(t *testing.T) {
	d := New()
	d.Wires = []Wire{
		{SenderID: "btn", SignalName: "Clicked", ReceiverID: "page", Method: "add"},             // btn deleted → drop
		{SenderID: "tree", SignalName: "DeleteError", ReceiverID: "alert", Method: "ShowError"}, // alert deleted → drop
		{SenderID: "tree", SignalName: "X", ReceiverID: "page", Method: "y"},                    // clean → keep
	}
	d.Datasets = []Dataset{
		{
			Name:   "treeData",
			Target: "tree",
			Filter: map[string]Ref{
				"name": {Kind: RefKindWidget, Source: "nameIn", Field: "value"}, // deleted → strip
				"kind": {Kind: RefKindConstant, Source: "person"},               // constant → keep
			},
		},
		{Name: "badgeData", Target: "badge"}, // Target deleted → drop the whole dataset
	}

	d.PruneRefs(map[string]bool{"btn": true, "alert": true, "nameIn": true, "badge": true})

	if len(d.Wires) != 1 || d.Wires[0].SenderID != "tree" || d.Wires[0].ReceiverID != "page" {
		t.Fatalf("wires: want only the clean tree→page wire, got %+v", d.Wires)
	}
	if len(d.Datasets) != 1 || d.Datasets[0].Name != "treeData" {
		t.Fatalf("datasets: want only treeData kept, got %+v", d.Datasets)
	}
	f := d.Datasets[0].Filter
	if _, ok := f["name"]; ok {
		t.Errorf("filter operand naming the deleted widget should be stripped")
	}
	if _, ok := f["kind"]; !ok {
		t.Errorf("constant filter operand should survive")
	}
}

// TestDocument_PruneItemWires: deleting a template widget drops the item
// wires (and bindings) naming it, leaving the rest of the dataset intact.
func TestDocument_PruneItemWires(t *testing.T) {
	d := New()
	d.Datasets = []Dataset{{
		Name:   "cards",
		Target: "cards",
		ItemBindings: []RecordFieldBinding{
			{Target: "title", Column: "name"},
			{Target: "gone", Func: &FuncCall{Func: "f", Args: []string{"name"}}},
		},
		ItemWires: []ItemWire{
			{Sender: "kill", Signal: "Clicked", Method: "OnKill", PassKey: true},
			{Sender: "gone", Signal: "Clicked", Method: "OnDrop"},
		},
	}}

	d.PruneRefs(map[string]bool{"gone": true})

	if len(d.Datasets) != 1 {
		t.Fatalf("datasets: want cards kept, got %+v", d.Datasets)
	}
	ds := d.Datasets[0]
	if len(ds.ItemBindings) != 1 || ds.ItemBindings[0].Target != "title" {
		t.Errorf("bindings: want only title kept, got %+v", ds.ItemBindings)
	}
	if len(ds.ItemWires) != 1 || ds.ItemWires[0].Sender != "kill" {
		t.Errorf("wires: want only the kill wire kept, got %+v", ds.ItemWires)
	}
}

// TestDocument_RenameRefsItemWires: renaming a template widget retargets
// the item bindings and wires naming it.
func TestDocument_RenameRefsItemWires(t *testing.T) {
	d := New()
	d.Datasets = []Dataset{{
		Name:   "cards",
		Target: "cards",
		ItemBindings: []RecordFieldBinding{
			{Target: "kill", Column: "name"},
		},
		ItemWires: []ItemWire{
			{Sender: "kill", Signal: "Clicked", Method: "OnKill"},
		},
	}}

	d.RenameRefs("kill", "remove")

	ds := d.Datasets[0]
	if ds.ItemBindings[0].Target != "remove" {
		t.Errorf("binding target = %q, want remove", ds.ItemBindings[0].Target)
	}
	if ds.ItemWires[0].Sender != "remove" {
		t.Errorf("wire sender = %q, want remove", ds.ItemWires[0].Sender)
	}
}
