package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

func drawerIDs(ws []core.Widget) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = w.ID()
	}
	return out
}

func sameIDs(a, b []string) bool {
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

// TestDrawerShell_DeclaredChrome pins the drawer shell's Build-declared
// chrome: ids, closed-drawer hit-testing, nav stamping and Select closing.
func TestDrawerShell_DeclaredChrome(t *testing.T) {
	s := NewDrawerShell("dr")
	d := s.(*drawerShell)
	if got := drawerIDs(d.Children()); !sameIDs(got, []string{"dr-bar", "dr-stack"}) {
		t.Fatalf("closed Children = %v", got)
	}
	if got := drawerIDs(d.AllChildren()); !sameIDs(got, []string{"dr-bar", "dr-stack", "dr-drawer"}) {
		t.Fatalf("AllChildren = %v", got)
	}
	if core.FindByID(d, "dr-nav") == nil {
		t.Fatal("dr-nav not found while closed")
	}
	if len(d.navBtns) != 0 {
		t.Fatalf("zero pages: %d nav buttons", len(d.navBtns))
	}
	d.menuBtn.TriggerClick()
	if !d.drawer.Open {
		t.Fatal("menu click did not open the drawer")
	}
	if got := drawerIDs(d.Children()); !sameIDs(got, []string{"dr-bar", "dr-stack", "dr-drawer"}) {
		t.Fatalf("open Children = %v", got)
	}
	for _, id := range []string{"a", "b", "c"} {
		s.AddPage(id, "", shellTestPages()[0])
	}
	for _, id := range []string{"dr-nav-0", "dr-nav-1", "dr-nav-2"} {
		if core.FindByID(d, id) == nil {
			t.Fatalf("%s missing", id)
		}
	}
	if core.FindByID(d, "dr-nav-3") != nil {
		t.Fatal("unexpected dr-nav-3")
	}
	s.Select(1)
	if d.drawer.Open {
		t.Fatal("Select did not close the drawer")
	}
	one := NewDrawerShell("d1")
	one.AddPage("a", "", shellTestPages()[0])
	if n := len(one.(*drawerShell).navBtns); n != 1 {
		t.Fatalf("one page: %d buttons", n)
	}
}
