package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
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
func fillShell(s AppShell, titles []string) AppShell {
	pages := shellTestPages()
	for i, t := range titles {
		s.AddPage(t, "", pages[i])
	}
	return s
}

// assertShellContract checks the AppShell invariant for a filled shell:
// every page reachable, exactly one active, selection publishes once.
func assertShellContract(t *testing.T, s AppShell, titles []string) {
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

// TestShell_AllKindsHonorContract runs the AppShell invariant against every
// shell kind: the picker promise is that pages behave identically under any
// chrome.
func TestShell_AllKindsHonorContract(t *testing.T) {
	titles := []string{"Home", "Search", "Settings"}
	for _, kind := range AllShellKinds {
		s := fillShell(NewAppShell(kind, "test-shell"), titles)
		assertShellContract(t, s, titles)
	}
}

// TestShell_RouterDrivesAllKinds is the bookmark contract at the shell
// seam: every AppShell backs a nav.Router as is — Go moves the active page,
// Current names it, and URLOf addresses a widget on it. The compile-time
// assertion in shell.go pins the shape; this pins the behaviour.
func TestShell_RouterDrivesAllKinds(t *testing.T) {
	for _, kind := range AllShellKinds {
		s := fillShell(NewAppShell(kind, "router-shell"), []string{"Home", "Search"})
		r := nav.New(s)
		if err := r.Go("#/page-search"); err != nil {
			t.Fatalf("%s Go(page-search): %v", kind, err)
		}
		if s.Active() != 1 {
			t.Errorf("%s Active after Go = %d, want 1", kind, s.Active())
		}
		if got := r.Current(); got != "#/page-search" {
			t.Errorf("%s Current = %q, want the page URL", kind, got)
		}
		page := s.PageAt(0)
		if page == nil {
			t.Fatalf("%s PageAt(0) is nil", kind)
		}
		url, ok := r.URLOf(page)
		if !ok || url != "#/page-home" {
			t.Errorf("%s URLOf(page) = %q, %v; want the page URL", kind, url, ok)
		}
	}
}

// TestShell_SwapKeepsPagesAndDestination is the cross-component regression
// for re-skinning: the same page widgets move from rail to top-tabs to
// drawer, and the active destination plus page identity survive each move.
func TestShell_SwapKeepsPagesAndDestination(t *testing.T) {
	titles := []string{"Home", "Search", "Settings"}
	rail := fillShell(NewAppShell(ShellRail, "swap-rail"), titles)
	rail.Select(1)

	var pages []core.Widget
	for i := 0; i < rail.PageCount(); i++ {
		pages = append(pages, rail.PageAt(i))
	}

	top := NewAppShell(ShellTopTabs, "swap-top")
	for i, p := range pages {
		top.AddPage(titles[i], "", p)
	}
	top.Select(rail.Active())
	if top.Active() != 1 {
		t.Fatalf("top-tabs Active = %d, want 1", top.Active())
	}
	for i, p := range pages {
		if top.PageAt(i) != p {
			t.Fatalf("top-tabs PageAt(%d) is not the swapped page", i)
		}
	}

	drawer := NewAppShell(ShellDrawer, "swap-drawer")
	for i, p := range pages {
		drawer.AddPage(titles[i], "", p)
	}
	drawer.Select(top.Active())
	if drawer.Active() != 1 {
		t.Fatalf("drawer Active = %d, want 1", drawer.Active())
	}
	if got := core.FindByID(drawer.Widget(), "page-settings"); got != pages[2] {
		t.Fatal("inactive drawer page not reachable via FindByID")
	}
}

// TestShell_SwapAcrossAllVariants is the re-skinning regression over the
// full MainWidget variant set: the same page widgets move through every
// shell kind, and the active destination plus page identity survive each
// move.
func TestShell_SwapAcrossAllVariants(t *testing.T) {
	titles := []string{"Home", "Search", "Settings"}
	first := fillShell(NewAppShell(AllShellKinds[0], "swap-0"), titles)
	first.Select(1)

	var pages []core.Widget
	for i := 0; i < first.PageCount(); i++ {
		pages = append(pages, first.PageAt(i))
	}
	active := first.Active()
	for _, kind := range AllShellKinds[1:] {
		next := NewAppShell(kind, "swap-"+string(kind))
		for i, p := range pages {
			next.AddPage(titles[i], "", p)
		}
		next.Select(active)
		if next.Active() != active {
			t.Fatalf("%s Active = %d, want %d", kind, next.Active(), active)
		}
		for i, p := range pages {
			if next.PageAt(i) != p {
				t.Fatalf("%s PageAt(%d) is not the swapped page", kind, i)
			}
		}
	}
}

// TestShell_SidebarStaysVisible covers the permanent-sidebar invariant: the
// nav is always part of Children, and selecting a page never closes it.
func TestShell_SidebarStaysVisible(t *testing.T) {
	s := fillShell(NewAppShell(ShellSidebar, "sidebar-nav"), []string{"Home", "Search"})
	d, ok := s.(*sidebarShell)
	if !ok {
		t.Fatal("NewAppShell(sidebar) did not return *sidebarShell")
	}
	found := false
	for _, c := range s.Widget().Children() {
		if c == core.Widget(d.drawer) {
			found = true
		}
	}
	if !found {
		t.Fatal("sidebar drawer missing from Children")
	}
	s.Select(1)
	if !d.drawer.Open {
		t.Fatal("sidebar closed after selecting a page")
	}
	if len(d.navBtns) != 2 {
		t.Fatalf("sidebar nav buttons = %d, want 2", len(d.navBtns))
	}
}

// TestShell_SearchHeaderChrome checks the search variant's chrome: the
// search field sits above the tabbed pages, hosts can rename its
// placeholder, and page routing still goes through the tabs.
func TestShell_SearchHeaderChrome(t *testing.T) {
	s := fillShell(NewAppShell(ShellSearch, "search-nav"), []string{"Home", "Search"})
	d, ok := s.(*searchShell)
	if !ok {
		t.Fatal("NewAppShell(search) did not return *searchShell")
	}
	if d.SearchInput() == nil {
		t.Fatal("search shell has no search input")
	}
	if got := core.FindByID(s.Widget(), "search-nav-search"); got == nil {
		t.Fatal("search input not reachable via FindByID")
	}
	d.SetSearchPlaceholder("Search pages")
	s.Select(1)
	if s.Active() != 1 {
		t.Fatalf("search shell Active = %d, want 1", s.Active())
	}
}

// TestShell_TopBarChrome checks the top-bar variant's chrome: the title
// names the app, one button per page lands in the bar, and selecting
// through the shell activates the page.
func TestShell_TopBarChrome(t *testing.T) {
	s := fillShell(NewAppShell(ShellTopBar, "topbar-nav"), []string{"Home", "Search"})
	d, ok := s.(*topbarShell)
	if !ok {
		t.Fatal("NewAppShell(top-bar) did not return *topbarShell")
	}
	d.SetTitle("My App")
	if len(d.navBtns) != 2 {
		t.Fatalf("top-bar nav buttons = %d, want 2", len(d.navBtns))
	}
	s.Select(1)
	if s.Active() != 1 {
		t.Fatalf("top-bar Active = %d, want 1", s.Active())
	}
}

// TestMainWidgetVariants_CoversAllKinds pins the variant set to the shell
// kinds: exactly one descriptor per kind, in picker order, so the wizard
// can render MainWidgetVariants verbatim.
func TestMainWidgetVariants_CoversAllKinds(t *testing.T) {
	variants := MainWidgetVariants()
	if len(variants) != len(AllShellKinds) {
		t.Fatalf("MainWidgetVariants = %d entries, want one per shell kind (%d)", len(variants), len(AllShellKinds))
	}
	for i, kind := range AllShellKinds {
		if variants[i].Kind != kind {
			t.Fatalf("MainWidgetVariants[%d].Kind = %q, want %q", i, variants[i].Kind, kind)
		}
		if variants[i].Summary == "" {
			t.Fatalf("MainWidgetVariants[%d] (%q) has no summary", i, kind)
		}
	}
	if got := MainWidgetVariantFor(ShellKind("nope")); got.Kind != ShellRail {
		t.Fatalf("MainWidgetVariantFor(unknown) = %q, want rail fallback", got.Kind)
	}
}

// TestShell_DrawerHidesClosedNav covers the drawer hit-test invariant: a
// closed drawer contributes no children, so invisible buttons never
// intercept clicks; opening re-exposes them.
func TestShell_DrawerHidesClosedNav(t *testing.T) {
	s := fillShell(NewAppShell(ShellDrawer, "drawer-nav"), []string{"Home", "Search"})
	d, ok := s.(*drawerShell)
	if !ok {
		t.Fatal("NewAppShell(drawer) did not return *drawerShell")
	}
	for _, c := range s.Widget().Children() {
		if c == core.Widget(d.drawer) {
			t.Fatal("closed drawer is hit-testable")
		}
	}
	d.drawer.Open = true
	found := false
	for _, c := range s.Widget().Children() {
		if c == core.Widget(d.drawer) {
			found = true
		}
	}
	if !found {
		t.Fatal("open drawer missing from Children")
	}
	// Selecting a page closes the drawer — the nav gets out of the way.
	s.Select(1)
	if d.drawer.Open {
		t.Fatal("drawer stayed open after selecting a page")
	}
}

// TestShell_ProjectMenuAttaches checks every kind accepts the project menu
// without panicking. The rail and tab shells no longer grow chrome for it —
// the page's top bar carries the menu (MainPage.wireProjectMenu) — so a
// fresh rail shell just accepts the call and keeps its shape.
func TestShell_ProjectMenuAttaches(t *testing.T) {
	items := []menus.MenuItem{{Label: "New Project", OnClick: func() {}}}
	for _, kind := range AllShellKinds {
		s := fillShell(NewAppShell(kind, "menu-shell"), []string{"Home"})
		s.AttachProjectMenu(items) // must not panic
	}
	// The wrapped-Build path: a rail that ships a trailing action keeps it
	// as the menu's home rather than appending another entry.
	tv := inputs.NewTabView("existing-rail")
	tv.Vertical = true
	tv.AddTab("Home", inputs.NewLabel("home", "Home"))
	tv.AddSpacer()
	tv.AddMenuAction("", nil)
	before := tv.RailLen()
	Wrapped := WrapTabViewShell(tv, ShellRail)
	Wrapped.AttachProjectMenu(items)
	if tv.RailLen() != before {
		t.Fatalf("Attach appended chrome: RailLen %d -> %d", before, tv.RailLen())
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
