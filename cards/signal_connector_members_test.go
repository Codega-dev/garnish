package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// memberConnectorDoc is a manual ButtonGroup rail with two members plus a
// seeded click wire on the second — the shape the wizard's Actions step
// authors.
func memberConnectorDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "Save"},
			map[string]interface{}{"Label": "Cancel"},
		},
	}})
	doc.Wires = []models.Wire{{
		SenderID: "rail_btn_1", SenderType: "Button",
		SignalName: "Clicked",
		ReceiverID: "page", ReceiverType: "Page", Method: "HandleCancel",
	}}
	return doc
}

// A manual rail fans out one Clicked section per member, labelled by the
// member's text, alongside the group's own signals — per-button clicks wire
// in this one widget, not in a parallel picker.
func TestConnector_ButtonMembersFanOutPerMember(t *testing.T) {
	doc := memberConnectorDoc()
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("rail", "ButtonGroup")

	got := headings(sc)
	var save, cancel, changed, action bool
	for _, h := range got {
		switch {
		case strings.Contains(h, "Save") && strings.Contains(h, "Clicked"):
			save = true
		case strings.Contains(h, "Cancel") && strings.Contains(h, "Clicked"):
			cancel = true
		case strings.Contains(h, "Changed"):
			changed = true
		case strings.Contains(h, "ActionPressed"):
			action = true
		}
	}
	if !save || !cancel {
		t.Errorf("no per-member Clicked headings: %v", got)
	}
	if !changed || !action {
		t.Errorf("group signals missing beside the fan-out: %v", got)
	}

	// The seeded click wire hangs under its member's heading, keyed by the
	// member sender so the ✕ removes the right wire.
	sec := findHeading(sc, "Cancel")
	if sec == nil {
		t.Fatal("Cancel heading missing")
	}
	// children = handler rows + trailing Add row
	if len(sec.Children) != 2 {
		t.Fatalf("want 1 handler + 1 add row under Cancel, got %d", len(sec.Children))
	}
	key, ok := sc.wireKeyByNode[sec.Children[0]]
	if !ok {
		t.Fatal("handler row not registered in wireKeyByNode")
	}
	if key.senderID != "rail_btn_1" || key.method != "HandleCancel" {
		t.Errorf("wireKey = %+v, want the rail_btn_1 HandleCancel wire", key)
	}
}

// A query-driven rail fans out nothing: its runtime buttons are generated,
// so clicks wire through the group's ActionPressed instead.
func TestConnector_QueryBoundRailFansOutNothing(t *testing.T) {
	doc := memberConnectorDoc()
	doc.Wires = nil
	doc.Datasets = []models.Dataset{{
		Name: "rail", Target: "rail", Op: ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}},
	}}
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("rail", "ButtonGroup")

	for _, h := range headings(sc) {
		if strings.Contains(h, "Save") || strings.Contains(h, "Cancel") {
			t.Errorf("member heading offered on a query rail: %v", headings(sc))
		}
	}
}

// A wire whose member is gone (rail restructured past it) renders no section
// and drops nothing behind the author's back: the wire survives in doc.Wires
// for explicit removal.
func TestConnector_StaleMemberWireSurvivesWithoutSection(t *testing.T) {
	doc := memberConnectorDoc()
	doc.Wires = []models.Wire{{
		SenderID: "rail_btn_5", SenderType: "Button",
		SignalName: "Clicked", Method: "HandleGone",
	}}
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("rail", "ButtonGroup")

	for _, h := range headings(sc) {
		if strings.Contains(h, "HandleGone") {
			t.Errorf("stale member wire rendered a section: %v", headings(sc))
		}
	}
	if len(doc.Wires) != 1 {
		t.Fatalf("stale wire must survive in doc.Wires, got %v", doc.Wires)
	}
}
