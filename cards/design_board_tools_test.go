package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestDesignBoardToolStripIsSegmented pins the annotation tool strip on both
// views that carry it: a Segmented ButtonGroup with one member per tool,
// Pen active at open, and selecting a member switching the overlay tool
// exactly as the previous strip did.
func TestDesignBoardToolStripIsSegmented(t *testing.T) {
	useLightTheme()
	cases := []struct {
		name   string
		toolID string
		view   func() (core.Widget, *inputs.ButtonGroup, *inputs.DrawOverlay, func(int))
	}{
		{"design board", "db-tools", func() (core.Widget, *inputs.ButtonGroup, *inputs.DrawOverlay, func(int)) {
			v := NewDesignBoardView()
			t.Cleanup(func() { core.FireUnmount(v) })
			g, _ := core.FindByID(v, "db-tools").(*inputs.ButtonGroup)
			return v, g, v.Overlay(), v.applyToolGroup
		}},
		{"page design", "pd-tools", func() (core.Widget, *inputs.ButtonGroup, *inputs.DrawOverlay, func(int)) {
			v := NewPageDesignView()
			t.Cleanup(func() { core.FireUnmount(v) })
			g, _ := core.FindByID(v, "pd-tools").(*inputs.ButtonGroup)
			return v, g, v.Overlay(), v.applyToolGroup
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, g, ov, apply := tc.view()
			if g == nil {
				t.Fatalf("FindByID(%q) is not a *inputs.ButtonGroup", tc.toolID)
			}
			if g.Look != inputs.ButtonGroupSegmented {
				t.Errorf("tool strip Look = %v, want Segmented", g.Look)
			}
			wantLabels := []string{"Pen", "Arrow", "Box", "Erase"}
			if g.Len() != len(wantLabels) {
				t.Fatalf("tool strip members = %d, want %d", g.Len(), len(wantLabels))
			}
			for i, want := range wantLabels {
				if b := g.Button(i); b == nil || b.Text != want {
					t.Errorf("member %d = %+v, want Text=%q", i, b, want)
				}
			}
			// Pen is active at open, and the overlay starts on the Pen tool.
			if g.Active() != 0 {
				t.Errorf("Active() = %d at open, want 0 (Pen)", g.Active())
			}
			if ov.Tool() != inputs.ToolPen {
				t.Errorf("overlay tool at open = %v, want ToolPen", ov.Tool())
			}
			// Selecting Arrow switches the board tool, as the previous strip did.
			// Select is the user-click path (it notifies); SetActive is the
			// silent programmatic restore the views use while wiring.
			g.Select(1)
			if g.Active() != 1 {
				t.Errorf("Active() = %d after selecting Arrow, want 1", g.Active())
			}
			if ov.Tool() != inputs.ToolArrow {
				t.Errorf("overlay tool after selecting Arrow = %v, want ToolArrow", ov.Tool())
			}
			// Every tool maps, and a cleared selection falls back to Select.
			for idx, want := range map[int]inputs.OverlayTool{
				0: inputs.ToolPen, 2: inputs.ToolBox, 3: inputs.ToolErase,
			} {
				apply(idx)
				if ov.Tool() != want {
					t.Errorf("overlay tool after selecting %d = %v, want %v", idx, ov.Tool(), want)
				}
			}
			apply(-1)
			if ov.Tool() != inputs.ToolSelect {
				t.Errorf("overlay tool after clearing selection = %v, want ToolSelect", ov.Tool())
			}
		})
	}
}
