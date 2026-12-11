package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestValidationTagShowsChipOrPill proves the card declares both
// alternatives hidden and SetTag shows exactly one: a chip for a
// parameterless tag, a name/value pill for a tag that takes a value.
func TestValidationTagShowsChipOrPill(t *testing.T) {
	tag := NewValidationTag("tg")
	for _, id := range []string{"tg-chip", "tg-pchip", "tg-plbl", "tg-pval", "tg-pdel"} {
		if core.FindByID(tag, id) == nil {
			t.Fatalf("child %s missing from the declared tree", id)
		}
	}
	chip := core.FindByID(tag, "tg-chip").(*inputs.Chip)
	pill := core.FindByID(tag, "tg-pchip").(*core.BaseWidget)
	if chip.IsVisible() || pill.IsVisible() {
		t.Fatalf("fresh tag: chip visible=%v pill visible=%v, want both hidden", chip.IsVisible(), pill.IsVisible())
	}

	tag.SetTag("required", "", false)
	if !chip.IsVisible() || pill.IsVisible() {
		t.Fatalf("chip tag: chip visible=%v pill visible=%v, want chip only", chip.IsVisible(), pill.IsVisible())
	}
	if chip.Text != "required" {
		t.Errorf("chip text = %q, want required", chip.Text)
	}

	tag.SetTag("min", "5", true)
	if chip.IsVisible() || !pill.IsVisible() {
		t.Fatalf("pill tag: chip visible=%v pill visible=%v, want pill only", chip.IsVisible(), pill.IsVisible())
	}
	lbl := core.FindByID(tag, "tg-plbl").(*inputs.Label)
	ed := core.FindByID(tag, "tg-pval").(*inputs.TextInput)
	if lbl.Text != "min=" {
		t.Errorf("label text = %q, want min=", lbl.Text)
	}
	if ed.Text() != "5" {
		t.Errorf("editor text = %q, want 5", ed.Text())
	}

	tag.SetTag("min", "9", true)
	if ed.Text() != "9" {
		t.Errorf("editor text = %q, want 9 after value update", ed.Text())
	}

	tag.SetTag("required", "", false)
	if !chip.IsVisible() || pill.IsVisible() {
		t.Fatalf("swap back: chip visible=%v pill visible=%v, want chip only", chip.IsVisible(), pill.IsVisible())
	}
}

// TestValidationTagPublishes proves the tag never writes a source: an editor
// change publishes ValueChanged and either delete affordance publishes
// Removed, and the host decides.
func TestValidationTagPublishes(t *testing.T) {
	tag := NewValidationTag("tg")
	tag.SetTag("min", "5", true)

	var got string
	tag.SubscribeValueChanged(func(s string) { got = s })
	ed := core.FindByID(tag, "tg-pval").(*inputs.TextInput)
	ed.SetText("7")
	if got != "7" {
		t.Fatalf("ValueChanged = %q, want 7", got)
	}

	removed := false
	tag.SubscribeRemoved(func() { removed = true })
	del := core.FindByID(tag, "tg-pdel").(*inputs.Button)
	del.TriggerClick()
	if !removed {
		t.Fatalf("Removed not published by the delete button")
	}
}

// TestValidationChipsRowsSwapInPlace proves a stamped row is one
// ValidationTag that swaps between chip and pill when the tag's name
// changes in place.
func TestValidationChipsRowsSwapInPlace(t *testing.T) {
	vc := NewValidationChips("vs", "string", []string{"min=3"}, []string{"min"}, nil)

	vc.src.SetAt(0, "required")
	chip := core.FindByID(vc, "vs-item-1-chip")
	if chip == nil || !chip.(*inputs.Chip).IsVisible() {
		t.Fatalf("swap to chip: vs-item-1-chip missing or hidden")
	}
	if pill := core.FindByID(vc, "vs-item-1-pchip"); pill != nil && pill.(*core.BaseWidget).IsVisible() {
		t.Fatalf("swap to chip: vs-item-1-pchip still visible")
	}

	vc.src.SetAt(0, "max=4")
	if chip.(*inputs.Chip).IsVisible() {
		t.Fatalf("swap to pill: vs-item-1-chip still visible")
	}
	pill := core.FindByID(vc, "vs-item-1-pchip").(*core.BaseWidget)
	if !pill.IsVisible() {
		t.Fatalf("swap to pill: vs-item-1-pchip hidden")
	}
	ed := core.FindByID(vc, "vs-item-1-pval").(*inputs.TextInput)
	if ed.Text() != "4" {
		t.Errorf("pill editor text = %q, want 4", ed.Text())
	}
}
