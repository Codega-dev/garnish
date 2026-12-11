//go:build shots

package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestWorkflowStatePanel_ShotBuilds exercises the shot fixture itself: the
// harness builder must produce a populated tree.
func TestWorkflowStatePanel_ShotBuilds(t *testing.T) {
	w := WorkflowStatePanelShot()
	if w == nil || len(w.Children()) == 0 {
		t.Fatal("shot panel should build a populated tree")
	}
}

// TestWorkflowStatePanel_ShotFitsAt420 renders the shot fixture at 420 px
// wide: no leaf clips (every leaf keeps a non-zero height, no two leaves
// paint over each other), so the Gates panel reads without clipped text
// at a narrow side-column width while message fields ellipsize with the
// full text on hover.
func TestWorkflowStatePanel_ShotFitsAt420(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })

	p := WorkflowStatePanelShot()
	p.Layout(render.Rect{X: 0, Y: 0, W: 420, H: 2000})
	p.Draw(canvas.NewCPUSurface(420, 2000))
	var leaves []struct {
		id string
		r  render.Rect
	}
	for _, l := range leafBoxes(p) {
		// Overlay tooltips are hover chrome, not panel content: a
		// dropped-text tooltip is created during Draw (missing that
		// layout pass, so still zero-sized) and positions itself from
		// its anchor on hover — its transient rect says nothing about
		// clipped panel text.
		if strings.HasSuffix(l.id, "_tooltip") {
			continue
		}
		leaves = append(leaves, l)
	}
	if len(leaves) == 0 {
		t.Fatal("no leaves laid out at 420 px")
	}
	for _, l := range leaves {
		if l.r.H < 12 {
			t.Errorf("leaf %s height = %d, want a non-collapsed control", l.id, l.r.H)
		}
	}
	for i := 0; i < len(leaves); i++ {
		for j := i + 1; j < len(leaves); j++ {
			a, b := leaves[i], leaves[j]
			if rectsOverlap(a.r, b.r) && !rectContains(a.r, b.r) && !rectContains(b.r, a.r) {
				t.Errorf("leaves %s and %s overlap at 420 px: %+v vs %+v — text clips", a.id, b.id, a.r, b.r)
			}
		}
	}
	// The open guard's message field ellipsizes instead of clipping: the
	// rule editor owns the overflow seam, the panel just gives it room.
	if host, _ := core.FindByID(p, "panel-guards-host").(*inputs.Container); host == nil || !host.IsVisible() {
		t.Error("shot-editor guards host must be visible at 420 px")
	}
	if core.FindByID(p, "panel-guard-ed") == nil {
		t.Error("shot-editor panel-guard-ed missing at 420 px")
	}
}
