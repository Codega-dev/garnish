package widgets

import (
	"image/color"
	"testing"
)

// rampTestStops is a Base, a derived container, and a state-layer sliver — the
// shape rampStops produces (Base editable, the rest read-only).
func rampTestStops() []ColorRampStop {
	dark := color.RGBA{R: 0x20, G: 0x10, B: 0x40, A: 0xff}  // base
	light := color.RGBA{R: 0xe8, G: 0xde, B: 0xf8, A: 0xff} // derived container
	hover := color.RGBA{R: 0x33, G: 0x24, B: 0x52, A: 0xff} // a state sliver
	white := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	return []ColorRampStop{
		{Color: dark, Label: "Primary", Usage: "buttons", On: white, HasOn: true, Editable: true, Seed: true},
		{Color: hover, Usage: "Hover @ 8%"},
		{Color: light, Label: "Container", Usage: "chips", On: dark, HasOn: true},
	}
}

func TestColorRamp_FrameIsAnOwnPart(t *testing.T) {
	r := NewColorRamp("ramp")

	children := r.Children()
	if len(children) == 0 {
		t.Fatal("ramp has no children, want the frame as its first child")
	}
	if got := children[0].ID(); got != "ramp.frame" {
		t.Fatalf("first child id: got %q want %q", got, "ramp.frame")
	}

	r.SetStops(rampTestStops())

	children = r.Children()
	if got := children[0].ID(); got != "ramp.frame" {
		t.Fatalf("first child id after SetStops: got %q want %q", got, "ramp.frame")
	}
	own := 0
	for _, c := range children {
		if c.ID() == "ramp.frame" {
			own++
		}
	}
	if own != 1 {
		t.Errorf("children with id ramp.frame: got %d want 1", own)
	}
}

func TestColorRamp_OneEditableBaseAndReadOnlyDerived(t *testing.T) {
	r := NewColorRamp("ramp")
	r.SetStops(rampTestStops())

	if len(r.stopBoxes) != 3 {
		t.Fatalf("stopBoxes: got %d want 3", len(r.stopBoxes))
	}

	// Stops render in caller order: the editable Base is first.
	if r.editableAt != 0 {
		t.Errorf("editableAt: got %d want 0 (the Base is first in caller order)", r.editableAt)
	}
	editable := 0
	for i, box := range r.stopBoxes {
		// No stop is Inert: every swatch must stay hit-testable so its hover
		// tooltip (which documents where the tone is used) can fire.
		if box.Inert {
			t.Errorf("stop %d: Inert=true, but stops must stay hoverable for their usage tooltip", i)
		}
		// Editing is via a real icon button (token-styled, hovers); derived stops
		// get none.
		if r.editBtns[i] != nil {
			editable++
		}
	}
	if editable != 1 {
		t.Errorf("exactly one stop (the Base) should have an edit button; got %d", editable)
	}

	if got, want := r.BaseColor(), rampTestStops()[0].Color; got != want {
		t.Errorf("BaseColor: got %v want the Base seed %v", got, want)
	}
}

func TestColorRamp_BaseChangePublishesOnceForRealChange(t *testing.T) {
	r := NewColorRamp("ramp")
	r.SetStops(rampTestStops())

	var fired []color.RGBA
	r.SubscribeBaseChanged(func(c color.RGBA) { fired = append(fired, c) })

	// A no-op pick (same colour) must not publish.
	r.applyBase(r.BaseColor())
	if len(fired) != 0 {
		t.Fatalf("a same-colour pick must not publish; fired %d", len(fired))
	}

	// A real change publishes once and updates the Base.
	next := color.RGBA{R: 0x33, G: 0x22, B: 0x55, A: 0xff}
	r.applyBase(next)
	if len(fired) != 1 || fired[0] != next {
		t.Fatalf("a changed pick must publish once with the new colour; fired=%v", fired)
	}
	if r.BaseColor() != next {
		t.Errorf("BaseColor not updated after applyBase: got %v want %v", r.BaseColor(), next)
	}
}

// TestColorRamp_DisabledSwitchStartsOnOff pins the disabled-preview switch's
// initial state: a ramp with a reacting fill starts with Off selected (index
// 0), never with no segment selected (an empty outlined pill).
func TestColorRamp_DisabledSwitchStartsOnOff(t *testing.T) {
	stops := rampTestStops()
	stops[0].Reactive = true
	r := NewColorRamp("ramp-dis")
	r.SetStops(stops)

	if r.disabledSwitch == nil {
		t.Fatal("ramp with a reacting fill has no disabled-preview switch")
	}
	if got := r.disabledSwitch.Active(); got != 0 {
		t.Errorf("disabled switch Active() = %d, want 0 (Off selected, not -1)", got)
	}
	if r.disabledSwitch.SwitchOn() {
		t.Error("disabled switch starts on, want Off")
	}
}
