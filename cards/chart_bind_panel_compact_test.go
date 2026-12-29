package cards_test

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/cards"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// chartPanel builds a seeded chart panel over a pluginHealth-bound dataset.
// It mirrors the in-package chartPanel helper (which an external test cannot
// call): the compact regression needs the seeded SeriesSpec with its
// aggregates and frame columns, not the helper itself.
func chartPanel(t *testing.T) (*cards.ChartBindPanel, **models.Dataset) {
	t.Helper()
	ds := &models.Dataset{Name: "t", Target: "t", Op: ops.TableQuery{Field: "pluginHealth"}}
	dsp := &ds
	env := cards.BindEnv{
		Dataset: func() *models.Dataset { return *dsp },
		Table: func() string {
			if *dsp == nil || (*dsp).Op == nil {
				return ""
			}
			return (*dsp).Op.(ops.TableQuery).Field
		},
		Columns: func(string) []string { return []string{"title", "priority", "state"} },
		Schema: func(table string) []cards.BindColumn {
			if table != "pluginHealth" {
				return nil
			}
			return []cards.BindColumn{
				{Name: "id", Base: "int", Chip: "int"},
				{Name: "recordedAt", Base: "timestamptz", Chip: "time"},
				{Name: "rssBytes", Base: "int", Chip: "int"},
				{Name: "latencyMs", Base: "decimal", Chip: "number"},
				{Name: "metric", Base: "enum", EnumValues: []string{"cpu", "rss"}, Chip: "enum"},
				{Name: "plugin", Base: "text", Chip: "text"},
			}
		},
	}
	p := cards.NewChartBindPanel(env)
	p.Seed(ds)
	p.SetDataset(ds)
	return p, dsp
}

// TestChartBindPanel_CompactFitsAt700 pins the compact cause: no goal header
// or goal row, the goal input riding the mark row, the aggregates as one
// wrapping row of eight boxes, a natural height that fits 700 at 1000 wide,
// live channel rows, and no containment escapes for seeded and zero-env
// builds.
func TestChartBindPanel_CompactFitsAt700(t *testing.T) {
	// The 700px bound is measured with no theme set (the pristine
	// state): a sibling test that sets a real theme leaves Tree row
	// heights at that theme's type scale, and the bound then reads 701
	// for the same panel. Pin the unset theme here.
	prev := theme.Active()
	theme.SetTheme(&theme.Theme{})
	t.Cleanup(func() { theme.SetTheme(prev) })
	p, dsp := chartPanel(t)
	spec := (*dsp).Series
	if spec == nil {
		t.Fatal("seeded panel has no SeriesSpec")
	}
	if len(spec.Aggregates) == 0 {
		t.Fatal("seeded spec carries no aggregates")
	}

	if w := core.FindByID(p, "ChartGoalHeader"); w != nil {
		t.Error("ChartGoalHeader present, want nil (goal has no header row)")
	}
	if w := core.FindByID(p, "ChartGoalRow"); w != nil {
		t.Error("ChartGoalRow present, want nil (goal rides the mark row)")
	}

	goalW := core.FindByID(p, "ChartGoal")
	goal, ok := goalW.(*inputs.TextInput)
	if !ok || goal == nil {
		t.Fatalf("ChartGoal = %T, want *inputs.TextInput", goalW)
	}
	markRowW := core.FindByID(p, "ChartMarkRow")
	if markRowW == nil {
		t.Fatal("ChartMarkRow missing")
	}
	if goal.Parent() != markRowW {
		t.Errorf("ChartGoal parent = %v, want ChartMarkRow", goal.Parent())
	}

	aggsRowW := core.FindByID(p, "ChartAggsRow")
	aggsRow, ok := aggsRowW.(*inputs.Container)
	if !ok || aggsRow == nil {
		t.Fatalf("ChartAggsRow = %T, want *inputs.Container", aggsRowW)
	}
	switch aggsRow.LayoutEngine().(type) {
	case *layout.WrapLayout, *layout.GridLayout:
	default:
		t.Fatalf("ChartAggsRow layout = %T, want *layout.WrapLayout or *layout.GridLayout", aggsRow.LayoutEngine())
	}
	boxes := aggsRow.Children()
	if want := len(models.AggregateNames()); len(boxes) != want {
		t.Fatalf("ChartAggsRow children = %d, want %d aggregate boxes", len(boxes), want)
	}
	for i, ch := range boxes {
		if _, ok := ch.(*inputs.Checkbox); !ok {
			t.Fatalf("ChartAggsRow child %d = %T, want *inputs.Checkbox", i, ch)
		}
	}
	if w := core.FindByID(p, "ChartAggs"); w != nil {
		t.Error("ChartAggs present, want nil (aggregates live in ChartAggsRow)")
	}

	nat := p.Measure(render.Constraints{MaxW: 1000})
	if nat.H > 700 {
		t.Errorf("natural height = %d at 1000 wide, want at most 700", nat.H)
	}

	p.Layout(render.Rect{W: 1000, H: 700})

	chW := core.FindByID(p, "ChartChannels")
	chTree, ok := chW.(*inputs.Tree)
	if !ok || chTree == nil {
		t.Fatalf("ChartChannels = %T, want *inputs.Tree", chW)
	}
	rows := chTree.VisibleNodes()
	if len(rows) == 0 {
		t.Error("ChartChannels has no rows after layout at 1000x700")
	}
	if h := chTree.Bounds().H; h <= 0 {
		t.Errorf("ChartChannels height = %d after layout, want greater than 0", h)
	}
	if es := pagecheck.Escapes(p); len(es) != 0 {
		t.Errorf("seeded panel escapes at 1000x700: %s", es[0].Describe())
	}

	z := cards.NewChartBindPanel(cards.BindEnv{})
	z.Layout(render.Rect{W: 1000, H: 700})
	if es := pagecheck.Escapes(z); len(es) != 0 {
		t.Errorf("zero-env panel escapes at 1000x700: %s", es[0].Describe())
	}
}

