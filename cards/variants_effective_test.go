package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestVariants_AllTreeVariantsPopulate guards the empty-Fields regression: the
// effective values are computed ONCE per selection and cached (never from the
// Page/render path, where rebuilding a probe widget re-entered the live layout
// loop and blanked the table). Every Tree variant — including Embedded, which
// does the most work in SetVariant — must cache values and yield a full field set.
func TestVariants_AllTreeVariantsPopulate(t *testing.T) {
	for _, name := range []string{"Tree", "Table", "List", "Embedded"} {
		v := NewVariants()
		v.SetVariant("Tree", name)
		if len(v.effValues) == 0 {
			t.Errorf("variant %s: effValues not cached on selection", name)
		}
		if rows := v.fieldsRows(); len(rows) == 0 {
			t.Errorf("variant %s: fieldsRows returned no rows", name)
		}
	}
}

// TestVariants_TreeTableEffectiveValues guards the effective-value display for
// enum-bridge variants: the Tree "Table" variant carries only Variant=TreeTable,
// whose SetVariant flips SuppressHierarchy / HideRoot. The Fields table must show
// those effective values (true), mark them variant-controlled (Show off, since
// the variant owns them) — and never echo the circular Variant row. The
// geometry (RowH) and chrome (RowSeparator) are STYLE slots the variant opts in,
// so they live in the Style table, not the content Fields table.
func TestVariants_TreeTableEffectiveValues(t *testing.T) {
	v := NewVariants()
	v.SetVariant("Tree", "Table")

	rec := map[string]inputs.PropertyRow{}
	for _, r := range v.fieldsRows() {
		rec[strings.TrimPrefix(string(r.Key), "f:")] = r
	}

	if _, echoed := rec["Variant"]; echoed {
		t.Errorf("the Variant field row must be skipped (circular)")
	}
	sh, ok := rec["SuppressHierarchy"]
	if !ok {
		t.Fatal("expected a SuppressHierarchy row")
	}
	if sh.Value != true {
		t.Errorf("SuppressHierarchy value = %v, want true (effective, via SetVariant)", sh.Value)
	}
	if sh.Toggle == inputs.ToggleOn {
		t.Errorf("SuppressHierarchy Show = true, want false (variant-controlled)")
	}
	if hr := rec["HideRoot"]; hr.Value != true || hr.Toggle == inputs.ToggleOn {
		t.Errorf("HideRoot: got value=%v show=%v, want true/false", hr.Value, hr.Toggle == inputs.ToggleOn)
	}
	// RowPadV is a Space-multiple STYLE slot the Table variant opts in → it lives
	// in the Style table, never the content Fields table.
	if _, contentRow := rec["RowPadV"]; contentRow {
		t.Errorf("RowPadV is a style field and must not appear in the content Fields table")
	}
	styled := map[string]bool{}
	for _, r := range v.styleFieldRows(true) {
		styled[r.Label] = true
	}
	if !styled["Cell padding"] {
		t.Errorf("RowPadV (Cell padding) should be a surfaced Style row for the Table variant, got %v", styled)
	}
}
