package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// pumpFrames runs n Update+Draw frames of p on a CPU surface, the way the
// live window drives the tree every tick.
func pumpFrames(p *TicketChatPanel, s canvas.Surface, n int) {
	for i := 0; i < n; i++ {
		p.Update()
		p.Draw(s)
	}
}

func perfTestPanel(tb testing.TB, id string) *TicketChatPanel {
	tb.Helper()
	prev := theme.Active()
	useLightTheme()
	tb.Cleanup(func() { restoreTheme(prev) })
	p := NewTicketChatPanel(id)
	tb.Cleanup(p.Close)
	p.Measure(render.Constraints{MaxW: 800, MaxH: 600})
	p.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return p
}

// An idle panel must settle: after the first paint, frames re-rasterize
// nothing, so a quiet window costs the app no GPU raster work. If this
// fails, something invalidates every frame — the shape of the 25%-idle
// report that motivated the perf tracer.
func BenchmarkIdlePanelFrames(b *testing.B) {
	p := perfTestPanel(b, "tcp-perf-idle")
	s := canvas.NewCPUSurface(800, 600)
	pumpFrames(p, s, 5)
	core.SetPerfTracing(true)
	defer core.SetPerfTracing(false)
	core.PerfSample() // drain setup rasters
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Update()
		p.Draw(s)
	}
	b.StopTimer()
	if got := core.PerfSample(); len(got) != 0 {
		b.Fatalf("idle panel re-rasterized %v every frame; want a settled tree", got)
	}
}

// A busy panel re-rasterizes only the spinner: the progress ring ticks,
// but the rest of the tree must stay cached. Anything else showing up
// here is a full-tree invalidation hiding behind one small widget.
func BenchmarkBusySpinnerFrames(b *testing.B) {
	p := perfTestPanel(b, "tcp-perf-busy")
	s := canvas.NewCPUSurface(800, 600)
	p.chat.SetBusy(true)
	pumpFrames(p, s, 5)
	core.SetPerfTracing(true)
	defer core.SetPerfTracing(false)
	core.PerfSample() // drain setup rasters
	b.ResetTimer()
	frames := b.N
	if frames > 120 {
		frames = 120
	}
	for i := 0; i < frames; i++ {
		p.Update()
		p.Draw(s)
	}
	b.StopTimer()
	p.chat.SetBusy(false)
	for _, o := range core.PerfSample() {
		if o.ID != "tcp-perf-busy.chat.composer.busy" {
			b.Fatalf("non-spinner raster while busy: %+v", o)
		}
	}
}
