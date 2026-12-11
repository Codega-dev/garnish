package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestPageToolbarsUseTightGap pins the page toolbar item gap: the four
// pages named in the spacing plan keep a 4px horizontal gap between
// toolbar items (theme.GapUnitTight at base 4), down from 8.
func TestPageToolbarsUseTightGap(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	tok := theme.Active().Tokens
	if tok.SpacingBase != 4 {
		t.Fatalf("SpacingBase = %d, want 4 (this test pins base-4 px)", tok.SpacingBase)
	}
	if want := tok.Space(theme.GapUnitTight); want != 4 {
		t.Fatalf("GapUnitTight resolves to %d, want 4 at base 4", want)
	}

	ar := &AccessRequests{BaseWidget: core.NewBaseWidget("access-requests")}
	ar.Build()
	groups := &Groups{BaseWidget: core.NewBaseWidget("groups")}
	groups.Build()
	uml := &Uml{BaseWidget: core.NewBaseWidget("uml")}
	uml.Build()
	workflow := &Workflow{BaseWidget: core.NewBaseWidget("workflow")}
	workflow.Build()

	cases := []struct {
		name string
		root core.Widget
		id   string
	}{
		{"access_requests", ar, "ar-toolbar"},
		{"groups", groups, "groups-toolbar"},
		{"uml", uml, "uml-toolbar"},
		{"workflow", workflow, "workflow-toolbar"},
	}

	for _, tc := range cases {
		w := core.FindByID(tc.root, tc.id)
		if w == nil {
			t.Fatalf("%s: toolbar %q missing", tc.name, tc.id)
		}
		hl, ok := w.Base().LayoutEngine().(*layout.HorizontalLayout)
		if !ok || hl == nil {
			t.Fatalf("%s: toolbar %q has no horizontal layout", tc.name, tc.id)
		}
		if hl.Spacing != 4 {
			t.Errorf("%s: toolbar %q gap = %d, want 4", tc.name, tc.id, hl.Spacing)
		}
		sz := w.Measure(render.Constraints{})
		if sz.W <= 0 || sz.H <= 0 {
			t.Fatalf("%s: toolbar %q measured empty: %+v", tc.name, tc.id, sz)
		}
		w.Layout(render.Rect{X: 0, Y: 0, W: sz.W, H: sz.H})
		kids := w.Children()
		// The groups toolbar keeps a hidden "Request access" button in
		// the tree; layouts skip invisible children, so only assert gaps
		// between the visible ones.
		vis := kids[:0]
		for _, k := range kids {
			if k.Base().IsVisible() {
				vis = append(vis, k)
			}
		}
		kids = vis
		if len(kids) < 2 {
			t.Fatalf("%s: toolbar %q has %d visible children, want at least 2", tc.name, tc.id, len(kids))
		}
		for i := 1; i < len(kids); i++ {
			prev, cur := kids[i-1].Bounds(), kids[i].Bounds()
			if gap := cur.X - (prev.X + prev.W); gap != 4 {
				t.Errorf("%s: toolbar %q gap between child %d and %d = %d, want 4", tc.name, tc.id, i-1, i, gap)
			}
		}
	}
}
