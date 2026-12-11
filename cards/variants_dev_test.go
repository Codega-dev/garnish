package cards

import (
	"testing"

	"example.com/garnish/app/glimmervariantsrc"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Variants editor writes edits to glimmer source only through the
// writeStructuralFn seam. Stub it for the whole test binary so no test ever
// mutates the developer's real glimmer checkout; a test that wants to observe a
// write overrides the seam locally.
func init() {
	writeStructuralFn = func(glimmervariantsrc.StructuralEdit) error { return nil }
}

// withDevFlag sets DevEditGlimmerVariants for the duration of a test and restores
// it afterward (the flag is a package var hardcoded true in normal operation).
func withDevFlag(t *testing.T, val bool) {
	t.Helper()
	old := DevEditGlimmerVariants
	DevEditGlimmerVariants = val
	t.Cleanup(func() { DevEditGlimmerVariants = old })
}

// restoreBuiltin snapshots a built-in variant and re-registers the original on
// cleanup, so a test that edits it in memory doesn't leak into the shared
// catalog registry for the rest of the binary.
func restoreBuiltin(t *testing.T, base, name string) {
	t.Helper()
	orig, ok := catalog.LookupVariant(base, name)
	if !ok {
		t.Fatalf("no built-in %s/%s to snapshot", base, name)
	}
	t.Cleanup(func() { _ = catalog.TryRegisterBuiltinVariant(orig) })
}

// TestVariants_DevModeMakesBuiltinEditable: with the dev flag on, a built-in
// variant's FEATURE value cells become editable (an enum renders a ComboBox),
// where normally they are read-only Labels. DATA cells stay read-only even in
// dev mode — a variant cannot pin data, so there is no editable data cell.
func TestVariants_DevModeMakesBuiltinEditable(t *testing.T) {
	withDevFlag(t, true)
	v := NewVariants() // built-in Button/Filled
	if _, ok := valueCellOf(v, "Size").(*inputs.ComboBox); !ok {
		t.Errorf("dev mode should make a built-in feature cell editable (ComboBox), got %T", valueCellOf(v, "Size"))
	}
	if _, ok := valueCellOf(v, "Text").(*inputs.Label); !ok {
		t.Errorf("dev mode must not make a data cell editable, got %T", valueCellOf(v, "Text"))
	}
}

// TestVariants_DevEditPersistsStructural: editing a built-in field override in
// dev mode mutates the live registry (keeping BuiltIn) AND invokes the structural
// source writer with the whole override set rendered as Go source. (Style is a
// field override too now, so it rides the same structural write.)
func TestVariants_DevEditPersistsStructural(t *testing.T) {
	withDevFlag(t, true)
	restoreBuiltin(t, "Button", "Filled")

	var got glimmervariantsrc.StructuralEdit
	called := false
	old := writeStructuralFn
	writeStructuralFn = func(e glimmervariantsrc.StructuralEdit) error { got, called = e, true; return nil }
	t.Cleanup(func() { writeStructuralFn = old })

	v := NewVariants() // Button/Filled built-in
	v.editVariant(func(vr *catalog.Variant) { setVariantFieldOverride(vr, "FullWidth", true) })

	// Live registry updated, still a built-in.
	vr, _ := catalog.LookupVariant("Button", "Filled")
	if !vr.BuiltIn {
		t.Errorf("a dev edit must keep the variant BuiltIn, got BuiltIn=false")
	}
	foundLive := false
	for _, fo := range vr.FieldOverrides {
		if fo.Field == "FullWidth" && fo.Value == true {
			foundLive = true
		}
	}
	if !foundLive {
		t.Errorf("dev edit should record the override live, got %+v", vr.FieldOverrides)
	}

	// Source writer invoked with the rendered override.
	if !called {
		t.Fatal("expected the structural source writer to be called")
	}
	if got.Base != "Button" || got.Name != "Filled" {
		t.Errorf("unexpected edit target: %+v", got)
	}
	foundExpr := false
	for _, o := range got.Overrides {
		if o.Field == "FullWidth" && o.ValueExpr == "true" {
			foundExpr = true
		}
	}
	if !foundExpr {
		t.Errorf("expected FullWidth=true rendered in overrides, got %+v", got.Overrides)
	}
}
