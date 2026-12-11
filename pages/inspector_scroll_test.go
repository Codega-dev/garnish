package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestScrollControl_HidesRawOverflowFields confirms the raw OverflowX/OverflowY
// enum fields are kept out of the inspector (they're surfaced via the synthetic
// Scroll control instead). The skip must win even though they're enums, which
// shouldSkipInspectorField otherwise keeps.
func TestScrollControl_HidesRawOverflowFields(t *testing.T) {
	for _, name := range []string{"OverflowX", "OverflowY"} {
		f := widgetschema.Field{
			Name:        name,
			GoType:      "inputs.Overflow",
			EnumOptions: []widgetschema.EnumOption{{Name: "OverflowVisible"}, {Name: "OverflowAuto"}},
		}
		if !shouldSkipInspectorField("Container", f) {
			t.Errorf("%s should be hidden from the inspector (surfaced via the Scroll control)", name)
		}
	}
}

// TestScrollControl_ReadsOverflowProps confirms the Scroll combo pre-selects
// the option matching the node's OverflowX/OverflowY props — the round-tripped
// representation, unchanged by this feature.
func TestScrollControl_ReadsOverflowProps(t *testing.T) {
	cases := []struct {
		name string
		px   string
		py   string
		want int
	}{
		{"none", "", "", scrollNone},
		{"vertical", "", "OverflowAuto", scrollVertical},
		{"horizontal", "OverflowAuto", "", scrollHorizontal},
		{"both", "OverflowAuto", "OverflowAuto", scrollBoth},
		{"always-scroll-counts", "", "OverflowScroll", scrollVertical},
		{"hidden-is-not-scroll", "", "OverflowHidden", scrollNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			node := &models.NodeJSON{Type: "Container", Props: map[string]any{}}
			if c.px != "" {
				node.Props["OverflowX"] = c.px
			}
			if c.py != "" {
				node.Props["OverflowY"] = c.py
			}
			if got := scrollChoiceFor(node, nil); got != c.want {
				t.Errorf("scrollChoiceFor = %d, want %d", got, c.want)
			}
		})
	}
}

// TestScrollChoiceReadsEffectiveMode confirms the Scroll combo reads the live
// widget's effective modes, not just the round-tripped props: a fixed-height
// container with no explicit Overflow derives a scroll on that axis, so it
// reads as Vertical even though no prop is set.
func TestScrollChoiceReadsEffectiveMode(t *testing.T) {
	fixed := inputs.NewContainer("fixed")
	fixed.SetFixedSize(0, 100)
	if got := scrollChoiceFor(&models.NodeJSON{Type: "Container", Props: map[string]any{}}, fixed); got != scrollVertical {
		t.Errorf("scrollChoiceFor on a fixed-height container = %d, want %d (vertical)", got, scrollVertical)
	}
}

// TestScrollControl_WritesOverflowProps confirms picking an axis writes the
// OverflowX/OverflowY props (Auto on the chosen axis, the prop cleared back to
// the Visible default on the other) — so gowrite emits exactly the same
// `c.OverflowY = inputs.OverflowAuto` it always did.
func TestScrollControl_WritesOverflowProps(t *testing.T) {
	node := &models.NodeJSON{Type: "Container", Props: map[string]any{"OverflowY": "OverflowAuto"}}
	applyScrollChoice(node, scrollHorizontal)
	if got := node.Props["OverflowX"]; got != "OverflowAuto" {
		t.Errorf("OverflowX = %v, want OverflowAuto", got)
	}
	if _, present := node.Props["OverflowY"]; present {
		t.Errorf("OverflowY should be cleared (Visible default), still present: %v", node.Props["OverflowY"])
	}
	applyScrollChoice(node, scrollNone)
	if _, present := node.Props["OverflowX"]; present {
		t.Errorf("OverflowX should be cleared for None, still present")
	}
}

// TestScrollNoneOnFixedAxisWritesHidden confirms picking None on an
// author-fixed axis writes OverflowHidden (clip without a bar) rather than
// clearing the prop: on a fixed axis the unset default would derive a scroll,
// so the author's "none" has to pin it to Hidden to hold.
func TestScrollNoneOnFixedAxisWritesHidden(t *testing.T) {
	node := &models.NodeJSON{Type: "Container", Props: map[string]any{
		"hints": map[string]interface{}{"fixedH": 100},
	}}
	applyScrollChoice(node, scrollNone)
	if got := node.Props["OverflowY"]; got != "OverflowHidden" {
		t.Errorf("OverflowY = %v, want OverflowHidden (fixed axis clips)", got)
	}
	if _, present := node.Props["OverflowX"]; present {
		t.Errorf("OverflowX is not fixed, should be cleared for None, got %v", node.Props["OverflowX"])
	}
}
