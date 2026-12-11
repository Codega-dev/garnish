package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestTopBarShell_DeclaredChrome pins the Build-declared chrome: the shell
// owns tb-bar and tb-stack in order, the bar carries title, nav and project
// in order, the nav wears the Navigation look, and page buttons stamp
// tb-nav-<i> per page.
func TestTopBarShell_DeclaredChrome(t *testing.T) {
	s := NewTopBarShell("tb")
	sh, ok := s.(*topbarShell)
	if !ok {
		t.Fatal("NewTopBarShell did not return *topbarShell")
	}

	kids := s.Widget().Children()
	if len(kids) != 2 || kids[0].ID() != "tb-bar" || kids[1].ID() != "tb-stack" {
		ids := make([]string, len(kids))
		for i, k := range kids {
			ids[i] = k.ID()
		}
		t.Fatalf("shell children = %v, want [tb-bar tb-stack]", ids)
	}

	barKids := sh.bar.Children()
	if len(barKids) != 3 || barKids[0].ID() != "tb-title" || barKids[1].ID() != "tb-nav" || barKids[2].ID() != "tb-project" {
		ids := make([]string, len(barKids))
		for i, k := range barKids {
			ids[i] = k.ID()
		}
		t.Fatalf("bar children = %v, want [tb-title tb-nav tb-project]", ids)
	}

	want := inputs.NewButtonGroup("want", theme.ButtonText)
	_ = catalog.ApplyVariant(want, "ButtonGroup", "Navigation")
	if sh.nav.Look != want.Look {
		t.Errorf("nav Look = %v, want %v (Navigation)", sh.nav.Look, want.Look)
	}
	if sh.nav.Look != inputs.ButtonGroupNavigation {
		t.Errorf("nav Look = %v, want ButtonGroupNavigation", sh.nav.Look)
	}

	if len(sh.navBtns) != 0 {
		t.Fatalf("zero pages: navBtns = %d, want 0", len(sh.navBtns))
	}
	if core.FindByID(s.Widget(), "tb-nav-0") != nil {
		t.Fatal("zero pages: tb-nav-0 exists, want none")
	}

	for i, title := range []string{"Home", "Search", "Data"} {
		s.AddPage(title, "", inputs.NewLabel("tb-page-"+title, title))
		_ = i
	}
	if len(sh.navBtns) != 3 {
		t.Fatalf("three pages: navBtns = %d, want 3", len(sh.navBtns))
	}
	for i := 0; i < 3; i++ {
		id := "tb-nav-" + string(rune('0'+i))
		if core.FindByID(s.Widget(), id) == nil {
			t.Errorf("three pages: %s missing", id)
		}
	}

	fresh := NewTopBarShell("tb-fresh")
	fresh.AddPage("Home", "", inputs.NewLabel("tb-fresh-page", "Home"))
	fsh, ok := fresh.(*topbarShell)
	if !ok {
		t.Fatal("NewTopBarShell did not return *topbarShell")
	}
	if len(fsh.navBtns) != 1 {
		t.Fatalf("fresh shell with one page: navBtns = %d, want 1", len(fsh.navBtns))
	}
	if core.FindByID(fresh.Widget(), "tb-fresh-nav-0") == nil {
		t.Error("fresh shell with one page: tb-fresh-nav-0 missing")
	}
}
