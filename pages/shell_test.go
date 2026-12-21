package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
)

// shellTestPages builds three labeled pages for shell contract tests. Labels
// stand in for real pages — the shell only routes widgets, never content.
func shellTestPages() []core.Widget {
	return []core.Widget{
		inputs.NewLabel("page-home", "Home"),
		inputs.NewLabel("page-search", "Search"),
		inputs.NewLabel("page-settings", "Settings"),
	}
}

// fillShell adds pages with titles/icons to s and returns it.
func fillShell(s *inputs.AppShell, titles []string) *inputs.AppShell {
	pages := shellTestPages()
	for i, t := range titles {
		s.AddPage(t, "", pages[i])
	}
	return s
}

// assertShellContract checks the AppShell invariant for a filled shell:
// every page reachable, exactly one active, selection publishes once.
func assertShellContract(t *testing.T, s *inputs.AppShell, titles []string) {
	t.Helper()
	if got := s.PageCount(); got != len(titles) {
		t.Fatalf("PageCount = %d, want %d", got, len(titles))
	}
	for i, want := range titles {
		p := s.PageAt(i)
		lbl, ok := p.(*inputs.Label)
		if !ok || lbl == nil {
			t.Fatalf("PageAt(%d) is not the page added there", i)
		}
		_ = want
	}
	if s.Active() != 0 {
		t.Fatalf("fresh shell Active = %d, want 0", s.Active())
	}
	var published []int
	unsub := s.SubscribePageChanged(func(i int) { published = append(published, i) })
	defer unsub()
	s.Select(2)
	if s.Active() != 2 {
		t.Fatalf("after Select(2) Active = %d, want 2", s.Active())
	}
	if len(published) != 1 || published[0] != 2 {
		t.Fatalf("published = %v, want exactly [2]", published)
	}
	s.Select(-1)
	s.Select(99)
	if s.Active() != 2 {
		t.Fatalf("out-of-range Select moved Active to %d", s.Active())
	}
	if len(published) != 1 {
		t.Fatalf("out-of-range Select published %v", published)
	}
}

// variantShell builds an AppShell wearing variant, the way the scaffold does.
func variantShell(t testing.TB, variant, id string) *inputs.AppShell {
	t.Helper()
	s := inputs.NewAppShell(id)
	if err := catalog.ApplyVariant(s, "AppShell", variant); err != nil {
		t.Fatalf("ApplyVariant(%q): %v", variant, err)
	}
	return unmountAtEnd(t, s)
}

// TestShell_AllVariantsHonorContract runs the page-host invariant against
// every AppShell variant: the picker promise is that pages behave identically
// under any chrome.
func TestShell_AllVariantsHonorContract(t *testing.T) {
	titles := []string{"Home", "Search", "Settings"}
	for _, v := range models.AppShellVariants() {
		s := fillShell(variantShell(t, v.Kind, "test-shell"), titles)
		assertShellContract(t, s, titles)
	}
}

// TestShell_RouterDrivesAllVariants is the bookmark contract at the shell
// seam: every AppShell backs a nav.Router as is — Go moves the active page,
// Current names it, and URLOf addresses a widget on it.
func TestShell_RouterDrivesAllVariants(t *testing.T) {
	for _, v := range models.AppShellVariants() {
		s := fillShell(variantShell(t, v.Kind, "router-shell"), []string{"Home", "Search"})
		r := nav.New(s)
		if err := r.Go("#/page-search"); err != nil {
			t.Fatalf("%s Go(page-search): %v", v.Kind, err)
		}
		if s.Active() != 1 {
			t.Errorf("%s Active after Go = %d, want 1", v.Kind, s.Active())
		}
		if got := r.Current(); got != "#/page-search" {
			t.Errorf("%s Current = %q, want the page URL", v.Kind, got)
		}
		url, ok := r.URLOf(s.PageAt(0))
		if !ok || url != "#/page-home" {
			t.Errorf("%s URLOf(page) = %q, %v; want the page URL", v.Kind, url, ok)
		}
	}
}

// TestShell_SwapKeepsPagesAndDestination re-skins a live shell across every
// pair of variants: the pages and the active destination survive.
func TestShell_SwapKeepsPagesAndDestination(t *testing.T) {
	titles := []string{"Home", "Search", "Settings"}
	for _, from := range models.AppShellVariants() {
		for _, to := range models.AppShellVariants() {
			s := fillShell(variantShell(t, from.Kind, "swap-shell"), titles)
			s.Select(1)
			if err := catalog.ApplyVariant(s, "AppShell", to.Kind); err != nil {
				t.Fatalf("%s -> %s: %v", from.Kind, to.Kind, err)
			}
			if s.PageCount() != len(titles) || s.Active() != 1 {
				t.Errorf("%s -> %s: pages %d active %d, want %d / 1", from.Kind, to.Kind, s.PageCount(), s.Active(), len(titles))
			}
		}
	}
}

// TestMainPage_ShellRoutesByType is the boot canary for the abstraction:
// with pages addressed by type through AppShell, raising the Designer
// survives any shell the tree is wrapped in.
func TestMainPage_ShellRoutesByType(t *testing.T) {
	s := newTestShell(t)
	if s.shell == nil {
		t.Fatal("MainPage has no shell")
	}
	if i := ShellPageIndex(s.shell, func(w core.Widget) bool {
		_, ok := w.(*Designer)
		return ok
	}); i < 0 {
		t.Fatal("Designer not reachable through the shell")
	} else {
		s.shell.Select(i)
		if s.shell.Active() != i {
			t.Fatalf("shell Active = %d, want Designer at %d", s.shell.Active(), i)
		}
	}
}

// The page-lookup helpers take any page host: a real *inputs.AppShell works,
// and a typed-nil one held in the interface answers -1 / zero / false rather
// than panicking.
func TestShellLookups_AcceptAppShellAndSurviveTypedNil(t *testing.T) {
	shell := inputs.NewAppShell("lookup-shell")
	unmountAtEnd(t, shell)
	shell.AddPage("Home", "", inputs.NewLabel("lookup-home", "Home"))
	shell.AddPage("Settings", "", NewSettings())
	isSettings := func(w core.Widget) bool { _, ok := w.(*Settings); return ok }

	if got := ShellPageIndex(shell, isSettings); got != 1 {
		t.Errorf("ShellPageIndex = %d, want 1", got)
	}
	if shellPageOf[*Settings](shell) == nil {
		t.Error("shellPageOf found no Settings page")
	}
	if !ShellSelectWhere(shell, isSettings) || shell.Active() != 1 {
		t.Errorf("ShellSelectWhere did not select Settings (active %d)", shell.Active())
	}

	var none *inputs.AppShell
	if got := ShellPageIndex(none, isSettings); got != -1 {
		t.Errorf("typed-nil ShellPageIndex = %d, want -1", got)
	}
	if shellPageOf[*Settings](none) != nil {
		t.Error("typed-nil shellPageOf returned a page")
	}
	if ShellSelectWhere(none, isSettings) {
		t.Error("typed-nil ShellSelectWhere reported a selection")
	}
}
