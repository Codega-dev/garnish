package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestTreeStrataVariantRegistered guards the mci-owned Strata variant: it
// must be listed for the Tree base and apply the strata-matrix shape — the
// TreeTable hierarchy config plus the frameless flat-header chrome, the
// dashed rounded cell chips in the Error tone, and the compact gapped rows.
func TestTreeStrataVariantRegistered(t *testing.T) {
	found := false
	for _, name := range catalog.Variants("Tree") {
		if name == "Strata" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Tree variants %v do not include mci-owned Strata", catalog.Variants("Tree"))
	}
	tt := inputs.NewTree("strata-probe")
	if err := catalog.ApplyVariant(tt, "Tree", "Strata"); err != nil {
		t.Fatalf("ApplyVariant(Tree, Strata): %v", err)
	}
	if tt.Variant() != inputs.TreeTable {
		t.Errorf("Variant() = %v, want TreeTable (flat multi-column)", tt.Variant())
	}
	if !tt.SuppressHierarchy || !tt.HideRoot {
		t.Errorf("SuppressHierarchy=%v HideRoot=%v, want true/true (via TreeTable)", tt.SuppressHierarchy, tt.HideRoot)
	}
	if !tt.FlatHeader {
		t.Errorf("FlatHeader = false, want true (borderless strata header)")
	}
	if !tt.SuppressHeaderRule {
		t.Errorf("SuppressHeaderRule = false, want true (pure titles, no rule)")
	}
	if !tt.Frameless {
		t.Errorf("Frameless = false, want true (titles on the page surface)")
	}
	if !tt.StickyHeader {
		t.Errorf("StickyHeader = false, want true")
	}
	if tt.RowSeparator != inputs.RowNone {
		t.Errorf("RowSeparator = %v, want RowNone (chips carry the separation, not rules)", tt.RowSeparator)
	}
	if tt.ColumnDividers {
		t.Errorf("ColumnDividers = true, want false")
	}
	if tt.Shape() != render.Soft {
		t.Errorf("Shape() = %v, want Soft (rounded chips)", tt.Shape())
	}
	if tt.CellBorder != inputs.CellBorderDashed {
		t.Errorf("CellBorder = %v, want CellBorderDashed", tt.CellBorder)
	}
	if tt.CellBorderColor != theme.TokenColor(theme.ColorError) {
		t.Errorf("CellBorderColor = %v, want Error token", tt.CellBorderColor)
	}
	if tt.CellGap != 1 {
		t.Errorf("CellGap = %d, want 1 (discrete chips)", tt.CellGap)
	}
	if tt.RowPadV != 2 {
		t.Errorf("RowPadV = %d, want 2 (compact strata rows)", tt.RowPadV)
	}
}

// TestTreeStrataBandPalette guards the ChildRules wash palette: the band
// fills hosts read by tag, so control-driven thresholds keep their DECISION
// in code while the WASHES live in the mci-owned variant as retunable data.
func TestTreeStrataBandPalette(t *testing.T) {
	v, ok := catalog.LookupVariant("Tree", "Strata")
	if !ok {
		t.Fatalf("LookupVariant(Tree, Strata) not found")
	}
	want := map[string]theme.ColorToken{
		"under": theme.ColorErrorContainer,
		"over":  theme.ColorWarningContainer,
		"total": theme.ColorErrorContainer,
	}
	byTag := map[string]catalog.CondRule{}
	for _, r := range v.ChildRules {
		byTag[r.Tag] = r
	}
	for tag, tok := range want {
		r, ok := byTag[tag]
		if !ok {
			t.Errorf("Strata palette missing tag %q (have %v)", tag, v.ChildRules)
			continue
		}
		if r.Fill != theme.TokenColor(tok) {
			t.Errorf("tag %q fill = %v, want token %v", tag, r.Fill, tok)
		}
		if r.Opacity != 0.65 {
			t.Errorf("tag %q opacity = %v, want 0.65 (strataWashOpacity)", tag, r.Opacity)
		}
	}
}

// TestTreeStrataSurvivesProjectSwitch guards file-owner lifecycle: Strata is
// mci-owned, so a project switch (UnregisterOwner called with the previous
// project's own owner tag) must never wipe it, and the project variants file
// (per-owner persist) must never claim it.
func TestTreeStrataSurvivesProjectSwitch(t *testing.T) {
	v, ok := catalog.LookupVariant("Tree", "Strata")
	if !ok {
		t.Fatalf("LookupVariant(Tree, Strata) not found")
	}
	if v.Owner != "mci" {
		t.Fatalf("Strata Owner = %q, want mci (plugin-owned extension of Tree)", v.Owner)
	}
	catalog.UnregisterOwner("project:/tmp/nowhere")
	found := false
	for _, name := range catalog.Variants("Tree") {
		if name == "Strata" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Strata missing after UnregisterOwner(previous project) (owner set wiped by a differently-owned unregister)")
	}
	for _, cv := range catalog.OwnerVariants("project:/tmp/nowhere") {
		if cv.Base == "Tree" && cv.Name == "Strata" {
			t.Fatalf("Strata in a project's owner set (would persist a plugin variant per-project)")
		}
	}
}
