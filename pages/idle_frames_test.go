package pages

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The live window draws and lays out only frames in which something was
// invalidated (core.FrameGeneration), so an idle garnish costs the GPU nothing.
// That holds only while no page invalidates every frame on its own: a widget
// that repaints unconditionally from Layout, Draw or Update keeps the whole
// window redrawing at 60 fps (a hidden busy spinner did exactly that).
//
// Every page of the real shell is opened and run through the window's own
// frame order — LayoutIfChanged, UpdateRoot, draw — with no input until it
// settles: some run of frames that invalidates nothing. Data sources may
// legitimately land and repaint while a page loads; a page that never goes
// quiet fails, naming the widgets that kept marking.
func TestEveryPageGoesIdle(t *testing.T) {
	if testing.Short() {
		t.Skip("TestEveryPageGoesIdle opens every page of the shell and is full-tier only; " +
			"under -short TestDesigns_SheetOpensAndGoesIdle keeps the goes-idle promise for one page")
	}
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	in := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(in)
	t.Cleanup(func() { dispatch.SetInputSource(prevIn) })
	prevSurvey := TicketViewSource
	TicketViewSource = nil
	t.Cleanup(func() { TicketViewSource = prevSurvey })
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })

	shell := newTestShell(t)
	rail := mainRailOf(t, shell)
	mw := newTestWindow(t, shell)
	const w, h = 1400, 860
	surf := canvas.NewCPUSurface(w, h)

	frame := func() bool {
		gen := core.FrameGeneration()
		mw.LayoutIfChanged(w, h)
		mw.UpdateRoot()
		mw.DrawSurface(surf)
		in.NextFrame()
		return core.FrameGeneration() != gen
	}

	const quietRun, maxFrames = 5, 240
	// settle runs frames until one quiet run, reporting whether it went idle.
	settle := func() bool {
		quiet := 0
		for n := 0; n < maxFrames && quiet < quietRun; n++ {
			if frame() {
				quiet = 0
			} else {
				quiet++
			}
		}
		return quiet >= quietRun
	}
	report := func(name string) {
		core.SetPerfTracing(true)
		core.PerfSample()
		for n := 0; n < 10; n++ {
			frame()
		}
		marks := core.PerfSample()
		core.SetPerfTracing(false)
		var b strings.Builder
		for j, o := range marks {
			if j == 3 {
				break
			}
			fmt.Fprintf(&b, "\n  %s marked via %s x%d in 10 frames:\n%s", o.ID, o.Mark, o.Marks, o.Stack)
		}
		t.Errorf("page %q never went idle in %d frames: something invalidates every frame%s", name, maxFrames, b.String())
	}
	for i := 0; i < rail.RailLen(); i++ {
		rail.Select(i)
		if rail.Active() != i {
			continue // a spacer slot
		}
		name := rail.TabKey(i)
		if !settle() {
			report(name)
		}
		// The Data destination's own tabs (Tables, Views) each load on first
		// appearance, so every one is opened and settled too.
		if tabs, ok := core.FindByID(shell, "data-browser-tabs").(*inputs.TabView); ok && tabs != nil && name == "Data" {
			for j := 1; j < tabs.RailLen(); j++ {
				tabs.Select(j)
				if !settle() {
					report(fmt.Sprintf("%s tab %d", name, j))
				}
			}
		}
	}
}
