package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// contentAndShown mirrors what fieldsRows hands the Show checkbox: the base's
// content field names in declared order, and the Show state each row renders.
func contentAndShown(base, variant string) ([]string, map[string]bool) {
	w, _ := catalog.Get(base)
	vr, _ := catalog.LookupVariant(base, variant)
	listed := map[string]bool{}
	for _, f := range vr.InspectorFields {
		listed[f] = true
	}
	eff := effectiveVariantValues(base, variant)
	var content []string
	for _, f := range w.AllFields() {
		if w.Group(f.Name) != "Style" {
			content = append(content, f.Name)
		}
	}
	contentFiltered := false
	for _, n := range content {
		if listed[n] {
			contentFiltered = true
			break
		}
	}
	shown := map[string]bool{}
	for _, f := range w.AllFields() {
		if w.Group(f.Name) == "Style" {
			continue
		}
		cur := f.Default
		if e, ok := eff[f.Name]; ok {
			cur = e
		}
		isShown := eff == nil || valuesEqual(cur, f.Default)
		if len(vr.InspectorFields) > 0 && contentFiltered {
			isShown = listed[f.Name]
		}
		shown[f.Name] = isShown
	}
	return content, shown
}

// A content Show toggle must leave the variant's STYLE opt-ins alone. Rebuilding
// InspectorFields from content names alone erased them, which emptied the
// inspector's Style section for that variant — and under DevEditGlimmerVariants
// wrote the erasure into glimmer's source, so it survived a restart.
func TestToggleVariantShow_PreservesStyleOptIns(t *testing.T) {
	content, shown := contentAndShown("Tree", "Table")
	vr, ok := catalog.LookupVariant("Tree", "Table")
	if !ok {
		t.Fatal("Tree/Table variant not registered")
	}
	styleBefore := []string{}
	isContent := map[string]bool{}
	for _, f := range content {
		isContent[f] = true
	}
	for _, f := range vr.InspectorFields {
		if !isContent[f] {
			styleBefore = append(styleBefore, f)
		}
	}
	if len(styleBefore) == 0 {
		t.Fatal("Tree/Table is expected to opt style fields in; test premise gone")
	}

	toggleVariantShow(&vr, "Deletable", false, content, shown)

	for _, want := range styleBefore {
		if !hasName(vr.InspectorFields, want) {
			t.Errorf("style opt-in %q was dropped by a CONTENT Show toggle: %v", want, vr.InspectorFields)
		}
	}
}

// The Show checkbox must round-trip: turning a row off then on again lands back
// on the list you started from, and turning the last row on must not collapse
// the list to nil. nil means "no list configured" — both readers then apply the
// hide-what-the-variant-controls heuristic, which is a DIFFERENT answer from
// "every content field is shown".
func TestToggleVariantShow_RoundTrips(t *testing.T) {
	content, shown := contentAndShown("Tree", "Tree")
	vr, _ := catalog.LookupVariant("Tree", "Tree")
	before := append([]string(nil), vr.InspectorFields...)

	toggleVariantShow(&vr, "HideRoot", true, content, shown)
	if len(vr.InspectorFields) == 0 {
		t.Fatal("showing the last hidden field collapsed the allow-list to nil; nil is not the same state as an explicit full list")
	}
	if !hasName(vr.InspectorFields, "HideRoot") {
		t.Errorf("HideRoot should be listed after showing it: %v", vr.InspectorFields)
	}

	shownAfter := map[string]bool{}
	for _, f := range vr.InspectorFields {
		shownAfter[f] = true
	}
	toggleVariantShow(&vr, "HideRoot", false, content, shownAfter)
	if len(vr.InspectorFields) != len(before) {
		t.Errorf("round-trip changed the list length: %v -> %v", before, vr.InspectorFields)
	}
	for _, f := range before {
		if !hasName(vr.InspectorFields, f) {
			t.Errorf("round-trip dropped %q: %v", f, vr.InspectorFields)
		}
	}
}

