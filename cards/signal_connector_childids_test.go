package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestConnector_HandlerRowChildIDs pins the handler rows' keys and the cell
// ids the grid derives from them: each wire is one handler row keyed by its
// receiver and method (plus the trailing add row), its argument slots are
// rows under it, and a rebuild round-trips the same keys. Representative
// data runs several rows, then fewer, then none.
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
	layoutConnector(sc)

	sec := findHeading(sc, "Clicked")
	if sec == nil {
		t.Fatal("Clicked section missing")
	}
	sig := string(sec.row.Key)
	keysOf := func(rows []inputs.PropertyRow) []string {
		var out []string
		for _, r := range rows {
			out = append(out, string(r.Key))
		}
		return out
	}
	same := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range want {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	// Several: two handler rows plus the trailing add row, in wire order,
	// each with its name cell showing.
	got := keysOf(sec.kids)
	want := []string{sig + "/h:page.HandleSave", sig + "/h:page.mergedCardDocs", sig + "/add"}
	if !same(got, want) {
		t.Fatalf("row keys = %v, want %v", got, want)
	}
	for _, k := range want {
		if findCell(sc, "Connections-"+k+"-name") == nil {
			t.Errorf("grid shows no name cell for %s", k)
		}
	}

	// The two-arg constant call has its two slot rows under it, each a
	// string value row with a value cell.
	slots := connRows(sc, sec.kids[1].Key)
	wantSlots := []string{want[1] + "/a0/v", want[1] + "/a1/v"}
	if !same(keysOf(slots), wantSlots) {
		t.Fatalf("two-arg row slots = %v, want %v", keysOf(slots), wantSlots)
	}
	for _, r := range slots {
		if r.Field.Type != glimcat.FieldString {
			t.Errorf("slot %s field = %v, want FieldString", r.Key, r.Field.Type)
		}
		if findCell(sc, "Connections-"+string(r.Key)+"-val") == nil {
			t.Errorf("grid shows no value cell for %s", r.Key)
		}
	}

	// Fewer: dropping a wire drops its row and cells; the rest keep their keys.
	sc.removeWire("btn", "Clicked", "page", "mergedCardDocs", "", "")
	sc.Refresh()
	layoutConnector(sc)
	got = keysOf(findHeading(sc, "Clicked").kids)
	want2 := []string{sig + "/h:page.HandleSave", sig + "/add"}
	if !same(got, want2) {
		t.Fatalf("after remove, row keys = %v, want %v", got, want2)
	}
	for _, k := range append([]string{want[1]}, wantSlots...) {
		if findCell(sc, "Connections-"+k+"-name") != nil {
			t.Errorf("removed row %s still has a cell", k)
		}
	}

	// None: clearing the source empties the grid.
	sc.SetSource("", "")
	layoutConnector(sc)
	if got := headings(sc); len(got) != 0 {
		t.Fatalf("cleared connector still shows sections: %v", got)
	}
	if findCell(sc, "Connections-"+sig+"-name") != nil {
		t.Error("cleared connector still shows a heading cell")
	}
}
