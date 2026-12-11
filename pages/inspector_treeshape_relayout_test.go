package pages

import (
	"testing"

	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestTreeLevel_AddRowRelayoutsInPlace is the regression for the inspector's
// "+ Add row" button rendering clipped at the panel edge: clicking it rebuilds
// the tree-shape level in place, and ClearChildren/AddChild only mark for
// repaint without re-arranging -- so without an explicit relayout the new rows
// and the trailing add button keep stale (zero) bounds until the next full
// layout.
func TestTreeLevel_AddRowRelayoutsInPlace(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	store := []interface{}{map[string]interface{}{"Name": "a"}}
	ctx := treeLevelCtx{
		idPrefix: "test_ts_rows",
		label:    "Rows",
		element:  []widgetschema.Field{{Name: "Name", GoType: "string"}},
		get:      func() []interface{} { return store },
		set:      func(v []interface{}) { store = v },
	}
	box := renderTreeLevel(ctx)
	box.Measure(render.Constraints{MaxW: 300})
	box.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 1000})

	raw := core.FindByID(box, "test_ts_rows_add")
	add, ok := raw.(*inputs.Button)
	if !ok || add == nil {
		t.Fatalf("add button test_ts_rows_add not found (got %T)", raw)
	}
	add.TriggerClick()

	// No further layout calls: the in-place rebuild must have arranged the
	// new children itself.
	raw = core.FindByID(box, "test_ts_rows_add")
	add2, ok := raw.(*inputs.Button)
	if !ok || add2 == nil {
		t.Fatalf("add button missing after rebuild (got %T)", raw)
	}
	if b := add2.Bounds(); b.H <= 0 || b.W <= 0 {
		t.Errorf("add button has stale bounds after in-place rebuild: %+v", b)
	}
	if len(store) != 2 {
		t.Fatalf("add did not append a row (store len %d)", len(store))
	}
	raw = core.FindByID(box, "test_ts_rows_row_1")
	if raw == nil {
		t.Fatalf("new row test_ts_rows_row_1 not found after rebuild")
	}
	if b := raw.Bounds(); b.H <= 0 {
		t.Errorf("new row has stale bounds after in-place rebuild: %+v", b)
	}
	if ab, bb := add2.Bounds(), box.Bounds(); ab.Y+ab.H > bb.Y+bb.H {
		t.Errorf("add button overflows its level bottom: button %+v box %+v", ab, bb)
	}
}
