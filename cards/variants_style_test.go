package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// A non-theme-kind widget (FAB; Alert was the original subject until glimmer
// retired it) exposes its style as ColorValue/DimValue FIELDS. The Variants editor's Style table must enumerate those fields with
// live ColorField editors (not the dead StyleLayer path), and the Fields table
// must not duplicate them.
func TestVariants_FieldStyledWidgetStyleTableEditsFields(t *testing.T) {
	prev := DevEditGlimmerVariants
	DevEditGlimmerVariants = true // exercise the owned/editable path for a built-in
	defer func() { DevEditGlimmerVariants = prev }()

	v := NewVariants()
	v.SetBase("FAB")

	wantRows := map[string]bool{
		// FAB's catalog declares three style fields: two colours and a dim.
		"sf:Fill": false, "sf:TextColor": false, "sf:Elevation": false,
	}
	colorFieldCells, showCheckboxes := 0, 0
	for _, r := range v.styleRows() {
		if _, ok := wantRows[string(r.Key)]; ok {
			wantRows[string(r.Key)] = true
		}
		if len(r.Cells) != 3 {
			continue
		}
		// Cell 0 is the Show checkbox (inspector allow-list toggle).
		if _, ok := r.Cells[0].(*inputs.Checkbox); ok {
			showCheckboxes++
		}
		if _, ok := r.Cells[2].(*inputs.ColorField); ok {
			colorFieldCells++
			// Fill/TextColor are explicitly opted into every FAB variant's
			// InspectorFields, so they read Show checked here — opt-in means
			// surfaced, not default-hidden.
			if set, _ := r.Record["Set"].(bool); !set && (r.Key == "sf:Fill" || r.Key == "sf:TextColor") {
				t.Errorf("colour field %q: opted into the variant's InspectorFields, want Show checked", r.Key)
			}
		}
	}
	for key, seen := range wantRows {
		if !seen {
			t.Errorf("Style table missing style-field row %q", key)
		}
	}
	if colorFieldCells < 2 {
		t.Errorf("Style table: want >=2 ColorField value cells (Fill/TextColor), got %d", colorFieldCells)
	}
	if showCheckboxes < 3 {
		t.Errorf("Style table: want a Show checkbox on every style row, got %d", showCheckboxes)
	}

	// The Fields table must not also carry the style fields (no duplication).
	for _, r := range v.fieldsRows() {
		switch string(r.Key) {
		case "f:Fill", "f:TextColor", "f:BorderColor", "f:BorderWidth", "f:Elevation":
			t.Errorf("Fields table should not include style field %q (it belongs to the Style table)", r.Key)
		}
	}
}
