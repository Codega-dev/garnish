package sourcetrip

import (
	"strings"
	"testing"
)

// TestEmitParse_LabelSelectable covers the "standalone labels are selectable
// by default" behaviour: a Label node carrying Selectable=true (seeded by the
// catalog's DefaultProps) emits SetSelectable(true) so the generated app lets
// the user select/copy the text, an explicit opt-out emits SetSelectable(false),
// both round-trip through parse, and a label without the prop emits nothing (so
// files predating the default don't churn). There is intentionally no inspector
// control — the emitted line is the only knob.
func TestEmitParse_LabelSelectable(t *testing.T) {
	hasLine := func(lines []string, want string) bool {
		for _, ln := range lines {
			if strings.TrimSpace(ln) == want {
				return true
			}
		}
		return false
	}
	hasAnySetSelectable := func(lines []string) bool {
		for _, ln := range lines {
			if strings.Contains(ln, "SetSelectable") {
				return true
			}
		}
		return false
	}

	t.Run("default selectable emits and round-trips", func(t *testing.T) {
		lines, _, _ := Emit("*inputs.Label", "lbl", "lbl", map[string]interface{}{"Selectable": true})
		if !hasLine(lines, "lbl.SetSelectable(true)") {
			t.Fatalf("expected lbl.SetSelectable(true), got %v", lines)
		}
		_, got, err := parseLinesAsNode(t, "*inputs.Label", lines)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if got["Selectable"] != true {
			t.Errorf("Selectable after round-trip = %v, want true", got["Selectable"])
		}
	})

	t.Run("opt-out round-trips", func(t *testing.T) {
		lines, _, _ := Emit("*inputs.Label", "lbl", "lbl", map[string]interface{}{"Selectable": false})
		if !hasLine(lines, "lbl.SetSelectable(false)") {
			t.Fatalf("expected lbl.SetSelectable(false), got %v", lines)
		}
		_, got, err := parseLinesAsNode(t, "*inputs.Label", lines)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if got["Selectable"] != false {
			t.Errorf("Selectable after round-trip = %v, want false", got["Selectable"])
		}
	})

	t.Run("absent prop emits nothing", func(t *testing.T) {
		lines, _, _ := Emit("*inputs.Label", "lbl", "lbl", map[string]interface{}{})
		if hasAnySetSelectable(lines) {
			t.Errorf("a label without the Selectable prop must not emit SetSelectable, got %v", lines)
		}
	})
}
