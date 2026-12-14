package widgets

import (
	"image/color"
	"strconv"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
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

// rampTestBg returns a swatch box's current background fill, failing the test
// when the box has no style or no fill.
func rampTestBg(t *testing.T, r *ColorRamp, i int) color.RGBA {
	t.Helper()
	st := r.stopBoxes[i].Style()
	if st == nil || st.BackgroundColor == nil {
		t.Fatalf("stop %d: no background colour", i)
	}
	return *st.BackgroundColor
}

// TestColorRamp_RestampWithoutSetStopsKeepsEachSwatchOnItsStop pins that a
// re-layout or restyle without SetStops keeps swatch i bound to stops[i] — the
// row index is the swatch's key, never a per-pass call counter.
func TestColorRamp_RestampWithoutSetStopsKeepsEachSwatchOnItsStop(t *testing.T) {
	stops := []ColorRampStop{
		{Color: color.RGBA{R: 0x20, G: 0x10, B: 0x40, A: 0xff}, Label: "Primary", Reactive: true},
		{Color: color.RGBA{R: 0x33, G: 0x24, B: 0x52, A: 0xff}, Label: "Container"},
		{Color: color.RGBA{R: 0xe8, G: 0xde, B: 0xf8, A: 0xff}, Label: "Surface"},
		{Color: color.RGBA{R: 0x10, G: 0x80, B: 0x30, A: 0xff}, Label: "Outline"},
	}
	r := NewColorRamp("ramp-restamp")
	r.SetStops(stops)

	first := render.Rect{X: 0, Y: 0, W: colorRampW, H: 400}
	r.Layout(first)
	r.Layout(first)
	r.Layout(render.Rect{X: 10, Y: 20, W: colorRampW + 40, H: 600})
	r.applyStyles()
	r.applyStyles()

	if got := r.StopCount(); got != len(stops) {
		t.Fatalf("StopCount: got %d want %d", got, len(stops))
	}
	for i, s := range stops {
		box := r.stopBoxes[i]
		if box == nil {
			t.Fatalf("stop %d: nil box", i)
		}
		if got, want := box.ID(), r.ID()+"-stop-"+strconv.Itoa(i); got != want {
			t.Errorf("stop %d: id %q want %q", i, got, want)
		}
		if got := rampTestBg(t, r, i); got != s.Color {
			t.Errorf("stop %d: background %v want %v", i, got, s.Color)
		}
		lbl := r.stopLabels[i]
		if lbl == nil {
			t.Errorf("stop %d: no label, want %q", i, s.Label)
		} else if lbl.Text != s.Label {
			t.Errorf("stop %d: label %q want %q", i, lbl.Text, s.Label)
		}
	}
}

// TestColorRamp_OutOfOrderStampKeepsEachSwatchOnItsStop presses and releases
// reactive swatches out of index order and checks each press marks only its own
// stop active, with every other swatch at rest on its own colour.
func TestColorRamp_OutOfOrderStampKeepsEachSwatchOnItsStop(t *testing.T) {
	stops := []ColorRampStop{
		{Color: color.RGBA{R: 0x20, G: 0x10, B: 0x40, A: 0xff}, Reactive: true},
		{Color: color.RGBA{R: 0x33, G: 0x24, B: 0x52, A: 0xff}, Reactive: true},
		{Color: color.RGBA{R: 0xe8, G: 0xde, B: 0xf8, A: 0xff}, Reactive: true},
		{Color: color.RGBA{R: 0x10, G: 0x80, B: 0x30, A: 0xff}, Reactive: true},
	}
	r := NewColorRamp("ramp-order")
	r.SetStops(stops)
	r.Layout(render.Rect{X: 0, Y: 0, W: colorRampW, H: 400})

	// Highest index first, then a middle one.
	for _, k := range []int{len(stops) - 1, 1} {
		box := r.stopBoxes[k]
		box.OnMouseDown(&core.MouseEvent{})
		box.OnMouseUp(&core.MouseEvent{})
		for j, s := range stops {
			want := s.Color
			if j == k {
				want = render.SelectedColor(s.Color)
			}
			if got := rampTestBg(t, r, j); got != want {
				t.Errorf("after press %d: stop %d background %v want %v", k, j, got, want)
			}
		}
	}

	r.clearActive()
	for i, s := range stops {
		if got := rampTestBg(t, r, i); got != s.Color {
			t.Errorf("after clearActive: stop %d background %v want %v", i, got, s.Color)
		}
	}
}
