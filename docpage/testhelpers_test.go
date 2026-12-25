package docpage

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/mainwindow"
)

// unmountAtEnd unmounts w when the test ends, and returns w: a widget that is
// never unmounted keeps its theme-change hooks, and they keep its whole tree
// reachable until the test binary exits.
func unmountAtEnd[W core.Widget](t testing.TB, w W) W {
	t.Helper()
	t.Cleanup(func() { core.FireUnmount(w) })
	return w
}

// newTestWindow builds a MainWindow for root and closes it when the test ends.
func newTestWindow(t testing.TB, root core.Widget) *mainwindow.MainWindow {
	t.Helper()
	mw := mainwindow.NewMainWindow(root)
	t.Cleanup(mw.Close)
	return mw
}

func childIDs(w core.Widget) []string {
	var ids []string
	for _, k := range w.Children() {
		ids = append(ids, k.ID())
	}
	return ids
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
