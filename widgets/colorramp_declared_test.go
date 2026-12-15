package widgets

import (
	"image/color"
	"strconv"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// declaredRampStops is a seed, an independent editable tone, a derived tone
// and a child sub-row — the four stop shapes the stamped swatches must cover.
func declaredRampStops() []ColorRampStop {
	white := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	dark := color.RGBA{R: 0x20, G: 0x10, B: 0x40, A: 0xff}
	return []ColorRampStop{
		{
			Color: dark, Label: "Primary", Usage: "buttons", On: white, HasOn: true,
			Editable: true, Seed: true, Reactive: true,
			BadgeBg: white, BadgeFg: dark,
		},
		{Color: color.RGBA{R: 0x40, G: 0x30, B: 0x60, A: 0xff}, Label: "Container", On: white, HasOn: true, Editable: true, Key: "container"},
		{Color: color.RGBA{R: 0xe8, G: 0xde, B: 0xf8, A: 0xff}, Label: "Surface", On: dark, HasOn: true},
		{Color: dark, Label: "On Surface", On: white, HasOn: true, Child: true},
	}
}

// rampDirectChildIDs is the ramp's declared tree (colorramp.glimmer.go Build
// order) — SetStops must never change it.
var rampDirectChildIDs = []string{
	"ramp.frame", "ramp-family", "ramp-familykind",
	"ramp-dispreview", "ramp-stops", "ramp-dispreview-tip",
}

func assertRampTree(t *testing.T, r *ColorRamp, stops []ColorRampStop) {
	t.Helper()
	children := r.Children()
	if len(children) != len(rampDirectChildIDs) {
		t.Fatalf("ramp direct children: got %d want %d", len(children), len(rampDirectChildIDs))
	}
	for i, want := range rampDirectChildIDs {
		if got := children[i].ID(); got != want {
			t.Errorf("ramp direct child %d: got %q want %q", i, got, want)
		}
	}
	host := r.stopsHost.Children()
	if len(host) != len(stops) {
		t.Fatalf("stops host children: got %d want %d", len(host), len(stops))
	}
	for i := range stops {
		want := "ramp-stop-" + strconv.Itoa(i)
		if got := host[i].ID(); got != want {
			t.Errorf("stops host child %d: got %q want %q", i, got, want)
		}
	}
	if len(r.stopBoxes) != len(stops) {
		t.Fatalf("stopBoxes: got %d want %d", len(r.stopBoxes), len(stops))
	}
	for i, s := range stops {
		if (r.editBtns[i] != nil) != s.Editable {
			t.Errorf("stop %d: editBtns nil = %v, want editable=%v", i, r.editBtns[i] == nil, s.Editable)
		}
	}
}

func TestColorRampStampsSwatches(t *testing.T) {
	r := NewColorRamp("ramp")
	r.SetFamily("Primary", true)

	stops := declaredRampStops()
	r.SetStops(stops)
	assertRampTree(t, r, stops)

	two := stops[:2]
	r.SetStops(two)
	assertRampTree(t, r, two)

	r.SetStops(nil)
	assertRampTree(t, r, nil)
}

func TestColorRampLayoutUnchanged(t *testing.T) {
	r := NewColorRamp("ramp")
	r.SetFamily("Primary", true)
	stops := declaredRampStops()
	r.SetStops(stops)

	h := r.Measure(render.Constraints{MaxW: 280}).H
	r.Layout(render.Rect{W: 280, H: h})

	tk := theme.Active().Tokens
	inset := r.pad() + r.shadowRoom()
	gap := r.rowGap()
	y := inset + r.headerRowH() + r.headerGap()
	for i := range stops {
		if i > 0 {
			y += gap
			if !r.sub(i) && r.sub(i-1) {
				y += gap
			}
		}
		x := inset
		if r.sub(i) {
			x += tk.Space(2)
		}
		want := render.Rect{X: x, Y: y, W: 280 - 2*inset - (x - inset), H: colorRampRowH}
		if got := r.stopBoxes[i].Bounds(); got != want {
			t.Errorf("stop %d bounds: got %+v want %+v", i, got, want)
		}
		y += colorRampRowH
	}

	// The seed's trailing affordances, placed by the swatch's own layout:
	// the edit button's right edge sits one pad inside the box, and the
	// badge trails it by one spacing unit.
	box := r.stopBoxes[0].Bounds()
	edit := r.editBtns[0].Bounds()
	if got, want := edit.X+edit.W, box.X+box.W-r.pad(); got != want {
		t.Errorf("seed edit button right edge: got %d want %d", got, want)
	}
	badge := r.seedBadge.Bounds()
	if got, want := badge.X+badge.W, edit.X-tk.Space(1); got != want {
		t.Errorf("seed badge right edge: got %d want %d (edit left - Space(1))", got, want)
	}
}
