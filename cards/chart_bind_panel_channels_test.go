package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// The channel table follows the spec: one row per column the bucketed
// query returns, each showing its type and the role its column plays. A
// committed role pick writes the channel back onto the dataset, and
// dropping the dataset hides the table.
func TestChartBindPanel_ChannelRowsFollowTheSpec(t *testing.T) {
	p, dsp, _ := chartPanel(t)
	rows := p.channelsTree.VisibleNodes()
	want := []string{models.SeriesTimeColumn, "avg", "stddev", "count"}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %v", len(rows), want)
	}
	for i := range want {
		if rows[i].Label != want[i] {
			t.Fatalf("rows = %v, want %v", channelRowLabels(rows), want)
		}
	}
	if v := p.channelsTree.CellRawValue(rows[0], 1); v != "time" {
		t.Errorf("time column type = %v, want time", v)
	}
	if v := p.channelsTree.CellRawValue(rows[0], 2); v != models.ChannelX.Label() {
		t.Errorf("time column role = %v, want %q", v, models.ChannelX.Label())
	}

	(*dsp).Series.Aggregates = []string{"avg"}
	p.SetDataset(*dsp)
	rows = p.channelsTree.VisibleNodes()
	if len(rows) != 2 || rows[0].Label != models.SeriesTimeColumn || rows[1].Label != "avg" {
		t.Fatalf("rows after one aggregate = %v, want [time avg]", channelRowLabels(rows))
	}

	p.SetDataset(nil)
	if p.channelsTree.IsVisible() {
		t.Error("the channel table should hide with the dataset")
	}

	// The spec is back; commit a role the way the Tree does: write the
	// pick into the item, then publish the update.
	p.SetDataset(*dsp)
	r := p.channels.Items[1]
	if err := chartChannelRowSetField(&r, "role", models.ChannelCount.Label()); err != nil {
		t.Fatalf("set role: %v", err)
	}
	p.channels.Update(inputs.RowKey(r.Column), r)
	if c := (*dsp).ChartLayers[0].Count; c != r.Column {
		t.Errorf("count channel = %q, want the row's column %q", c, r.Column)
	}
}

// The role column offers exactly the channels models.ChartChannels()
// lists, in order: the declared option list and the model cannot drift.
func TestChartBindPanel_RoleOptionsMatchTheChannels(t *testing.T) {
	p, _, _ := chartPanel(t)
	cols := p.channelsTree.Columns()
	if len(cols) != 3 {
		t.Fatalf("columns = %d, want 3", len(cols))
	}
	opts := cols[2].Editor.Options
	channels := models.ChartChannels()
	if len(opts) != len(channels) {
		t.Fatalf("role options = %v, want %d of them", opts, len(channels))
	}
	for i, ch := range channels {
		if opts[i] != ch.Label() {
			t.Errorf("role option %d = %q, want %q", i, opts[i], ch.Label())
		}
	}
}

func channelRowLabels(rows []*inputs.TreeNode) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Label
	}
	return out
}
