package sourcetrip

import (
	"strings"
	"testing"
)

// TestStackLayoutRoundTrips verifies the Stack layout and per-child stack
// alignment survive an emit/parse round-trip.
func TestStackLayoutRoundTrips(t *testing.T) {
	// Container with a Stack layout.
	cProps := map[string]interface{}{"layout": "Stack"}
	cLines, _, _ := Emit("*inputs.Container", "c", "c", cProps)
	if !strings.Contains(strings.Join(cLines, "\n"), "c.SetLayout(layout.NewStackLayout())") {
		t.Fatalf("container emit missing Stack layout: %v", cLines)
	}
	cID, cGot, err := parseLinesAsNode(t, "*inputs.Container", cLines)
	if err != nil {
		t.Fatalf("parse container: %v", err)
	}
	if cID != "c" {
		t.Errorf("container id: got %q, want c", cID)
	}
	if cGot["layout"] != "Stack" {
		t.Errorf("container layout round-trip: got %v, want Stack", cGot["layout"])
	}

	// First child: no alignment props -> no SetStackAlign lines.
	child1Props := map[string]interface{}{}
	child1Lines, _, _ := Emit("*inputs.Button", "b1", "b1", child1Props)
	for _, l := range child1Lines {
		if strings.Contains(l, "SetStackAlign") {
			t.Errorf("first child should emit no SetStackAlign, got %v", child1Lines)
		}
	}

	// Second child: Center / End -> both SetStackAlign calls.
	child2Props := map[string]interface{}{"StackAlignH": "Center", "StackAlignV": "End"}
	child2Lines, _, _ := Emit("*inputs.Button", "b2", "b2", child2Props)
	joined2 := strings.Join(child2Lines, "\n")
	if !strings.Contains(joined2, "b2.SetStackAlignH(core.StackAlignCenter)") {
		t.Errorf("missing SetStackAlignH: %v", child2Lines)
	}
	if !strings.Contains(joined2, "b2.SetStackAlignV(core.StackAlignEnd)") {
		t.Errorf("missing SetStackAlignV: %v", child2Lines)
	}
	b2ID, b2Got, err := parseLinesAsNode(t, "*inputs.Button", child2Lines)
	if err != nil {
		t.Fatalf("parse child2: %v", err)
	}
	if b2ID != "b2" {
		t.Errorf("child2 id: got %q, want b2", b2ID)
	}
	if b2Got["StackAlignH"] != "Center" {
		t.Errorf("StackAlignH round-trip: got %v, want Center", b2Got["StackAlignH"])
	}
	if b2Got["StackAlignV"] != "End" {
		t.Errorf("StackAlignV round-trip: got %v, want End", b2Got["StackAlignV"])
	}

	// Stretch emits no alignment line.
	stretchProps := map[string]interface{}{"StackAlignH": "Stretch"}
	stretchLines, _, _ := Emit("*inputs.Button", "b3", "b3", stretchProps)
	for _, l := range stretchLines {
		if strings.Contains(l, "SetStackAlign") {
			t.Errorf("Stretch child should emit no SetStackAlign, got %v", stretchLines)
		}
	}
	// Parsing an explicit Stretch call removes the prop.
	_, stretchGot, err := parseLinesAsNode(t, "*inputs.Button", []string{
		`b3 := inputs.NewButton("b3", "")`,
		`b3.SetStackAlignH(core.StackAlignStretch)`,
	})
	if err != nil {
		t.Fatalf("parse stretch: %v", err)
	}
	if _, ok := stretchGot["StackAlignH"]; ok {
		t.Errorf("Stretch parse should remove StackAlignH, got %v", stretchGot["StackAlignH"])
	}
}
