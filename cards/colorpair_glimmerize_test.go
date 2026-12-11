package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// TestColorPairPerInstanceIDs guards the glimmerized ColorPair: its children are
// declared in color_pair.glimmer.go as colorPair.ID()+"-suffix" (the id-prefix
// convention for per-use composites), so two instances must each own a distinct,
// resolvable child tree, and the constructor's FindByID rebinds must land on
// this instance's children — never the other's.
func TestColorPairPerInstanceIDs(t *testing.T) {
	a := NewColorPair("pair-a")
	b := NewColorPair("pair-b")

	for _, tc := range []struct {
		cp   *ColorPair
		want string
	}{{a, "pair-a"}, {b, "pair-b"}} {
		for _, suffix := range []string{"-onswatch", "-label"} {
			id := tc.want + suffix
			w := core.FindByID(tc.cp, id)
			if w == nil {
				t.Fatalf("%s: child %q not found", tc.want, id)
			}
		}
	}
	if a.label == nil || b.label == nil || a.label == b.label {
		t.Errorf("label rebinds are wrong: a=%p b=%p", a.label, b.label)
	}
	if a.swatch == nil || b.swatch == nil || a.swatch == b.swatch {
		t.Errorf("swatch rebinds are wrong: a=%p b=%p", a.swatch, b.swatch)
	}
}

// TestColorPairBuildChildIDs asserts the exact child ids color_pair.glimmer.go
// declares in Build: the swatch and label (id-prefixed with the instance id),
// the base tooltip (parent id + "_tooltip") and the On tooltip (swatch id +
// "_tooltip"). Each must be reachable from the tile, be the type Build builds,
// and be the instance the constructor rebound into its fields.
func TestColorPairBuildChildIDs(t *testing.T) {
	c := NewColorPair("cp")

	for _, id := range []string{"cp-onswatch", "cp-label", "cp_tooltip", "cp-onswatch_tooltip"} {
		if core.FindByID(c, id) == nil {
			t.Errorf("child %q not declared by Build", id)
		}
	}

	if c.swatch == nil || c.swatch.ID() != "cp-onswatch" {
		t.Errorf("swatch = %v, want id cp-onswatch", c.swatch)
	}
	if c.label == nil || c.label.ID() != "cp-label" {
		t.Errorf("label = %v, want id cp-label", c.label)
	}
	if c.baseTip == nil || c.baseTip.ID() != "cp_tooltip" {
		t.Errorf("baseTip = %v, want id cp_tooltip", c.baseTip)
	}
	if c.onTip == nil || c.onTip.ID() != c.swatch.ID()+"_tooltip" {
		t.Errorf("onTip = %v, want id cp-onswatch_tooltip", c.onTip)
	}
	if core.FindByID(c, "cp_tooltip") != core.Widget(c.baseTip) || core.FindByID(c, "cp-onswatch_tooltip") != core.Widget(c.onTip) {
		t.Error("tooltip fields are not the widgets Build declared")
	}
}
