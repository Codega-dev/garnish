package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestKanbanLanesRoundTrip covers the static lane home for unbound boards:
// Construct applies props["Lanes"], Emit writes them back as a SetColumns
// literal, and Parse reads them home. A dropped board that loses its lanes
// on save is the failure this guards.
func TestKanbanLanesRoundTrip(t *testing.T) {
	props := map[string]interface{}{"Lanes": []interface{}{
		map[string]interface{}{"Key": "todo", "Title": "To Do"},
		map[string]interface{}{"Key": "doing", "Title": "Doing", "WipLimit": 3},
	}}

	w := Construct("*inputs.Kanban", "kb", props)
	kb, ok := w.(*inputs.Kanban)
	if !ok {
		t.Fatalf("Construct Kanban = %T, want *inputs.Kanban", w)
	}
	cols := kb.Columns()
	if len(cols) != 2 || cols[0].Key != "todo" || cols[1].Title != "Doing" || cols[1].WipLimit != 3 {
		t.Fatalf("lanes = %+v, want todo/Doing(3)", cols)
	}

	lines, _, _ := Emit("*inputs.Kanban", "kb", "kb", props)
	found := false
	for _, ln := range lines {
		if strings.Contains(ln, "SetColumns([]inputs.KanbanColumn{") {
			found = true
			for _, want := range []string{`{Key: "todo", Title: "To Do"}`, `{Key: "doing", Title: "Doing", WipLimit: 3}`} {
				if !strings.Contains(ln, want) {
					t.Errorf("lanes line missing %q: %q", want, ln)
				}
			}
		}
	}
	if !found {
		t.Fatalf("expected a SetColumns KanbanColumn line, got %v", lines)
	}

	_, got, err := parseLinesAsNode(t, "*inputs.Kanban", lines)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	lanes, ok := got["Lanes"].([]interface{})
	if !ok || len(lanes) != 2 {
		t.Fatalf("Lanes after round-trip = %#v, want 2 lanes", got["Lanes"])
	}
	first, _ := lanes[0].(map[string]interface{})
	if first["Key"] != "todo" || first["Title"] != "To Do" {
		t.Errorf("lane[0] = %#v, want todo/To Do", first)
	}

	t.Run("absent lanes emit nothing", func(t *testing.T) {
		lines, _, _ := Emit("*inputs.Kanban", "kb", "kb", map[string]interface{}{})
		for _, ln := range lines {
			if strings.Contains(ln, "SetColumns") {
				t.Errorf("a board without lanes must not emit SetColumns, got %v", lines)
			}
		}
	})
}
