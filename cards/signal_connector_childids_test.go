package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

// idsOf lists widget ids in order, for template-shape assertions.
func idsOf(ws []core.Widget) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.ID())
	}
	return out
}

// TestConnector_HandlerRowChildIDs pins the stamped handler-row template:
// each wire stamps one handler row (plus the trailing Add row) whose cell
// and slot-editor ids derive from the wire, so a rebuild round-trips the
// same ids. Representative data runs several rows, then fewer, then none.
func TestConnector_HandlerRowChildIDs(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "btn"})
	doc.Wires = []models.Wire{
		{
			SenderID: "btn", SenderType: "Button", SignalName: "Clicked",
			ReceiverID: "page", ReceiverType: "Page", Method: "HandleSave",
		},
		{
			SenderID: "btn", SenderType: "Button", SignalName: "Clicked",
			ReceiverID: "page", ReceiverType: "Page", Method: "mergedCardDocs",
			Args: []models.Arg{{Type: "string", Value: "card1"}, {Type: "string", Value: "detail"}},
		},
	}
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "HandleSave"},
		{Name: "mergedCardDocs", ParamTypes: []string{"string", "string"}},
	})
	sc.SetSource("btn", "Button")

	childIDs := func(secID string) []string {
		sec := findHeading(sc, secID)
		if sec == nil {
			t.Fatalf("%s section missing", secID)
		}
		var out []string
		for _, ch := range sec.Children {
			if len(ch.Cells) == 0 {
				t.Fatalf("row under %s has no cell", secID)
			}
			out = append(out, ch.Cells[0].ID())
		}
		return out
	}

	// Several: two handler rows plus the trailing Add row, in wire order.
	got := childIDs("Clicked")
	want := []string{"c-hr-page-HandleSave", "c-hr-page-mergedCardDocs", "c-add-btn-Clicked-"}
	if len(got) != len(want) {
		t.Fatalf("row cell ids = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row cell ids = %v, want %v", got, want)
		}
	}

	// The nullary handler stamps a single label; the two-arg constant call
	// stamps the open/slot/sep/slot/close sequence with per-slot editor ids.
	nullary := findHeading(sc, "Clicked").Children[0].Cells[0]
	kids := nullary.Children()
	if len(kids) != 1 || kids[0].ID() != "c-hr-page-HandleSave-lbl" {
		t.Errorf("nullary row children = %v, want the single -lbl", idsOf(kids))
	}
	constRow := findHeading(sc, "Clicked").Children[1].Cells[0]
	gotSlots := idsOf(constRow.Children())
	wantSlots := []string{
		"c-hr-page-mergedCardDocs-open",
		"c-hr-page-mergedCardDocs-arg-0",
		"c-hr-page-mergedCardDocs-sep-1",
		"c-hr-page-mergedCardDocs-arg-1",
		"c-hr-page-mergedCardDocs-close",
	}
	if len(gotSlots) != len(wantSlots) {
		t.Fatalf("two-arg row children = %v, want %v", gotSlots, wantSlots)
	}
	for i := range wantSlots {
		if gotSlots[i] != wantSlots[i] {
			t.Fatalf("two-arg row children = %v, want %v", gotSlots, wantSlots)
		}
	}

	// Fewer: dropping a wire drops its stamped row; the rest keep their ids.
	sc.removeWire("btn", "Clicked", "page", "mergedCardDocs", "", "")
	sc.Refresh()
	got = childIDs("Clicked")
	want = []string{"c-hr-page-HandleSave", "c-add-btn-Clicked-"}
	if len(got) != len(want) {
		t.Fatalf("after remove, row cell ids = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("after remove, row cell ids = %v, want %v", got, want)
		}
	}

	// None: clearing the source empties the tree.
	sc.SetSource("", "")
	if got := headings(sc); len(got) != 0 {
		t.Fatalf("cleared connector still shows sections: %v", got)
	}
}