// TestChartBindPanel_AggregatesAreColumns pins the aggregate offer as columns
// of one row: eight boxes sharing the ChartAggsRow parent with token gaps.
func TestChartBindPanel_AggregatesAreColumns(t *testing.T) {
	p, _ := chartPanel(t)
	aggsRowW := core.FindByID(p, "ChartAggsRow")
	aggsRow, ok := aggsRowW.(*inputs.Container)
	if !ok || aggsRow == nil {
		t.Fatalf("ChartAggsRow = %T, want *inputs.Container", aggsRowW)
	}
	boxes := aggsRow.Children()
	if want := len(models.AggregateNames()); len(boxes) != want {
		t.Fatalf("aggregate boxes = %d, want %d", len(boxes), want)
	}
	for i, ch := range boxes {
		if _, ok := ch.(*inputs.Checkbox); !ok {
			t.Fatalf("box %d = %T, want *inputs.Checkbox", i, ch)
		}
		if ch.Parent() != core.Widget(aggsRow) {
			t.Errorf("box %d parent = %v, want ChartAggsRow", i, ch.Parent())
		}
	}
	var sx, sy int
	switch l := aggsRow.LayoutEngine().(type) {
	case *layout.WrapLayout:
		sx, sy = l.SpacingX, l.SpacingY
	case *layout.GridLayout:
		sx, sy = l.SpacingX, l.SpacingY
	default:
		t.Fatalf("ChartAggsRow layout = %T, want *layout.WrapLayout or *layout.GridLayout", aggsRow.LayoutEngine())
	}
	tight := theme.Active().Tokens.Space(theme.GapUnitTight)
	def := theme.Active().Tokens.Space(theme.GapUnitDefault)
	if sx != tight && sx != def {
		t.Errorf("aggs gap X = %d, want token Space(GapUnitTight)=%d or Space(GapUnitDefault)=%d", sx, tight, def)
	}
	if sy != tight && sy != def {
		t.Errorf("aggs gap Y = %d, want token Space(GapUnitTight)=%d or Space(GapUnitDefault)=%d", sy, tight, def)
	}
}
