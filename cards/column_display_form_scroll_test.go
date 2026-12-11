package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func TestColumnDisplayFormScrollsInAShortHost(t *testing.T) {
	f := NewColumnDisplayForm()
	nat := f.Measure(render.Constraints{MaxW: 1000, MaxH: 1 << 20})
	if nat.H <= 500 {
		t.Fatalf("natural height %d, want > 500", nat.H)
	}
	f.Measure(render.Constraints{MaxW: 1000, MaxH: 500})
	f.Layout(render.Rect{W: nat.W, H: 500})
	hc, ok := core.FindByID(f, "HeaderCard").(*inputs.Container)
	if !ok || hc == nil {
		t.Fatal("HeaderCard not found or not container")
	}
	if hc.EffectiveOverflowY() != inputs.OverflowAuto {
		t.Fatalf("HeaderCard EffectiveOverflowY = %v, want OverflowAuto", hc.EffectiveOverflowY())
	}
	if hc.Bounds().Bottom() > 500 {
		t.Fatalf("HeaderCard bottom %d, want <= 500", hc.Bounds().Bottom())
	}
	ec := core.FindByID(f, "EditingCard")
	if ec == nil {
		t.Fatal("EditingCard not found")
	}
	if ec.Bounds().H <= 0 {
		t.Fatalf("EditingCard height %d, want > 0", ec.Bounds().H)
	}
	if ec.Bounds().Bottom() > 500 {
		t.Fatalf("EditingCard bottom %d, want <= 500", ec.Bounds().Bottom())
	}
}
