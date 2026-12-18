package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// styleRowByKey returns the Style row keyed key.
func styleRowByKey(t *testing.T, in *Inspector, key string) inputs.PropertyRow {
	t.Helper()
	for _, r := range pageProps(in.StyleSource(), "").Items {
		if string(r.Key) == key {
			return r
		}
	}
	t.Fatalf("Style section has no row keyed %q (it pages %d rows)", key, len(pageProps(in.StyleSource(), "").Items))
	return inputs.PropertyRow{}
}

// TestInspectorFillGradientRow pins the Container FillGradient row end to
// end: the Style grid offers it (the variant opts it in, the row is editable —
// its theme.GradientValue Default is the type the GradientEditor writes — and
// its value cell is a GradientEditor seeded from the stored prop), an edit
// publishes a theme.GradientValue that lands in node.Props as its storage
// string, and a zero gradient removes the prop the way an unset colour does.
func TestInspectorFillGradientRow(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })

	in := NewInspector()
	box := &models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{"VariantName": "Filled"}}
	in.SetSelection(box)

	laid := styleRowByKey(t, in, "s:FillGradient")
	if laid.ReadOnly {
		t.Fatal("the FillGradient row is read-only; its Default should be the type the GradientEditor writes")
	}
	layOutInspector(in, 420, 900)
	cell, ok := core.FindByID(in, "ip-style-"+string(laid.Key)+"-val").(*inputs.GradientEditor)
	if !ok {
		t.Fatalf("the FillGradient value cell is %T, want an *inputs.GradientEditor",
			core.FindByID(in, "ip-style-"+string(laid.Key)+"-val"))
	}

	// The seeded editor shows the theme-derived gradient a fresh editor holds:
	// two stops (the Vertical shorthand, no Stops list).
	fresh := cell.Gradient()
	if len(fresh.Stops) != 0 || fresh.Start.A == 0 {
		t.Errorf("a fresh editor loaded %+v, want a two-stop gradient", fresh)
	}

	// The seeded editor shows the gradient the prop stores: the two-stop
	// shorthand, so the loaded stops are Start@0 / End@1.
	recipe := theme.GradientValue{
		Angle: 180,
		Stops: []theme.GradientStopValue{
			{Offset: 0, Color: theme.TokenColor(theme.ColorPrimary)},
			{Offset: 1, Color: theme.TokenColor(theme.ColorError)},
		},
	}
	in.SetSelection(&models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{
		"VariantName": "Filled", "FillGradient": recipe.String(),
	}})
	laid = styleRowByKey(t, in, "s:FillGradient")
	if gv, ok := laid.Value.(theme.GradientValue); !ok || gv.Angle != recipe.Angle || len(gv.Stops) != len(recipe.Stops) {
		t.Errorf("the row's value = %+v, want the stored gradient %+v", laid.Value, recipe)
	}
	layOutInspector(in, 420, 900)
	cell, ok = core.FindByID(in, "ip-style-"+string(laid.Key)+"-val").(*inputs.GradientEditor)
	if !ok {
		t.Fatalf("the FillGradient value cell is %T after a reselect, want an *inputs.GradientEditor",
			core.FindByID(in, "ip-style-"+string(laid.Key)+"-val"))
	}
	// The editor loaded the stored gradient: its two stop colours, in order
	// (a two-stop 180-degree gradient comes back as the vertical shorthand —
	// Start / End, no Stops list).
	loaded := cell.Gradient()
	want := recipe.Resolve(theme.Active().Tokens)
	if loaded.Start != want.Stops[0].Color || loaded.End != want.Stops[len(want.Stops)-1].Color {
		t.Errorf("the editor loaded %+v, want stops %+v", loaded, want.Stops)
	}

	// A published edit stores the gradient's String() under the prop key.
	node := &models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{"VariantName": "Filled"}}
	in.SetSelection(node)
	laid = styleRowByKey(t, in, "s:FillGradient")
	in.OnPropertyEdited(inputs.PropertyEdited{Key: laid.Key, Field: "FillGradient", Value: recipe})
	if got := node.Props["FillGradient"]; got != recipe.String() {
		t.Errorf("Props[\"FillGradient\"] = %v, want %q", got, recipe.String())
	}

	// A stored gradient reads back as the row's typed value.
	in.SetSelection(node)
	back := styleRowByKey(t, in, "s:FillGradient")
	if gv, ok := back.Value.(theme.GradientValue); !ok || gv.String() != recipe.String() {
		t.Errorf("the reselected row's value = %v, want the stored %q", back.Value, recipe.String())
	}

	// The zero gradient removes the prop: an unset fill stores nothing.
	in.OnPropertyEdited(inputs.PropertyEdited{Key: back.Key, Field: "FillGradient", Value: theme.GradientValue{}})
	if got, ok := node.Props["FillGradient"]; ok {
		t.Errorf("the zero gradient should remove the prop, got %v", got)
	}
}

// TestInspectorGridValueFillGradient covers both directions of the prop form
// directly: a stored string seeds the row's typed value (a string that does
// not parse reads as the zero gradient) and an edit maps back to its String(),
// the zero value refusing the edit so the prop is removed.
func TestInspectorGridValueFillGradient(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })

	spec := catalog.FieldSpec{Name: "FillGradient", Label: "Fill gradient", Type: catalog.FieldGradient, Default: theme.GradientValue{}}
	var sf widgetschema.Field // Container's schema declares no FillGradient; the row does not need one

	fade := theme.GradientValue{
		Angle: 90,
		Stops: []theme.GradientStopValue{
			{Offset: 0, Color: theme.TokenColor(theme.ColorSurface), Opacity: 1},
			{Offset: 1, Color: theme.TokenColor(theme.ColorSurface), Opacity: theme.OpacityTransparent},
		},
	}
	if got, ok := gridValue(spec, sf, fade.String()).(theme.GradientValue); !ok || !reflect.DeepEqual(got, fade) {
		t.Errorf("gridValue(%q) = %v, want %+v", fade.String(), got, fade)
	}
	if got := gridValue(spec, sf, fade); !reflect.DeepEqual(got, fade) {
		t.Errorf("gridValue of a typed GradientValue = %v, want it to pass through", got)
	}
	if got := gridValue(spec, sf, "not a gradient"); !reflect.DeepEqual(got, theme.GradientValue{}) {
		t.Errorf("gridValue of an unparseable string = %v, want the zero gradient", got)
	}

	if got, ok := propValue(spec, sf, fade); !ok || got != fade.String() {
		t.Errorf("propValue = %v, %v; want %q, true", got, ok, fade.String())
	}
	if _, ok := propValue(spec, sf, theme.GradientValue{}); ok {
		t.Error("propValue accepted the zero gradient; want it refused so the prop is removed")
	}
	if _, ok := propValue(spec, sf, theme.ColorValue{}); ok {
		t.Error("propValue accepted a ColorValue on a gradient row; want it refused")
	}
}
