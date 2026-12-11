package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/charts"
)

func TestBindPanelLineStyleEditsLayers(t *testing.T) {
	p, dsp, _ := chartPanel(t)
	ds := *dsp
	ds.ChartLayers = append(ds.ChartLayers, models.ChartLayer{Mark: "line", X: "time", Y: "avg"},
		models.ChartLayer{Mark: "rule", Value: 1})
	p.applyStroke("dashed")
	for i, l := range ds.ChartLayers {
		want := "dashed"
		if l.Mark == "rule" {
			want = ""
		}
		if l.Stroke != want {
			t.Errorf("layer %d Stroke = %q, want %q", i, l.Stroke, want)
		}
	}
	p.applyStroke("solid")
	if ds.ChartLayers[0].Stroke != "" {
		t.Errorf("solid wrote %q", ds.ChartLayers[0].Stroke)
	}
	p.SetDataset(ds)
	if !p.strokeCombo.IsVisible() {
		t.Error("line combo hidden for a line mark")
	}
	p.applyMark("bar")
	if p.strokeCombo.IsVisible() {
		t.Error("line combo shown for a bar mark")
	}
}

func TestBindPanelOffersPieAndDonut(t *testing.T) {
	p, dsp, _ := chartPanel(t)
	ds := *dsp
	var labels []string
	for _, c := range chartMarks() {
		labels = append(labels, c.label)
	}
	if !chartContainsString(labels, "Pie") || !chartContainsString(labels, "Donut") {
		t.Fatalf("marks = %v", labels)
	}
	v, _ := charts.LookupChartVariant("Donut")
	p.applyMark("donut")
	l := ds.ChartLayers[0]
	if l.Mark != "arc" || l.InnerRadius != v.Layers[0].InnerRadius || l.InnerRadius == 0 {
		t.Errorf("donut layer = %+v", l)
	}
	p.SetDataset(ds)
	if got := p.markCombo.Value(); got != "Donut" {
		t.Errorf("reseeded mark = %q, want Donut", got)
	}
	p.applyMark("pie")
	if l := ds.ChartLayers[0]; l.Mark != "arc" || l.InnerRadius != 0 {
		t.Errorf("pie layer = %+v", l)
	}
	p.SetDataset(ds)
	if got := p.markCombo.Value(); got != "Pie" {
		t.Errorf("reseeded mark = %q, want Pie", got)
	}
}

func TestArcLimitsAggregatesToAdditive(t *testing.T) {
	p, dsp, _ := chartPanel(t)
	ds := *dsp
	p.applyAggregates([]int{indexOf(models.AggregateNames(), "avg")})
	p.applyMark("pie")
	if got := ds.Series.Aggregates; len(got) != 1 || got[0] != "count" {
		t.Fatalf("aggregates = %v, want [count]", got)
	}
	var visible []string
	for _, box := range p.aggsBoxes {
		if box.IsVisible() {
			visible = append(visible, box.Options[0])
		}
	}
	if len(visible) != 2 || !chartContainsString(visible, "count") || !chartContainsString(visible, "sum") {
		t.Errorf("visible boxes = %v, want [count sum]", visible)
	}
	if h := p.aggsHelp.Text; !strings.Contains(h, "only Count and Sum") || !strings.Contains(h, "switched to Count") {
		t.Errorf("help = %q", h)
	}
	if ds.ChartLayers[0].Y != "count" {
		t.Errorf("layer Y = %q", ds.ChartLayers[0].Y)
	}
	p.applyAggregates([]int{1}) // sum
	p.applyMark("donut")
	if got := ds.Series.Aggregates; len(got) != 1 || got[0] != "sum" {
		t.Errorf("sum did not stay: %v", got)
	}
}

func TestArcHidesUncertainty(t *testing.T) {
	p, dsp, _ := chartPanel(t)
	ds := *dsp
	p.applyMark("donut")
	if p.uncCombo.IsVisible() || p.levelCombo.IsVisible() {
		t.Error("uncertainty or level visible for an arc")
	}
	if l := ds.ChartLayers[0]; l.Uncertainty != "" || l.Level != 0 {
		t.Errorf("band survived: %+v", l)
	}
	p.applyMark("line")
	if !p.uncCombo.IsVisible() {
		t.Error("uncertainty stays hidden after leaving arc")
	}
}

func TestArcSplitByHelp(t *testing.T) {
	p, dsp, _ := chartPanel(t)
	ds := *dsp
	p.applyMark("donut")
	if h := p.plotHelp.Text; !strings.Contains(h, "each value of Split by becomes one slice") && !strings.Contains(h, "Each value of Split by") {
		t.Errorf("help = %q", h)
	}
	p.applyGroupBy("")
	p.SetDataset(ds)
	if h := p.plotHelp.Text; !strings.Contains(h, "one slice") || !strings.Contains(h, "Pick a Split by") {
		t.Errorf("no-split help = %q", h)
	}
}