// The bug the user saw: unchecking Show for HideRoot in the Variants tab must
// actually hide it in an instance's inspector, and must leave every other row
// exactly as it was. Previously the toggle rewrote the whole list from the
// content names it could see, so HideRoot's absence was incidental — the style
// half was gone and the inspector fell back to the heuristic that shows it.
//
// Asserted against the fields the inspector surfaced BEFORE the toggle rather
// than a hard-coded list: which fields a variant surfaces is user-editable data
// (the Variants tab writes it back to glimmer source under DevEditGlimmerVariants),
// so naming them here would pin someone's in-flight edit.
func TestToggleVariantShow_HidingAFieldHidesItInTheInspector(t *testing.T) {
	content, shown := contentAndShown("Tree", "Tree")
	vr, _ := catalog.LookupVariant("Tree", "Tree")
	restore := vr
	t.Cleanup(func() { _ = catalog.TryRegisterBuiltinVariant(restore) })

	before := reproFieldNames(VariantFields("Tree", "Tree", effectiveVariantValues("Tree", "Tree")))

	// Hide whichever content field the inspector currently surfaces first — the
	// same gesture the user made on HideRoot, but independent of which fields
	// this variant happens to list today.
	target := ""
	for _, name := range before {
		if shown[name] {
			target = name
			break
		}
	}
	if target == "" {
		t.Fatalf("premise: the Tree variant should surface at least one content field, got %v", before)
	}

	toggleVariantShow(&vr, target, false, content, shown)
	if err := catalog.TryRegisterBuiltinVariant(vr); err != nil {
		t.Fatalf("re-register: %v", err)
	}

	after := reproFieldNames(VariantFields("Tree", "Tree", effectiveVariantValues("Tree", "Tree")))
	if hasName(after, target) {
		t.Errorf("%q was set to not-show in the Variants tab but the inspector still surfaces it: %v", target, after)
	}
	for _, was := range before {
		if was == target {
			continue
		}
		if !hasName(after, was) {
			t.Errorf("hiding %q also hid %q — a Show toggle must edit only its own row (before %v, after %v)", target, was, before, after)
		}
	}
}

// Two Show toggles in a row, with no source reload between them (the tab
// deliberately doesn't rebuild the row under the cursor), must both stick. The
// shared shownNow map is what carries the first click's result into the second:
// re-deriving it per click would re-apply the pre-first-click state and silently
// revert the earlier toggle.
func TestVariants_TwoShowTogglesBothStick(t *testing.T) {
	v := NewVariants()
	v.SetBase("Tree")
	v.duplicateCurrent()
	t.Cleanup(func() { catalog.UnregisterVariant("Tree", v.variantName) })

	rows := v.fieldsRows()
	uncheck := func(field string) {
		t.Helper()
		for _, r := range rows {
			if r.Record["Field"] != field {
				continue
			}
			cb, ok := r.Cells[0].(*inputs.Checkbox)
			if !ok {
				t.Fatalf("row %q leads with %T, want the Show checkbox", field, r.Cells[0])
			}
			if !cb.Selected[0] {
				t.Fatalf("premise: %q should start checked", field)
			}
			cb.Layout(render.Rect{X: 0, Y: 0, W: 40, H: 24})
			r, ok := cb.OptionRect(0)
			if !ok {
				r = cb.Bounds()
			}
			cb.OnMouseDown(&core.MouseEvent{
				Button: core.MouseButtonLeft,
				Pos:    render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2},
			})
			return
		}
		t.Fatalf("no row for %q among %d rows", field, len(rows))
	}

	uncheck("Deletable")
	uncheck("Editable")

	vr, _ := catalog.LookupVariant("Tree", v.variantName)
	for _, gone := range []string{"Deletable", "Editable"} {
		if hasName(vr.InspectorFields, gone) {
			t.Errorf("%q was unchecked but is still listed: %v", gone, vr.InspectorFields)
		}
	}
	if !hasName(vr.InspectorFields, "Selection") {
		t.Errorf("unrelated rows should be untouched: %v", vr.InspectorFields)
	}
	if !hasName(vr.InspectorFields, "RowPadV") {
		t.Errorf("the style half must survive a content toggle: %v", vr.InspectorFields)
	}
}
