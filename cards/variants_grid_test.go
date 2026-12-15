package cards

import (
	"slices"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestVariants_FieldsGridRowsFollowTheVariant: the Fields grid materializes
// one row per content field of the selected variant, and re-pages to the new
// set (or none) when the selection changes.
func TestVariants_FieldsGridRowsFollowTheVariant(t *testing.T) {
	useLightTheme()
	v := NewVariants() // Button / Filled
	layout := func() { v.Layout(render.Rect{W: 440, H: 4000}) }
	gridKeys := func(prefix string) []string {
		ids := collectChildIDs(v)
		var keys []string
		for _, r := range pageProps(v.FieldsSource(), "").Items {
			k := string(r.Key)
			if ids[prefix+"-"+k+"-name"] {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		return keys
	}
	rowKeys := func() []string {
		var keys []string
		for _, r := range pageProps(v.FieldsSource(), "").Items {
			keys = append(keys, string(r.Key))
		}
		slices.Sort(keys)
		return keys
	}

	// Several: every source row is a grid row.
	layout()
	got, want := gridKeys("FieldsGrid"), rowKeys()
	if !slices.Equal(got, want) {
		t.Fatalf("Fields grid rows = %v, want the source's %v", got, want)
	}
	if !slices.Contains(got, "f:Size") {
		t.Errorf("Fields grid rows %v should include f:Size", got)
	}
	ids := collectChildIDs(v)
	for _, id := range []string{"FieldsGrid-f:Size-toggle", "FieldsGrid-f:Size-val"} {
		if !ids[id] {
			t.Errorf("Fields grid is missing %q", id)
		}
	}

	// Fewer: another base re-pages to its own (smaller) set.
	buttonRows := len(want)
	v.SetBase("Separator")
	if sepRows := len(pageProps(v.FieldsSource(), "").Items); sepRows >= buttonRows {
		t.Fatalf("premise: Separator has %d content fields, want fewer than Button's %d", sepRows, buttonRows)
	}
	layout()
	got, want = gridKeys("FieldsGrid"), rowKeys()
	if !slices.Equal(got, want) {
		t.Fatalf("Fields grid rows after SetBase = %v, want the source's %v", got, want)
	}
	if collectChildIDs(v)["FieldsGrid-f:Size-name"] {
		t.Errorf("f:Size is not a Separator field but its row is still materialized")
	}

	// None: an unknown widget re-pages to no rows.
	v.SetVariant("NoSuchWidget", "x")
	layout()
	for id := range collectChildIDs(v) {
		if strings.HasPrefix(id, "FieldsGrid-f:") || strings.HasPrefix(id, "FieldsGrid-cf:") {
			t.Errorf("unexpected row %q for an unknown widget", id)
		}
	}
}

// TestVariants_FieldsGridEditCommitsWithoutReload: a value edit writes the
// override and never reloads; adding a condition is structural, reloads, and
// the field's row then expands.
func TestVariants_FieldsGridEditCommitsWithoutReload(t *testing.T) {
	useLightTheme()
	v := NewVariants()
	v.duplicateCurrent()
	t.Cleanup(func() { catalog.UnregisterVariant("Button", v.variantName) })
	reloads := 0
	unsub := v.FieldsSource().Changes().Subscribe(func(c data.Change[inputs.PropertyRow]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()

	spec, _ := catalog.FieldSpecFor("Button", "Size")
	opts := spec.Options
	v.OnFieldsGridEdited(inputs.PropertyEdited{Key: "f:Size", Field: "Size", Value: opts[2].Value})
	vr, _ := catalog.LookupVariant("Button", v.variantName)
	found := false
	for _, fo := range vr.FieldOverrides {
		if fo.Field == "Size" && fo.Value == opts[2].Value {
			found = true
		}
	}
	if !found {
		t.Errorf("Size override not written: %+v", vr.FieldOverrides)
	}
	if reloads != 0 {
		t.Errorf("an edit reloaded the source %d times, want 0", reloads)
	}

	// A custom Tree variant: Row fill is a per-row field, so the add action
	// creates a condition, reloads, and the style row expands.
	v.SetBase("Tree")
	v.duplicateCurrent()
	t.Cleanup(func() { catalog.UnregisterVariant("Tree", v.variantName) })
	reloads = 0
	v.OnFieldsGridAction(inputs.PropertyActionEvent{Key: "sf:RowFill", Action: condActionAdd})
	vr, _ = catalog.LookupVariant("Tree", v.variantName)
	if n := len(vr.FieldConditionals["RowFill"]); n != 1 {
		t.Fatalf("RowFill conditions = %d, want 1", n)
	}
	if reloads != 1 {
		t.Errorf("adding a condition reloaded %d times, want 1", reloads)
	}
	var styleRow inputs.PropertyRow
	for _, r := range pageProps(v.StyleSource(), "").Items {
		if r.Key == "sf:RowFill" {
			styleRow = r
		}
	}
	if !styleRow.HasKids {
		t.Errorf("the RowFill style row should expand after adding a condition, got %+v", styleRow)
	}
}

// TestRenderOverrideValue_GridEnumValue: the grid publishes an enum option's
// concrete Go value, and the source renderer resolves it back to the
// package-qualified const name.
func TestRenderOverrideValue_GridEnumValue(t *testing.T) {
	spec, _ := catalog.FieldSpecFor("Button", "Size")
	for _, o := range spec.Options {
		got, ok := renderOverrideValue("Button", widgetschemaFieldsFor("Button")["Size"], o.Value)
		if !ok {
			t.Errorf("renderOverrideValue(%v) refused a grid enum value", o.Value)
			continue
		}
		if want := "theme.ButtonSize" + o.Label; got != want {
			t.Errorf("renderOverrideValue(%v) = %q, want %q", o.Value, got, want)
		}
	}
}
