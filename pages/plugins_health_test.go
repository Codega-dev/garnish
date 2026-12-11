package pages

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
)

// The health charts are a pair of views on one moment: both open on their
// authored window (7d in the checked-in datasets), resolved against the
// clock. The window picker lives in the designer tree when present and
// drives both charts at once; with no picker hosted each chart reads its
// own spec instead of a hardcoded fallback.
func TestPluginsHealthChartsShareAWindowPicker(t *testing.T) {
	p := NewPlugins()

	cpu, _ := core.FindByID(p, "pluginCpuChart").(*charts.Chart)
	rss, _ := core.FindByID(p, "pluginRssChart").(*charts.Chart)
	if cpu == nil || rss == nil {
		t.Fatal("the health charts are missing")
	}

	for _, c := range []*charts.Chart{cpu, rss} {
		if got := c.Query.Range.End.Sub(c.Query.Range.Start); got != 7*24*time.Hour {
			t.Errorf("%s opened on %v, want the authored 7d", c.ID(), got)
		}
		if age := time.Since(c.Query.Range.End); age > 5*time.Minute {
			t.Errorf("%s window ends %v ago, want it resolved against the clock", c.ID(), age)
		}
	}

	if picker, _ := core.FindByID(p, "pluginRangePicker").(*charts.TimeSpanPicker); picker != nil {
		picker.SetSpan(24 * time.Hour)
		for _, c := range []*charts.Chart{cpu, rss} {
			if got := c.Query.Range.End.Sub(c.Query.Range.Start); got != 24*time.Hour {
				t.Errorf("%s still queries %v after the window moved to 24h", c.ID(), got)
			}
		}
	}
}

// chartWindow resolves without a picker from each chart's own authored
// range, so the Bind step wins by default; unknown charts and missing
// specs fall back to the last hour.
func TestChartWindowFallsBackToSpec(t *testing.T) {
	if got := chartWindow("pluginCpuChart"); got.End.Sub(got.Start) != 7*24*time.Hour {
		t.Errorf("cpu window = %v, want the authored 7d", got.End.Sub(got.Start))
	}
	if got := chartWindow("nope"); got.End.Sub(got.Start) != time.Hour {
		t.Errorf("unknown window = %v, want the last hour", got.End.Sub(got.Start))
	}
}

// The wizard's window seeds the shared range picker: the picker owns the
// live window (both charts read it), so an authored range applies through
// it rather than reaching the charts directly.
func TestHealthSpecSpanSeedsPicker(t *testing.T) {
	if got := healthSpecSpan(); got != 7*24*time.Hour {
		t.Fatalf("spec span = %v, want the dataset's 7d", got)
	}
	p := NewPlugins()
	picker := charts.NewTimeSpanPicker("seed-test")
	p.seedRangePicker(picker)
	// Read the range once: two Range() calls anchor two clocks, so
	// End-from-one minus Start-from-the-other is always short by the
	// nanoseconds between the reads.
	if r := picker.Range(); r.End.Sub(r.Start) != 7*24*time.Hour {
		t.Errorf("picker window = %v, want the authored 7d", r.End.Sub(r.Start))
	}
	p.seedRangePicker(nil) // missing picker is a no-op, not a crash
}

// healthSpecSpan degrades to zero when the spec names no parseable range.
func TestHealthSpecSpanDegrades(t *testing.T) {
	keep := PluginsPluginCpuChartDataset.Series.Relative
	defer func() { PluginsPluginCpuChartDataset.Series.Relative = keep }()
	for _, rel := range []string{"", "soon", "0h"} {
		PluginsPluginCpuChartDataset.Series.Relative = rel
		if got := healthSpecSpan(); got != 0 {
			t.Errorf("relative %q span = %v, want 0", rel, got)
		}
	}
}
