package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

func gridTestTheme(t *testing.T) {
	t.Helper()
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
}

func gridRowAt(rows []data.Row, key string) *data.Row {
	for i := range rows {
		if rows[i].Key == data.Key(key) {
			return &rows[i]
		}
	}
	return nil
}

func fitGridNode() *models.NodeJSON {
	return &models.NodeJSON{Type: "Container", ID: "kpi_grid", Props: map[string]interface{}{
		"layout": "Grid", "minCol": "space:55", "spacing": "space:4",
	}}
}

// liveGridWidget is a container wearing an auto-fit grid, laid out at w
// (its own padding is deducted from w by the layout).
func liveGridWidget(w int, cards int) *inputs.Container {
	c := inputs.NewContainer("kpi_grid")
	c.SetLayout(layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), 16, 16))
	for i := 0; i < cards; i++ {
		c.AddChild(inputs.NewLabel("l"+string(rune('a'+i)), "x"))
	}
	c.Layout(render.Rect{W: w, H: 600})
	return c
}

func TestGridInspectorFitRows(t *testing.T) {
	gridTestTheme(t)
	in := NewInspector()
	n := fitGridNode()
	in.SetSelection(n)
	rows := in.fieldsRows()
	mode := gridRowAt(rows, "grid:mode")
	if mode == nil {
		t.Fatal("no Columns row")
	}
	if bg, _ := mode.Cells[1].(*inputs.ButtonGroup); bg == nil || bg.Active() != 0 {
		t.Errorf("Columns control = %v, want Fit to width selected", mode.Cells[1])
	}
	if gridRowAt(rows, "grid:cols") != nil {
		t.Error("fit grid offers Column count")
	}
	for _, k := range []string{"grid:minCol", "grid:gap"} {
		if gridRowAt(rows, k) == nil {
			t.Fatalf("missing row %s", k)
		}
	}
	sf := gridRowAt(rows, "grid:minCol").Cells[1].(*inputs.SpaceField)
	if got := sf.SpaceValue(); got.Units != 55 || got.Raw {
		t.Errorf("Min column width seeded %+v, want ×55", got)
	}
	if got := core.FindByID(sf, "ip-grid-val-minCol_combo").(*inputs.ComboBox); got.Value() != "space:55" {
		t.Errorf("Min column width combo = %q", got.Value())
	}

	// A rung pick for Gap and Custom px picks for the minimum column.
	in.setGridSpace("spacing", theme.UnitsSpace(6))
	if n.Props["spacing"] != "space:6" {
		t.Errorf("spacing = %v, want space:6", n.Props["spacing"])
	}
	in.setGridSpace("minCol", theme.RawSpace(220))
	if n.Props["minCol"] != "space:55" {
		t.Errorf("Custom 220 stored %v, want space:55", n.Props["minCol"])
	}
	in.setGridSpace("minCol", theme.RawSpace(218))
	if n.Props["minCol"] != "218" {
		t.Errorf("Custom 218 stored %v, want 218", n.Props["minCol"])
	}

	// The real Custom px input publishes through the same path.
	sf = in.gridMinColCell().(*inputs.SpaceField)
	px := core.FindByID(sf, "ip-grid-val-minCol_px").(*inputs.NumberInput)
	px.SetValue(240)
	if n.Props["minCol"] != "space:60" {
		t.Errorf("Custom 240 via the px input stored %v, want space:60", n.Props["minCol"])
	}
}

func TestGridInspectorModeSwitch(t *testing.T) {
	gridTestTheme(t)
	in := NewInspector()
	n := fitGridNode()
	in.SetSelection(n)
	live := liveGridWidget(744, 6)
	in.SetLiveWidgetFor(func(string) core.Widget { return live })
	if got := live.LayoutEngine().(*layout.GridLayout).Columns(); got != 3 {
		t.Fatalf("live columns = %d, want 3", got)
	}
	in.setGridMode(false)
	if n.Props["cols"] != 3 {
		t.Errorf("Fixed wrote cols = %v, want 3", n.Props["cols"])
	}
	if _, ok := n.Props["minCol"]; ok {
		t.Error("Fixed left minCol behind")
	}
	rows := in.fieldsRows()
	if gridRowAt(rows, "grid:cols") == nil || gridRowAt(rows, "grid:minCol") != nil {
		t.Error("fixed grid rows: want Column count and no Min column width")
	}
	in.setGridMode(true)
	if n.Props["minCol"] != "space:55" {
		t.Errorf("Fit wrote minCol = %v, want space:55", n.Props["minCol"])
	}
	if _, ok := n.Props["cols"]; ok {
		t.Error("Fit left cols behind")
	}
}

