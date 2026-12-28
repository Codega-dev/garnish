package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// stretchedTreeExcuses lists Trees that drive their own scroll position on
// purpose and are therefore excused from TestEveryStretchedTreeScrolls, keyed
// by page id + Tree id, each with a one-line reason. Start empty: add an entry
// only for a real case the sweep finds.
var stretchedTreeExcuses = map[string]string{}

// TestEveryStretchedTreeScrolls opens every page the page-open sweep opens and
// requires every vertically stretched Tree to scroll vertically. A stretched
// Tree is height-bounded, so its default overflow resolves to Auto; a Tree
// that does not scroll would clip rows past its granted height.
//
// It shares one shell across pages (selecting each in turn, as
// layOutOneShellAtSizes does under -short) to stay inside the -short
// shell-build budget.
func TestEveryStretchedTreeScrolls(t *testing.T) {
	theme.SetTheme(themes.Light())
	f := newFakeOmni(t, smokeDSL)
	useFakeOmni(t, f)

	shell := newTestShell(t)
	viewport := render.Rect{X: 0, Y: 0, W: 1400, H: 900}
	mw := newTestWindow(t, shell)
	mw.MeasureAndLayout(viewport.W, viewport.H)
	rail := mainShellOf(t, shell)

	for _, id := range railPageIDs(t) {
		t.Run(id, func(t *testing.T) {
			rail.Select(railIndexOf(rail, id))
			pump(mw, viewport, 30)
			page := rail.PageAt(railIndexOf(rail, id))
			if page == nil {
				t.Fatalf("rail entry %q has no page", id)
			}
			var walk func(w core.Widget)
			walk = func(w core.Widget) {
				if w == nil {
					return
				}
				if tree, ok := w.(*inputs.Tree); ok && tree.Base().Hints.StretchV > 0 {
					if _, excused := stretchedTreeExcuses[id+"\x00"+tree.ID()]; !excused && !tree.ScrollsY() {
						t.Errorf("page %q: Tree %q has vertical stretch %d but does not scroll vertically (OverflowY %v, effective %v)",
							id, tree.ID(), tree.Base().Hints.StretchV, tree.OverflowY, tree.EffectiveOverflowY())
					}
				}
				for _, c := range w.Children() {
					walk(c)
				}
			}
			walk(page)
		})
	}
}
