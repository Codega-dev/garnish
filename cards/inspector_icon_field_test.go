package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestLabelIconsAreOrdinaryFields: a Label's icon and its position are not a
// hand-built inspector section any more. Both slots are catalog fields, so they
// reach the inspector through the same list every other property does, a
// variant can pin them with a FieldOverride, and a variant's Show list can hide
// them. The position is expressed by WHICH slot carries the name — the same two
// fields Button (a Label embedder) has always surfaced — rather than by a
// separate Leading/Trailing switch bolted on beside the field table.
func TestLabelIconsAreOrdinaryFields(t *testing.T) {
	fields := VariantFields("Label", "", nil)
	byName := map[string]InspectorField{}
	for _, f := range fields {
		byName[f.Name] = f
	}
	for name, wantLabel := range map[string]string{
		"IconName":    "Start icon",
		"EndIconName": "End icon",
	} {
		f, ok := byName[name]
		if !ok {
			t.Fatalf("Label inspector fields lack %s; got %v", name, fieldNames(fields))
		}
		if f.Label != wantLabel {
			t.Errorf("%s label = %q, want %q", name, f.Label, wantLabel)
		}
		if f.Type != catalog.FieldIcon {
			t.Errorf("%s type = %v, want catalog.FieldIcon", name, f.Type)
		}
		if f.Group != "Fields" {
			t.Errorf("%s should be a data field (Fields group), got %q", name, f.Group)
		}
	}
}

// TestIconPickerCellOffersOnlyResolvableNames: the icon editor lists the clear
// sentinel plus the names the ACTIVE THEME resolves, so a picked name always
// paints something. A picker fed from some other icon set can offer a glyph the
// widget's provider has never heard of, which renders blank with no error.
func TestIconPickerCellOffersOnlyResolvableNames(t *testing.T) {
	opts := iconNameOptions()
	if len(opts) < 2 {
		t.Fatalf("icon options should carry the sentinel plus the theme's names, got %v", opts)
	}
	if opts[0] != iconNone {
		t.Errorf("first option = %q, want the clear sentinel %q", opts[0], iconNone)
	}
	found := false
	for _, o := range opts[1:] {
		if o == "home" {
			found = true
		}
		if o == iconNone {
			t.Errorf("the clear sentinel appears twice in %v", opts)
		}
	}
	if !found {
		t.Errorf("expected a well-known theme icon (home) among %d options", len(opts))
	}

	cb := iconPickerCell("cell", "home", 120, func(string) {})
	if cb.ComboVariant() != inputs.ComboAutocomplete {
		t.Errorf("icon cell should filter as you type over a long name list, got variant %v", cb.ComboVariant())
	}
}
