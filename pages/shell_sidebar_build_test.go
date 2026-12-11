package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestSidebarShell_DeclaredChrome pins the permanent-sidebar chrome that
// Build declares and the constructor resolves by id: the shell's own child
// list is the drawer then the stack, the drawer is open, permanent,
// left-anchored and sized to sidebarWidth, the side container holds the
// header (title, project button) then the nav group, and nav buttons appear
// only as pages are added.
func TestSidebarShell_DeclaredChrome(t *testing.T) {
	s := NewSidebarShell("sb").(*sidebarShell)

	for _, id := range []string{"sb-sidebar", "sb-stack"} {
		if core.FindByID(s, id) == nil {
			t.Fatalf("child %s missing from the shell", id)
		}
	}
	if got := len(s.Children()); got != 2 {
		t.Fatalf("shell children = %d, want 2 (drawer, stack)", got)
	}
	if s.Children()[0] != core.Widget(s.drawer) || s.Children()[1] != core.Widget(s.stack) {
		t.Fatalf("shell children are not [drawer, stack]: %v", s.Children())
	}

	if !s.drawer.Open {
		t.Error("drawer is not open")
	}
	if v := s.drawer.Variant(); v != inputs.DrawerPermanent {
		t.Errorf("drawer Variant = %v, want DrawerPermanent", v)
	}
	if s.drawer.Anchor != inputs.DrawerLeft {
		t.Errorf("drawer Anchor = %v, want DrawerLeft", s.drawer.Anchor)
	}
	if s.drawer.Size != sidebarWidth {
		t.Errorf("drawer Size = %d, want %d", s.drawer.Size, sidebarWidth)
	}

	side := core.FindByID(s, "sb-side").(*inputs.Container)
	if side == nil {
		t.Fatal("sb-side missing")
	}
	header := core.FindByID(s, "sb-side-header").(*inputs.Container)
	if header == nil {
		t.Fatal("sb-side-header missing")
	}
	if core.FindByID(header, "sb-title") == nil || core.FindByID(header, "sb-project") == nil {
		t.Fatal("header does not hold sb-title and sb-project")
	}
	if got := len(side.Children()); got != 2 {
		t.Fatalf("side children = %d, want 2 (header, nav)", got)
	}
	if side.Children()[0] != core.Widget(header) || side.Children()[1] != core.Widget(s.nav) {
		t.Fatalf("side children are not [header, nav]: %v", side.Children())
	}

	if len(s.navBtns) != 0 {
		t.Fatalf("fresh shell has %d nav buttons, want 0", len(s.navBtns))
	}
	for _, id := range []string{"sb-nav-0", "sb-nav-1", "sb-nav-2"} {
		if core.FindByID(s, id) != nil {
			t.Fatalf("nav button %s exists before any page is added", id)
		}
	}

	fillShell(s, []string{"Home", "Search", "Data"})
	if len(s.navBtns) != 3 {
		t.Fatalf("nav buttons after three pages = %d, want 3", len(s.navBtns))
	}
	for _, id := range []string{"sb-nav-0", "sb-nav-1", "sb-nav-2"} {
		if core.FindByID(s, id) == nil {
			t.Fatalf("nav button %s missing after three pages", id)
		}
	}

	fresh := NewSidebarShell("sb2").(*sidebarShell)
	fresh.AddPage("One", "", inputs.NewLabel("sb2-page-0", "One"))
	if len(fresh.navBtns) != 1 {
		t.Fatalf("fresh shell with one page has %d nav buttons, want 1", len(fresh.navBtns))
	}
	if core.FindByID(fresh, "sb2-nav-0") == nil {
		t.Fatal("sb2-nav-0 missing after one page")
	}
}
