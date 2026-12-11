package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
)

// TestInspector_CurrentVariantResolution: the combo pre-selection resolves the
// variant a node is using through three tiers — explicit VariantName, a legacy
// Props["Variant"] enum const, then the widget's intrinsic default — so it always
// reflects what the widget renders with.
func TestInspector_CurrentVariantResolution(t *testing.T) {
	in := NewInspector()

	in.node = &models.NodeJSON{Type: "Button", Props: map[string]interface{}{"VariantName": "Outlined"}}
	if got := in.currentVariantName(); got != "Outlined" {
		t.Errorf("explicit VariantName: got %q, want Outlined", got)
	}

	in.node = &models.NodeJSON{Type: "Button", Props: map[string]interface{}{"Variant": "ButtonOutlined"}}
	if got := in.currentVariantName(); got != "Outlined" {
		t.Errorf("legacy Props[\"Variant\"] enum: got %q, want Outlined", got)
	}

	// Unpinned (a freshly-dropped widget) falls back to the widget's default
	// variant rather than reading as unset.
	in.node = &models.NodeJSON{Type: "Button", Props: map[string]interface{}{}}
	if got := in.currentVariantName(); got != "Text" {
		t.Errorf("unpinned Button: got %q, want the default Text", got)
	}
}

// TestInspector_ComboPreselectsCurrentVariant: SetSelection pre-selects the
// variant combo to the node's current variant.
func TestInspector_ComboPreselectsCurrentVariant(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{"VariantName": "Outlined"}})
	if in.variantCombo == nil {
		t.Fatal("variant combo not resolved in wire()")
	}
	infos := catalog.VariantsInfo("Button")
	sel := in.variantCombo.Selected
	if sel < 0 || sel >= len(infos) || infos[sel].Name != "Outlined" {
		t.Errorf("combo should pre-select Outlined; Selected=%d, infos=%v", sel, infos)
	}
}