func TestPickGridSeedsAutoFit(t *testing.T) {
	gridTestTheme(t)
	in := NewInspector()
	n := &models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{"layout": "Vertical"}}
	in.SetSelection(n)
	in.setProp("LayoutKind", "Grid")
	if n.Props["layout"] != "Grid" || n.Props["minCol"] != "space:55" || n.Props["spacing"] != "space:4" {
		t.Errorf("picked Grid props = %v", n.Props)
	}
	// A node that already chose a mode keeps it, and an authored gap stays.
	m := &models.NodeJSON{Type: "Container", ID: "d", Props: map[string]interface{}{"layout": "Vertical", "cols": 3, "spacing": "space:2"}}
	in.SetSelection(m)
	in.setProp("LayoutKind", "Grid")
	if _, ok := m.Props["minCol"]; ok || m.Props["cols"] != 3 || m.Props["spacing"] != "space:2" {
		t.Errorf("a fixed grid was reseeded: %v", m.Props)
	}
}

func TestGridChildSpanSegments(t *testing.T) {
	gridTestTheme(t)
	in := NewInspector()
	parent := fitGridNode()
	child := &models.NodeJSON{Type: "Card", ID: "k0"}
	in.SetGridParentFor(func(string) (*models.NodeJSON, int) { return parent, 3 })
	in.SetSelection(child)
	labels := sizingLabels(in)
	has := func(l string) bool {
		for _, x := range labels {
			if x == l {
				return true
			}
		}
		return false
	}
	if !has("Span") || has("Fixed Width") || has("Stretch H") || !has("Fixed Height") || !has("Stretch V") {
		t.Errorf("auto-fit child size rows = %v", labels)
	}
	bg := gridRowAt(in.sizingRows(), "size:span").Cells[1].(*inputs.ButtonGroup)
	var segs []string
	for _, c := range bg.Children() {
		if b, ok := c.(*inputs.Button); ok {
			segs = append(segs, b.Text)
		}
	}
	if len(segs) != 3 || segs[0] != "1" || segs[1] != "2" || segs[2] != "Full" {
		t.Fatalf("span segments = %v, want [1 2 Full]", segs)
	}
	bg.Select(2)
	hm, _ := child.Props["hints"].(map[string]interface{})
	if hm["span"] != -1 {
		t.Errorf("picking Full wrote %v, want -1", hm["span"])
	}
	bg = gridRowAt(in.sizingRows(), "size:span").Cells[1].(*inputs.ButtonGroup)
	if bg.Active() != 2 {
		t.Errorf("authored Full selects %d, want 2", bg.Active())
	}
	bg.Select(0)
	if _, ok := child.Props["hints"]; ok {
		t.Errorf("picking 1 left hints %v", child.Props["hints"])
	}

	// A child of a fixed grid shows today's rows and no Span.
	fixed := &models.NodeJSON{Type: "Container", ID: "f", Props: map[string]interface{}{"layout": "Grid", "cols": 2}}
	in.SetGridParentFor(func(string) (*models.NodeJSON, int) { return fixed, 2 })
	in.SetSelection(&models.NodeJSON{Type: "Card", ID: "k1"})
	labels = sizingLabels(in)
	if has("Span") || !has("Fixed Width") || !has("Stretch H") {
		t.Errorf("fixed-grid child size rows = %v", labels)
	}
}

func TestGridInspectorCaption(t *testing.T) {
	gridTestTheme(t)
	in := NewInspector()
	in.SetSelection(fitGridNode())
	live := liveGridWidget(744, 6) // the container's padding leaves 712 inner
	in.SetLiveWidgetFor(func(string) core.Widget { return live })
	sf := gridRowAt(in.fieldsRows(), "grid:minCol").Cells[1].(*inputs.SpaceField)
	if got := sf.HelperText(); got != "3 columns at 712 px" {
		t.Errorf("helper text = %q, want %q", got, "3 columns at 712 px")
	}
}
