package cards_test

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

func seriesViewDoc() *views.Doc {
	return &views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "scope", Children: []models.NodeJSON{
			{Type: "Label", ID: "v"},
			{Type: "Chart", ID: "samples"},
		}},
		Records: []views.DocRecord{{
			Target: "scope",
			Fields: []views.DocField{{Target: "v", Column: "title"}},
		}},
		Series: []views.DocSeries{{
			Target: "samples", Scope: "scope",
			QueryField:   "objectiveSamplesSeries",
			FilterColumn: "objectiveId", FilterFrom: "id",
			SpanFrom: "span", Aggregate: "avg",
			GoalFrom: "target", TitleFrom: "metric",
		}},
	}
}

func seriesChart(t *testing.T, v *cards.GlimmerView) *charts.Chart {
	t.Helper()
	chart, _ := core.FindByID(v, "samples").(*charts.Chart)
	if chart == nil {
		t.Fatal("no Chart samples in rendered view")
	}
	return chart
}

// A scoped series binds on each pushed row: filter from the row id, goal
// from the target column, title from the metric, span from the span.
func TestGlimmerView_SeriesBindsPerRow(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(seriesViewDoc(), testReg(), views.NewScope(nil, v))

	v.SetRow(map[string]any{
		"id": "obj-1", "title": "Fixes", "metric": "fix.rate",
		"target": 2.5, "span": "1d",
	})
	chart := seriesChart(t, v)
	if chart.Title != "fix.rate" {
		t.Errorf("chart title = %q, want the row's metric", chart.Title)
	}
	filter, _ := chart.Query.Filter["objectiveId"].(map[string]any)
	if filter["_eq"] != "obj-1" {
		t.Errorf("chart filter = %v, want the row id", chart.Query.Filter)
	}
	if len(chart.Query.Range.Start.String()) == 0 {
		t.Error("chart query has no range")
	}
	if len(chart.Layers) != 2 {
		t.Fatalf("chart layers = %d, want line plus goal rule", len(chart.Layers))
	}
	if rule := chart.Layers[1]; rule.Horizontal || rule.Value != 2.5 {
		t.Errorf("goal rule = %+v, want a horizontal rule at the target", rule)
	}

	// A new row rebinds the same chart to its own slice of the series.
	v.SetRow(map[string]any{
		"id": "obj-2", "title": "Other", "metric": "other",
		"target": 9.0, "span": "7d",
	})
	filter, _ = chart.Query.Filter["objectiveId"].(map[string]any)
	if filter["_eq"] != "obj-2" {
		t.Errorf("chart filter = %v, want the new row id", chart.Query.Filter)
	}
	if rule := chart.Layers[1]; rule.Value != 9.0 {
		t.Errorf("goal rule = %+v, want the new target", rule)
	}
}

// A scoped series paints nothing until its filter resolves: no row, or a
// row missing the filter column, must never flash another row's data.
func TestGlimmerView_SeriesSkipsUnresolvedFilter(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(seriesViewDoc(), testReg(), views.NewScope(nil, v))

	if chart := seriesChart(t, v); chart.Query.Filter != nil {
		t.Errorf("unbound chart filter = %v, want none", chart.Query.Filter)
	}
	v.SetRow(map[string]any{"title": "no id here"})
	if chart := seriesChart(t, v); chart.Query.Filter != nil {
		t.Errorf("filterless row filter = %v, want none", chart.Query.Filter)
	}
}

// A const-only series binds at mount with a const goal line.
func TestGlimmerView_ConstSeriesBindsAtMount(t *testing.T) {
	goal := 0.5
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "samples"},
		}},
		Series: []views.DocSeries{{
			Target: "samples", QueryField: "objectiveSamplesSeries",
			FilterColumn: "objectiveId", FilterValue: "obj-9",
			SpanDays: 7, BucketHours: 24, Aggregate: "avg",
			GoalValue: &goal, Title: "Fix rate",
		}},
	}, testReg(), views.NewScope(nil, v))

	chart := seriesChart(t, v)
	if chart.Title != "Fix rate" {
		t.Errorf("chart title = %q", chart.Title)
	}
	if len(chart.Layers) != 2 || chart.Layers[1].Value != 0.5 {
		t.Errorf("layers = %+v, want line plus const goal rule", chart.Layers)
	}
}

