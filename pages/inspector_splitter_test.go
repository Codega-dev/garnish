package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestSplitterControls_HidesRawRatioField confirms the raw Ratio float field is
// kept out of the generic inspector path — it's surfaced as the synthetic
// grid's Split row instead, so it must be skipped even though float64 fields
// normally show.
func TestSplitterControls_HidesRawRatioField(t *testing.T) {
	f := widgetschema.Field{Name: "Ratio", GoType: "float64"}
	if !shouldSkipInspectorField("Splitter", f) {
		t.Error("Splitter Ratio should be hidden from the generic field path (shown as the Split row)")
	}
	// It must stay visible for any other widget that happens to have a Ratio.
	if shouldSkipInspectorField("Container", f) {
		t.Error("Ratio should only be skipped for Splitter, not globally")
	}
}

// TestSplitterControls_RenderAllControls confirms the synthetic Splitter rows
// surface both pane-sizing controls the widget needs: the split row (an int
// percent) and the handle-size row (a float).
func TestSplitterControls_RenderAllControls(t *testing.T) {
	node := &models.NodeJSON{Type: "Splitter", Props: map[string]any{}}
	rows := syntheticPropRows(node, nil)
	split, ok := rowByKey(rows, "syn:split")
	if !ok || split.Field.Type != glimcat.FieldInt {
		t.Errorf("Splitter rows = %v, want syn:split FieldInt", rowKeys(rows))
	}
	handle, ok := rowByKey(rows, "syn:handle")
	if !ok || handle.Field.Type != glimcat.FieldFloat {
		t.Errorf("Splitter rows = %v, want syn:handle FieldFloat", rowKeys(rows))
	}
}

// TestSplitterControls_WriteProps confirms editing the rows writes the props
// that Emit round-trips (Ratio, HandleMult), so a designer can size the panes
// and have it persist — the original "stretch does nothing" gap.
func TestSplitterControls_WriteProps(t *testing.T) {
	node := &models.NodeJSON{Type: "Splitter", Props: map[string]any{}}
	changed := 0
	onChange := func() { changed++ }
	if applySyntheticEdit(node, inputs.PropertyEdited{Key: "syn:split", Value: 70}) {
		onChange()
	}
	if got, _ := node.Props["Ratio"].(float64); got < 0.69 || got > 0.71 {
		t.Errorf("Ratio prop = %v, want ~0.7 (the split row must write the split)", node.Props["Ratio"])
	}
	if applySyntheticEdit(node, inputs.PropertyEdited{Key: "syn:handle", Value: 3.0}) {
		onChange()
	}
	if got, _ := node.Props["HandleMult"].(float64); got < 2.99 || got > 3.01 {
		t.Errorf("HandleMult prop = %v, want 3", node.Props["HandleMult"])
	}
	if changed < 2 {
		t.Errorf("onChange fired %d times, want >= 2 (split + handle edits)", changed)
	}
}

// TestSplitterControls_PrefillsFromProps confirms the rows seed from the
// node's stored props (so reopening a sized splitter shows its real split, not
// the 50/50 default).
func TestSplitterControls_PrefillsFromProps(t *testing.T) {
	node := &models.NodeJSON{Type: "Splitter", Props: map[string]any{"Ratio": 0.25, "HandleMult": 2.5}}
	rows := syntheticPropRows(node, nil)
	split, ok := rowByKey(rows, "syn:split")
	if !ok {
		t.Fatal("no split row")
	}
	if got, _ := split.Value.(int); got != 25 {
		t.Errorf("split row seeded at %v, want 25 (must reflect the stored Ratio)", split.Value)
	}
	handle, ok := rowByKey(rows, "syn:handle")
	if !ok {
		t.Fatal("no handle row")
	}
	if got, _ := handle.Value.(float64); got != 2.5 {
		t.Errorf("handle row seeded at %v, want 2.5 (must reflect the stored HandleMult)", handle.Value)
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
