package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/render"
)

// TestOpenBindingWizard_LabelOpensAsValueSink drives openBindingWizard for a
// Label — the value-sink path added when the Data tab's aggregate authoring
// moved into the wizard — and confirms it opens without panicking with the
// Bind step removed.
func TestOpenBindingWizard_LabelOpensAsValueSink(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)

	d := newTestDesigner(t)
	d.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "openCount"})
	d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})

	d.openBindingWizard("openCount")
}

// valueSinkWizard builds a ConfigureData bound to a Label target with the
// given pre-seeded dataset, mirroring what openBindingWizard assembles.
func valueSinkWizard(doc *models.Document, target string) *ConfigureData {
	ct := NewConfigureData()
	ct.Configure(target, bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"tickets", "groups"} },
		columnsFor: func(table string) []string { return []string{"id", "title", "amount"} },
		template:   func() (ids, labels []string) { return nil, nil },
		kind:       bindValue,
		commit:     func() {},
	})
	return ct
}

// TestConfigureData_ValueSinkStepsRemoved: a bound value sink walks Source →
// Filter; the Bind step (meaningless for one scalar) is removed rather than
// shown dead. Standalone (no dataset) hides Filter too, leaving Source only.
// The aggregate result shows on the canvas widget itself — no Preview.
func TestConfigureData_ValueSinkStepsRemoved(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "openCount"})
	doc.Datasets = []models.Dataset{{
		Name:   "openCount",
		Target: "openCount",
		Op:     ops.TableQuery{Field: "tickets"},
	}}

	ct := valueSinkWizard(doc, "openCount")
	if got := ct.stepper.Count(); got != 2 {
		t.Fatalf("value-sink wizard has %d steps, want 2 (Source/Filter)", got)
	}
	if got := ct.stepper.StepLabel(1); got != "Filter" {
		t.Errorf("second step = %q, want Filter", got)
	}

	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if got := ct.stepper.Count(); got != 1 {
		t.Fatalf("standalone value-sink wizard has %d steps, want 1 (Source only)", got)
	}
	if got := ct.stepper.StepLabel(0); got != "Source" {
		t.Errorf("only step = %q, want Source", got)
	}
}

// TestConfigureData_ValueSinkDefaultsAggregateToCount: picking a table for a
// value sink must leave an emit-valid dataset — gowrite drops a value-sink
// dataset whose Aggregate is nil, so the wizard defaults it to count.
func TestConfigureData_ValueSinkDefaultsAggregateToCount(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "openCount"})
	doc.Datasets = []models.Dataset{{
		Name:   "openCount",
		Target: "openCount",
		Op:     ops.TableQuery{Field: "tickets"},
	}}

	valueSinkWizard(doc, "openCount")

	ds := datasetForTarget(doc, "openCount")
	if ds == nil || ds.Aggregate == nil {
		t.Fatalf("value-sink dataset Aggregate = nil, want defaulted count")
	}
	if ds.Aggregate.Func != models.AggCount {
		t.Errorf("Aggregate.Func = %q, want count", ds.Aggregate.Func)
	}
}

// TestConfigureData_ValueSinkAggFuncEdits: the Aggregate combos write through
// to the dataset — sum exposes the column pick, switching back to count
// clears it.
func TestConfigureData_ValueSinkAggFuncEdits(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "total"})
	doc.Datasets = []models.Dataset{{
		Name:   "total",
		Target: "total",
		Op:     ops.TableQuery{Field: "tickets"},
	}}

	ct := valueSinkWizard(doc, "total")

	ct.applyAggFunc(1) // sum
	ds := datasetForTarget(doc, "total")
	if ds.Aggregate.Func != models.AggSum {
		t.Fatalf("Aggregate.Func = %q, want sum", ds.Aggregate.Func)
	}
	if !ct.aggColumn.IsVisible() {
		t.Error("sum must show the column pick")
	}

	ct.applyAggColumn("amount")
	if got := datasetForTarget(doc, "total").Aggregate.Column; got != "amount" {
		t.Fatalf("Aggregate.Column = %q, want amount", got)
	}

	ct.applyAggFunc(0) // back to count — the column no longer applies
	ds = datasetForTarget(doc, "total")
	if ds.Aggregate.Func != models.AggCount || ds.Aggregate.Column != "" {
		t.Errorf("count → (Func, Column) = (%q, %q), want (count, \"\")", ds.Aggregate.Func, ds.Aggregate.Column)
	}
	if ct.aggColumn.IsVisible() {
		t.Error("count must hide the column pick (dead control)")
	}
}