// Card/Clicked wires route a card click to the scope like Button.
func TestGlimmerView_CardWireCallsScope(t *testing.T) {
	var got [][]any
	v := cards.NewGlimmerView("view")
	scope := views.NewScope(nil, v)
	scope.Bind("open", func(args []any) { got = append(got, args) })

	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Card", ID: "c"},
		}},
		Wires: []views.DocWire{
			{SenderID: "c", Signal: "Clicked", Command: "open", Args: []views.DocArg{{Value: "obj-1"}}},
		},
	}, testReg(), scope)

	card, _ := core.FindByID(v, "c").(*inputs.Card)
	if card == nil {
		t.Fatal("no Card c in rendered view")
	}
	if !card.Selectable {
		t.Error("a card with a Clicked wire should be selectable")
	}
	if card.OnMouseUp == nil {
		t.Fatal("rendered card has no click handler")
	}
	card.OnMouseUp(&core.MouseEvent{Button: core.MouseButtonLeft})
	if len(got) != 1 || len(got[0]) != 1 || got[0][0] != "obj-1" {
		t.Fatalf("scope calls = %v, want one open(obj-1)", got)
	}
}

// A value function feeds the field from its arg columns; an unknown one
// keeps the field's content instead of blanking it.
func TestGlimmerView_ValueFuncFields(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "scope", Children: []models.NodeJSON{
			{Type: "Label", ID: "v"},
			{Type: "Label", ID: "kept"},
		}},
		Records: []views.DocRecord{{
			Target: "scope",
			Fields: []views.DocField{
				{Target: "v", Func: &models.FuncCall{Func: "objectiveValueText", Args: []string{"current", "target"}}},
				{Target: "kept", Func: &models.FuncCall{Func: "no-such-func", Args: []string{"title"}}},
			},
		}},
	}, testReg(), views.NewScope(nil, v))

	v.SetRow(map[string]any{"current": 0.62, "target": 0.5, "title": "x"})
	if got := labelText(t, v, "v"); got != "0.62 / 0.5" {
		t.Errorf("func label = %q, want current against target", got)
	}
	v.SetRow(map[string]any{"target": 0.5})
	if got := labelText(t, v, "v"); got != "— / 0.5" {
		t.Errorf("missing current = %q, want an em dash", got)
	}
	before := labelText(t, v, "kept")
	v.SetRow(map[string]any{"title": "x"})
	if got := labelText(t, v, "kept"); got != before {
		t.Errorf("unknown func wrote %q, want the content kept", got)
	}
}

// An authored series dataset projected onto its served form renders the
// same chart the compiled binding would: filter, window, goal line. This
// is the shape a future cards.describe handler serves for a manually
// configured chart.
func TestGlimmerView_BridgedSeriesRendersLikeCompiled(t *testing.T) {
	authored := models.Dataset{
		Name:   "objSamples",
		Target: "samples",
		Series: &models.SeriesSpec{
			QueryField: "objectiveSamplesSeries",
			Relative:   "7d",
			Bucket:     "24h",
			Aggregates: []string{"avg"},
			Filter:     models.SeriesFilterCanonical("objectiveId", "obj-7"),
		},
		ChartLayers: []models.ChartLayer{
			{Mark: "line", X: "time", Y: "avg"},
			{Mark: "rule", Value: 0.75},
		},
	}
	served, ok := views.SeriesFromDataset(authored, "")
	if !ok {
		t.Fatal("authored series should project")
	}
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "samples"},
		}},
		Series: []views.DocSeries{served},
	}, testReg(), views.NewScope(nil, v))

	chart := seriesChart(t, v)
	filter, _ := chart.Query.Filter["objectiveId"].(map[string]any)
	if filter["_eq"] != "obj-7" {
		t.Errorf("chart filter = %v, want the authored slice", chart.Query.Filter)
	}
	if len(chart.Layers) != 2 || chart.Layers[1].Value != 0.75 || chart.Layers[1].Horizontal {
		t.Errorf("chart layers = %+v, want line plus the authored goal", chart.Layers)
	}
}

// A served filter expression reaches the chart query as a combinator,
// not a single slice.
func TestGlimmerView_FilterExprRendersCombinator(t *testing.T) {
	expr := predicate.Node{Op: predicate.OpOr, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "metric", Val: "cpu"},
		{Op: predicate.OpEq, Ref: "metric", Val: "rss"},
	}}.Canonical()
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "samples"},
		}},
		Series: []views.DocSeries{{
			Target: "samples", QueryField: "objectiveSamplesSeries",
			FilterExpr: expr, SpanDays: 7, BucketHours: 24, Aggregate: "avg",
		}},
	}, testReg(), views.NewScope(nil, v))

	chart := seriesChart(t, v)
	parts, ok := chart.Query.Filter["_or"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("chart filter = %v, want a two-member _or", chart.Query.Filter)
	}
}

