package cards

import (
	"testing"

	"example.com/garnish/app/models"
)

// These exercise the real wired Inspector — the gear gating and the open path —
// rather than the pieces in isolation: the closest automatable stand-in for the
// live click-through.

func TestInspector_GearGatedByCollection(t *testing.T) {
	in := NewInspector()
	if in.optionsGear == nil {
		t.Fatal("installOptionsGear did not create the header gear")
	}

	// A collection widget shows the gear.
	in.SetSelection(&models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r",
		Props: map[string]interface{}{"Options": []interface{}{"Left", "Center", "Right"}},
	})
	if !in.optionsGear.Base().IsVisible() {
		t.Fatal("gear must be visible for a RadioButton selection")
	}

	// A non-collection widget hides it (no dead control).
	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b"})
	if in.optionsGear.Base().IsVisible() {
		t.Fatal("gear must be hidden for a Button (no editable collection)")
	}

	// No selection hides it.
	in.SetSelection(nil)
	if in.optionsGear.Base().IsVisible() {
		t.Fatal("gear must be hidden with no selection")
	}
}

// TestInspector_GearShowsForContainer: a Container binds rows (one stamped
// widget per row), so its header gear opens the container-data wizard — the
// same entry point as the canvas right-click — rather than hiding.
func TestInspector_GearShowsForContainer(t *testing.T) {
	in := NewInspector()
	if in.optionsGear == nil {
		t.Fatal("installOptionsGear did not create the header gear")
	}
	var opened string
	in.SetOnConfigureData(func(id string) { opened = id })
	in.SetSelection(&models.NodeJSON{Type: "Container", ID: "cards"})
	if !in.optionsGear.Base().IsVisible() {
		t.Fatal("gear must be visible for a Container selection")
	}
	in.openOptionsEditor()
	if opened != "cards" {
		t.Fatalf("container gear routed to %q, want the configure entry for cards", opened)
	}
}

func TestInspector_OpenOptionsEditorBuildsFormOverSelection(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r",
		Props: map[string]interface{}{"Options": []interface{}{"Left", "Center", "Right"}},
	})

	in.openOptionsEditor()
	if in.optionsPopover == nil {
		t.Fatal("openOptionsEditor should open a popover")
	}
	form, ok := in.optionsPopover.Content().(*OptionsForm)
	if !ok {
		t.Fatalf("popover content should be an *OptionsForm, got %T", in.optionsPopover.Content())
	}
	if form.Rows() != 3 {
		t.Fatalf("form should show one row per option (3), got %d", form.Rows())
	}
}

// TestInspector_OptionsEditorReadsStringSliceProp is the user-facing regression
// for "the radio group's options vanish from the editor and an add wipes them."
// A canvas in-place option edit used to leave Options as a []string rather than
// the canonical []interface{}; the editor must list those options rather than
// come up empty — an empty list is what the next +Add would overwrite. The
// producer half lives in selectable_options_test.go.
func TestInspector_OptionsEditorReadsStringSliceProp(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r",
		Props: map[string]interface{}{"Options": []string{"Option 1", "Option 2"}},
	})
	if !in.optionsGear.Base().IsVisible() {
		t.Fatal("a RadioButton selection must offer the options gear")
	}

	in.openOptionsEditor()
	if in.optionsPopover == nil {
		t.Fatal("openOptionsEditor should open a popover")
	}
	form, ok := in.optionsPopover.Content().(*OptionsForm)
	if !ok {
		t.Fatalf("popover content should be an *OptionsForm, got %T", in.optionsPopover.Content())
	}
	if form.Rows() != 2 {
		t.Errorf("the options editor listed %d rows for a []string Options prop, want 2", form.Rows())
	}
}
