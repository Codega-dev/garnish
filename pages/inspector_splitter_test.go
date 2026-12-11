package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// findFirst returns the first widget of type T in ws, or the zero value + false.
func findFirst[T any](ws []core.Widget) (T, bool) {
	for _, w := range ws {
		if t, ok := w.(T); ok {
			return t, true
		}
	}
	var zero T
	return zero, false
}

// TestSplitterControls_HidesRawRatioField confirms the raw Ratio float field is
// kept out of the generic inspector path — it's surfaced as the split-position
// slider instead, so it must be skipped even though float64 fields normally show.
func TestSplitterControls_HidesRawRatioField(t *testing.T) {
	f := widgetschema.Field{Name: "Ratio", GoType: "float64"}
	if !shouldSkipInspectorField("Splitter", f) {
		t.Error("Splitter Ratio should be hidden from the generic field path (shown as the split slider)")
	}
	// It must stay visible for any other widget that happens to have a Ratio.
	if shouldSkipInspectorField("Container", f) {
		t.Error("Ratio should only be skipped for Splitter, not globally")
	}
}

// TestSplitterControls_RenderAllControls confirms the synthetic Splitter section
// surfaces both pane-sizing controls the widget needs: the split slider and the
// handle-size field.
func TestSplitterControls_RenderAllControls(t *testing.T) {
	node := &models.NodeJSON{Type: "Splitter", Props: map[string]any{}}
	ws := buildSplitterControls(node, nil, func() {})
	if _, ok := findFirst[*inputs.Slider](ws); !ok {
		t.Error("Splitter inspector missing the split-position slider")
	}
	if _, ok := findFirst[*inputs.NumberInput](ws); !ok {
		t.Error("Splitter inspector missing the handle-size field")
	}
}

// TestSplitterControls_WriteProps confirms editing the controls writes the props
// that Emit round-trips (Ratio, HandleMult), so a designer can size the panes and
// have it persist — the original "stretch does nothing" gap.
func TestSplitterControls_WriteProps(t *testing.T) {
	node := &models.NodeJSON{Type: "Splitter", Props: map[string]any{}}
	changed := 0
	ws := buildSplitterControls(node, nil, func() { changed++ })

	slider, ok := findFirst[*inputs.Slider](ws)
	if !ok {
		t.Fatal("no slider")
	}
	slider.SetValue(0.7) // from the 0.5 default → a real change
	if got, _ := node.Props["Ratio"].(float64); got < 0.69 || got > 0.71 {
		t.Errorf("Ratio prop = %v, want ~0.7 (the slider must write the split)", node.Props["Ratio"])
	}

	handle, ok := findFirst[*inputs.NumberInput](ws)
	if !ok {
		t.Fatal("no handle field")
	}
	handle.SetValue(3)
	if got, _ := node.Props["HandleMult"].(float64); got < 2.99 || got > 3.01 {
		t.Errorf("HandleMult prop = %v, want 3", node.Props["HandleMult"])
	}
	if changed < 2 {
		t.Errorf("onChange fired %d times, want >= 2 (slider + handle edits)", changed)
	}
}

// TestSplitterControls_PrefillsFromProps confirms the slider seeds from the
// node's stored Ratio (so reopening a sized splitter shows its real split, not
// the 50/50 default).
func TestSplitterControls_PrefillsFromProps(t *testing.T) {
	node := &models.NodeJSON{Type: "Splitter", Props: map[string]any{"Ratio": 0.25, "HandleMult": 2.5}}
	ws := buildSplitterControls(node, nil, func() {})
	slider, _ := findFirst[*inputs.Slider](ws)
	if slider.Value() != 0.25 {
		t.Errorf("slider seeded at %v, want 0.25 (must reflect the stored Ratio)", slider.Value())
	}
}

// TestSplitterSplitLabel covers the percentage readout formatting.
func TestSplitterSplitLabel(t *testing.T) {
	cases := map[float64]string{
		0.5: "First 50%  ·  Second 50%",
		0.6: "First 60%  ·  Second 40%",
		0.0: "First 0%  ·  Second 100%",
		1.0: "First 100%  ·  Second 0%",
	}
	for ratio, want := range cases {
		if got := splitterSplitLabel(ratio); got != want {
			t.Errorf("splitterSplitLabel(%v) = %q, want %q", ratio, got, want)
		}
	}
}