// A widget-driven filter expression resolves against the rendered view's
// widgets: empty driver draws the whole series (drop), a picked value
// scopes to it.
func TestGlimmerView_FilterExprDrivenByCombo(t *testing.T) {
	expr := predicate.Node{Op: predicate.OpEq, Ref: "objectiveId",
		Val: map[string]any{"widget": "pick", "field": "value"}}.Canonical()
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "ComboBox", ID: "pick"},
			{Type: "Chart", ID: "samples"},
		}},
		Series: []views.DocSeries{{
			Target: "samples", QueryField: "objectiveSamplesSeries",
			FilterExpr: expr, SpanDays: 7, BucketHours: 24, Aggregate: "avg",
		}},
	}, testReg(), views.NewScope(nil, v))

	pick, _ := core.FindByID(v, "pick").(*inputs.ComboBox)
	if pick == nil {
		t.Fatal("no ComboBox pick in rendered view")
	}
	chart := seriesChart(t, v)
	if chart.Query.Filter != nil {
		t.Fatalf("unresolved driven filter = %v, want none", chart.Query.Filter)
	}
	// Options arrive the way a data binding would deliver them; the pick
	// then resolves through Refresh like any out-of-band widget write.
	pick.SetOptions([]string{"obj-1", "obj-2"})
	pick.SetValue("obj-1")
	v.Refresh()
	filter, _ := chart.Query.Filter["objectiveId"].(map[string]any)
	if filter["_eq"] != "obj-1" {
		t.Errorf("chart filter = %v, want the picked value", chart.Query.Filter)
	}
}

// A column-pinned row output resolves the selected row's column: the
// Tree1-selected-plugin flow without a picker in the middle.
func TestGlimmerView_FilterExprDrivenByRowColumn(t *testing.T) {
	expr := predicate.Node{Op: predicate.OpEq, Ref: "plugin",
		Val: map[string]any{"widget": "roster", "field": "selectedRow", "column": "name"}}.Canonical()
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Tree", ID: "roster"},
			{Type: "Chart", ID: "samples"},
		}},
		Series: []views.DocSeries{{
			Target: "samples", QueryField: "objectiveSamplesSeries",
			FilterExpr: expr, SpanDays: 7, BucketHours: 24, Aggregate: "avg",
		}},
	}, testReg(), views.NewScope(nil, v))

	tree, _ := core.FindByID(v, "roster").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree roster in rendered view")
	}
	tree.SetColumns([]inputs.TreeColumn{{Title: "Plugin", Field: "name"}})
	a := &inputs.TreeNode{Label: "git", Record: map[string]any{"name": "git"}}
	tb := &inputs.TreeNode{Label: "wiki", Record: map[string]any{"name": "wiki"}}
	tree.AppendRow(a)
	tree.AppendRow(tb)
	chart := seriesChart(t, v)
	if chart.Query.Filter != nil {
		t.Fatalf("unselected driven filter = %v, want none", chart.Query.Filter)
	}
	tree.Select(a)
	v.Refresh()
	filter, _ := chart.Query.Filter["plugin"].(map[string]any)
	if filter["_eq"] != "git" {
		t.Errorf("chart filter = %v, want the selected row's name", chart.Query.Filter)
	}
}

// A funnel binding drives a Flow chart from the ticket funnel, with no
// server needed to assert the wiring.
func TestGlimmerView_FunnelBindsChart(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "funnel", Props: map[string]interface{}{"VariantName": "Flow"}},
		}},
		Funnels: []views.DocFunnel{{Target: "funnel", TicketKind: "bugs"}},
	}, testReg(), views.NewScope(nil, v))

	funnel, _ := core.FindByID(v, "funnel").(*charts.Chart)
	if funnel == nil {
		t.Fatal("no Flow chart in rendered view")
	}
	if funnel.VariantName != "Flow" {
		t.Errorf("funnel variant = %q, want Flow", funnel.VariantName)
	}
	if funnel.Source() == nil {
		t.Error("funnel binding did not set the chart's frame source")
	}
}

// A funnel naming no chart degrades to an unbound view, never a panic.
func TestGlimmerView_FunnelWithoutChartSkips(t *testing.T) {
	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root:    models.NodeJSON{Type: "Container", ID: "root"},
		Funnels: []views.DocFunnel{{Target: "ghost", TicketKind: "bugs"}},
	}, testReg(), views.NewScope(nil, v))
	if core.FindByID(v, "root") == nil {
		t.Fatal("rendered view lost the doc root")
	}
}
