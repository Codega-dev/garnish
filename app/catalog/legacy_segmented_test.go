package catalog

import (
	"testing"
)

// TestLegacyToggleButtonGroupNodeBecomesButtonGroup pins the NodeJSON half
// of the retired-segmented migration: a saved ToggleButtonGroup (and a
// RadioButton wearing the Segmented variant) maps to a Segmented ButtonGroup
// with members from Options and the active index from the selection.
func TestLegacyToggleButtonGroupNodeBecomesButtonGroup(t *testing.T) {
	typ, props, ok := MigrateLegacySegmentedProps("ToggleButtonGroup", map[string]interface{}{
		"Options":       []interface{}{"Left", "Center", "Right"},
		"SelectedIndex": 1,
	})
	if !ok {
		t.Fatal("ToggleButtonGroup did not migrate")
	}
	if typ != "ButtonGroup" {
		t.Errorf("type = %q, want ButtonGroup", typ)
	}
	if props["VariantName"] != "Segmented" {
		t.Errorf("VariantName = %v, want Segmented", props["VariantName"])
	}
	members, _ := props["members"].([]interface{})
	if len(members) != 3 {
		t.Fatalf("members = %v, want 3 entries", props["members"])
	}
	for i, want := range []string{"Left", "Center", "Right"} {
		m, _ := members[i].(map[string]interface{})
		if m["Label"] != want {
			t.Errorf("member %d label = %v, want %q", i, m["Label"], want)
		}
	}
	if props["Active"] != 1 {
		t.Errorf("Active = %v, want 1", props["Active"])
	}

	// A RadioButton wearing the Segmented variant migrates the same way.
	rTyp, rProps, ok := MigrateLegacySegmentedProps("RadioButton", map[string]interface{}{
		"Options":       []interface{}{"A", "B"},
		"SelectedIndex": 0,
		"VariantName":   "Segmented",
	})
	if !ok {
		t.Fatal("Segmented RadioButton did not migrate")
	}
	if rTyp != "ButtonGroup" || rProps["VariantName"] != "Segmented" {
		t.Errorf("radio migrated to (%q, %v), want (ButtonGroup, Segmented)", rTyp, rProps["VariantName"])
	}
	if rProps["Active"] != 0 {
		t.Errorf("radio Active = %v, want 0", rProps["Active"])
	}

	// A Ring radio is not a retired form: it stays a RadioButton.
	if _, _, ok := MigrateLegacySegmentedProps("RadioButton", map[string]interface{}{
		"Options":     []interface{}{"A", "B"},
		"VariantName": "Ring",
	}); ok {
		t.Error("Ring RadioButton must not migrate")
	}
	if _, _, ok := MigrateLegacySegmentedProps("ComboBox", map[string]interface{}{
		"Options": []interface{}{"A"},
	}); ok {
		t.Error("ComboBox must not migrate")
	}
}
