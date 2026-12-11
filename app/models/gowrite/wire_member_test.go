package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// TestRoundTrip_ButtonMemberClickedWire covers per-button wiring on a manual
// rail: a member click wire emits against the group's Button accessor
// (`rail.Button(1).SubscribeClicked(...)` — members are not document nodes,
// so they have no construction local), and parsing it back recovers the same
// member-addressed wire, so the save is stable.
func TestRoundTrip_ButtonMemberClickedWire(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "Save"},
			map[string]interface{}{"Label": "Cancel"},
		},
	}})
	doc.Wires = []models.Wire{{
		SenderID: "rail_btn_1", SenderType: "Button", SignalName: "Clicked",
		ReceiverID: "page", ReceiverType: "Page", Method: "HandleCancel",
	}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "rail.Button(1).SubscribeClicked(func() { page.HandleCancel() })") {
		t.Errorf("member wire should emit against the Button accessor:\n%s", got)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("expected 1 wire, got %d (%+v)", len(parsed.Wires), parsed.Wires)
	}
	w := parsed.Wires[0]
	if w.SenderID != "rail_btn_1" || w.SenderType != "Button" || w.SignalName != "Clicked" ||
		w.ReceiverID != "page" || w.Method != "HandleCancel" {
		t.Errorf("wire identity wrong: %+v", w)
	}
}

// TestEmit_MemberWirePastMembersEmitsAsIs covers the stale-member orphan: a
// wire addressing a member index the rail no longer has emits against the
// unresolved sender (the next round-trip drops it), exactly like a wire from
// a deleted node — never silently rewired onto a surviving button.
func TestEmit_MemberWirePastMembersEmitsAsIs(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "Save"},
		},
	}})
	doc.Wires = []models.Wire{{
		SenderID: "rail_btn_5", SenderType: "Button", SignalName: "Clicked",
		ReceiverID: "page", ReceiverType: "Page", Method: "HandleGone",
	}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if strings.Contains(got, ".Button(") {
		t.Errorf("stale member wire must not bind a surviving button:\n%s", got)
	}
}
