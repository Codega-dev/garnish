package cards

import (
	"math"
	"testing"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/data"
)

// funnelChartTestFrames mirrors the bugs funnel: chain stages in workflow
// order (the shape FunnelSource always returns — ascending server rank),
// terminal sinks, forward flow with one backward return and one dropout
// exit. Same frame names and columns gqlsource.FunnelSource sends, so this
// pins the contract the chart's Sankey mark reads directly: "funnel"
// (stage, stateId, kind, count, avgSecs) plus "funnel-links" (from, to,
// count, avgSecs).
func funnelChartTestFrames() (stages, links data.Frame) {
	stages = data.NewFrame("funnel",
		data.StringField("stage", []string{"detected", "confirmed", "review", "resolved", "rejected", "bounced"}),
		data.StringField("stateId", []string{"d", "c", "r", "ok", "x", "b"}),
		data.StringField("kind", []string{"initial", "human", "human", "terminal", "terminal", "terminal"}),
		data.NumberField("count", []float64{16, 100, 80, 70, 20, 50}),
		data.NumberField("avgSecs", []float64{math.NaN(), 7200, 3600, math.NaN(), math.NaN(), math.NaN()}),
	)
	links = data.NewFrame("funnel-links",
		data.StringField("from", []string{"d", "c", "c", "r", "r", "c"}),
		data.StringField("to", []string{"c", "r", "x", "ok", "c", "b"}),
		data.NumberField("count", []float64{90, 70, 20, 60, 5, 15}),
		data.NumberField("avgSecs", []float64{86400, 7200, math.NaN(), 60, 30, 90000}),
	)
	return stages, links
}

// selectedStages walks a Flow chart's resolved pillars by index through the
// public SelectStage/StageSelected seam (the only way to read the chart's
// resolved layout from outside the charts package), stopping at the first
// index that publishes nothing.
func selectedStages(c *charts.Chart) []charts.StageSelected {
	var out []charts.StageSelected
	var got []charts.StageSelected
	unsub := c.SubscribeStageSelected(func(s charts.StageSelected) { got = append(got, s) })
	defer unsub()
	for i := 0; ; i++ {
		got = nil
		c.SelectStage(i)
		if len(got) == 0 {
			return out
		}
		out = append(out, got[0])
	}
}

// selectedFlows walks a Flow chart's resolved bands the same way.
func selectedFlows(c *charts.Chart) []charts.FlowSelected {
	var out []charts.FlowSelected
	var got []charts.FlowSelected
	unsub := c.SubscribeFlowSelected(func(f charts.FlowSelected) { got = append(got, f) })
	defer unsub()
	for i := 0; ; i++ {
		got = nil
		c.SelectFlow(i)
		if len(got) == 0 {
			return out
		}
		out = append(out, got[0])
	}
}

// The Flow chart reads the funnel/funnel-links frames directly (no
// garnish-side mapping): the chain lands in frame order (detected,
// confirmed, review), each departure stage's exits land right after it
// largest-first (confirmed's bounced(50) then rejected(20); review's own
// exit resolved(70) in its own column), and the review→confirmed move
// reads as a backward band.
func TestFunnelChart_ResolvesChainAndExits(t *testing.T) {
	stages, links := funnelChartTestFrames()
	c := charts.NewChart("funnel-chart-test")
	charts.ApplyChartVariant(c, "Flow")
	c.SetSource(data.StaticFrames(stages, links))

	nodes := selectedStages(c)
	wantNodes := []charts.StageSelected{
		{Stage: "detected", Count: 16},
		{Stage: "confirmed", Count: 100},
		{Stage: "review", Count: 80},
		{Stage: "bounced", Count: 50},
		{Stage: "rejected", Count: 20},
		{Stage: "resolved", Count: 70},
	}
	if len(nodes) != len(wantNodes) {
		t.Fatalf("resolved %d pillars, want %d: %+v", len(nodes), len(wantNodes), nodes)
	}
	for i, want := range wantNodes {
		if nodes[i] != want {
			t.Errorf("pillar %d = %+v, want %+v", i, nodes[i], want)
		}
	}

	links2 := selectedFlows(c)
	wantLinks := []charts.FlowSelected{
		{From: "detected", To: "confirmed", Count: 90},
		{From: "confirmed", To: "review", Count: 70},
		{From: "confirmed", To: "rejected", Count: 20},
		{From: "review", To: "resolved", Count: 60},
		{From: "review", To: "confirmed", Count: 5},
		{From: "confirmed", To: "bounced", Count: 15},
	}
	if len(links2) != len(wantLinks) {
		t.Fatalf("resolved %d bands, want %d: %+v", len(links2), len(wantLinks), links2)
	}
	for i, want := range wantLinks {
		if links2[i] != want {
			t.Errorf("band %d = %+v, want %+v", i, links2[i], want)
		}
	}
}

// A chart fed only the stages frame still draws the chain, plus every
// terminal's settled stock in a final column (largest first) since none
// of them has a window exit to attach to — and no bands, since the links
// frame is absent.
func TestFunnelChart_StagesOnly(t *testing.T) {
	stages, _ := funnelChartTestFrames()
	c := charts.NewChart("funnel-chart-stages-only")
	charts.ApplyChartVariant(c, "Flow")
	c.SetSource(data.StaticFrames(stages))

	nodes := selectedStages(c)
	wantNodes := []charts.StageSelected{
		{Stage: "detected", Count: 16},
		{Stage: "confirmed", Count: 100},
		{Stage: "review", Count: 80},
		{Stage: "resolved", Count: 70},
		{Stage: "bounced", Count: 50},
		{Stage: "rejected", Count: 20},
	}
	if len(nodes) != len(wantNodes) {
		t.Fatalf("resolved %d pillars with no links frame, want %d: %+v", len(nodes), len(wantNodes), nodes)
	}
	for i, want := range wantNodes {
		if nodes[i] != want {
			t.Errorf("pillar %d = %+v, want %+v", i, nodes[i], want)
		}
	}
	if links2 := selectedFlows(c); len(links2) != 0 {
		t.Errorf("resolved %d bands with no links frame, want none: %+v", len(links2), links2)
	}
}
