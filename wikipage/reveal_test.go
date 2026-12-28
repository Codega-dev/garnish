package wikipage

import (
	"fmt"
	"testing"
	"time"

	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// deep is a wiki with a page three folders down, below more rows than fit.
func deep() map[string]string {
	pages := site()
	for i := range 60 {
		pages[fmt.Sprintf("berth-%02d.md", i)] = doc(fmt.Sprintf("Berth %02d", i), "Free.")
	}
	pages["quay/_index.md"] = doc("Quay", "The quay.")
	pages["quay/night/_index.md"] = doc("At night", "Lamps on.")
	pages["quay/night/watch.md"] = doc("Watch", "Stay awake.")
	return pages
}

// seen waits until label is the marked row and in view.
func (r *rig) seen(label string) {
	r.Helper()
	fe := r.p.docs.Explorer()
	r.until(label+" to be marked and in view", func() bool {
		for i, n := range fe.VisibleNodes() {
			if n.Label == label {
				row, view := fe.CellRect(i, 0), fe.Bounds()
				return fe.IsSelected(n) && row.Y >= view.Y && row.Bottom() <= view.Bottom()
			}
		}
		return false
	})
}

func (r *rig) node(label string) *inputs.TreeNode {
	r.Helper()
	for _, n := range r.p.docs.Explorer().VisibleNodes() {
		if n.Label == label {
			return n
		}
	}
	r.Fatalf("no row %q", label)
	return nil
}

func TestTheExplorerOpensDownToThePage(t *testing.T) {
	history(t, "#/quay/night/watch/")
	r := open(t, setup{pages: deep(), opts: Options{Routes: &Routes{}}})
	r.seen("Watch")
	r.page("/about.md")
	r.seen("About us")

	// Whoever closes a folder wants it closed, also while its page is in front.
	r.page("/quay/night/watch.md")
	r.seen("Watch")
	fe := r.p.docs.Explorer()
	fe.ToggleExpand(r.node("At night"))
	r.p.refresh()
	r.quiet(100 * time.Millisecond)
	if r.node("At night").Expanded {
		t.Error("the folder opened again")
	}
	// A click on an open folder closes it, and opens its page.
	r.row(fe.Tree, "Quay")
	r.showing("/quay/_index.md")
	r.quiet(50 * time.Millisecond)
	if r.node("Quay").Expanded {
		t.Error("the folder opened again after a click that closed it")
	}
	// The other draft has an explorer that starts closed.
	r.page("/quay/night/watch.md")
	r.draft("d1")
	r.page("/quay/night/watch.md")
	r.seen("Watch")
}

// On a phone the explorer is closed while a page shows, and has its row once it opens.
func TestTheExplorerOpensDownToThePageOnAPhone(t *testing.T) {
	r := open(t, setup{pages: deep()})
	r.w, r.h = int(core.BreakpointSm)-1, 700
	r.page("/quay/night/watch.md")
	r.p.docs.Show(docpage.PartFiles)
	r.seen("Watch")
}
