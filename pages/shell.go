package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/theme"
)

// Every shell implementation is a nav.PageHost as is: AppShell addresses
// pages by page index with the same Active/Select/SubscribePageChanged
// shape, so the router drives any shell with no adapter. These assertions
// pin that — a shell that stops satisfying PageHost breaks bookmarks.
var (
	_ nav.PageHost = (*tabViewShell)(nil)
	_ nav.PageHost = (*drawerShell)(nil)
	_ nav.PageHost = (*sidebarShell)(nil)
	_ nav.PageHost = (*searchShell)(nil)
	_ nav.PageHost = (*topbarShell)(nil)
)

// ShellKind names the top-level layout a project uses. The kind decides
// only the navigation chrome — the page set is identical, so swapping the
// kind re-skins the app without touching page code. The six kinds are the
// MainWidget variant set (see shell_variants.go): the New Project wizard
// offers them in AllShellKinds order, and the scaffold emits the matching
// main_widget Build template for the picked variant.
//
// Keep this in garnish: app shells are a garnish-only concept (CanvasNode,
// palette catalogs, and the project document model must not leak into
// glimmer either).
type ShellKind string

const (
	// ShellRail is the compact icon-only left nav rail (M3 navigation rail).
	ShellRail ShellKind = "rail"
	// ShellTopTabs is a horizontal tab strip above the content.
	ShellTopTabs ShellKind = "top-tabs"
	// ShellDrawer is a hamburger button opening a temporary nav drawer.
	ShellDrawer ShellKind = "drawer"
	// ShellSidebar is an always-visible labeled left sidebar (a permanent
	// nav drawer) beside the content. For wide desktop apps where the
	// icon-only rail hides too much.
	ShellSidebar ShellKind = "sidebar"
	// ShellSearch is a search header over a tabbed content stack: the top
	// bar carries a search field, pages switch underneath it.
	ShellSearch ShellKind = "search-header"
	// ShellTopBar is a title bar with inline page buttons over the content
	// stack: the bar names the app and navigates, with no tab strip and no
	// drawer.
	ShellTopBar ShellKind = "top-bar"
)

// AllShellKinds lists every shell kind in picker order.
var AllShellKinds = []ShellKind{ShellRail, ShellTopTabs, ShellDrawer, ShellSidebar, ShellSearch, ShellTopBar}

// ParseShellKind maps a persisted shell name back to a kind, defaulting to
// the rail when the name is unknown so an old or hand-edited project still
// opens.
func ParseShellKind(s string) ShellKind {
	switch ShellKind(s) {
	case ShellTopTabs, ShellDrawer, ShellSidebar, ShellSearch, ShellTopBar:
		return ShellKind(s)
	default:
		return ShellRail
	}
}

// AppShell is the navigation container a project's pages live in. Pages are
// addressed by page index (position in the page list), never by rail index:
// TabView rails carry trailing spacer/action entries that shift rail indices,
// and the drawer has no rail at all. Implementations translate internally.
//
// **invariant:** PageCount() pages are always reachable; exactly one is
// active; SelectPage(i) with 0 <= i < PageCount() makes page i active and
// publishes exactly once via SubscribePageChanged.
type AppShell interface {
	// Kind reports which navigation chrome this shell renders.
	Kind() ShellKind
	// Widget returns the live widget to parent into the tree.
	Widget() core.Widget
	// AddPage appends a page with its nav title and icon (icon may be "").
	AddPage(title, icon string, content core.Widget)
	// PageCount reports the number of pages.
	PageCount() int
	// PageAt returns the page at page index i, or nil when out of range.
	PageAt(i int) core.Widget
	// Active returns the active page index.
	Active() int
	// Select makes page i active; out-of-range or already-active is a no-op.
	Select(i int)
	// SetPageTitle renames the nav entry for page i.
	SetPageTitle(i int, title string)
	// SetPageIcon re-icons the nav entry for page i ("" clears).
	SetPageIcon(i int, icon string)
	// SubscribePageChanged fires fn with the new page index on selection.
	SubscribePageChanged(fn func(int)) func()
	// AttachProjectMenu installs the trailing project menu ("New Page…",
	// "New Project") into the shell's chrome, whatever shape that takes.
	AttachProjectMenu(items []menus.MenuItem)
}

// newShellProjectButton builds the trailing project-menu button every shell
// bar carries: an empty-text icon button dressed with the shell's menu glyph
// and its hover tooltip. One constructor so the three shells don't drift —
// each passes its own widget id, glyph and tooltip (the drawer reuses the
// hamburger glyph, the sidebar and top bar the overflow glyph).
func newShellProjectButton(id, icon, tooltip string) *inputs.Button {
	btn := inputs.NewButton(id, "")
	btn.SetVariant(theme.ButtonIcon)
	btn.SetStartIcon(icon)
	btn.SetTooltip(tooltip)
	return btn
}

// ShellPageIndex returns the first page index whose content satisfies pred,
// or -1. Match by type, not position, so a shell reorder stays correct.
func ShellPageIndex(s nav.PageHost, pred func(core.Widget) bool) int {
	if s == nil {
		return -1
	}
	if sh, ok := s.(*inputs.AppShell); ok && sh == nil {
		return -1
	}
	for i := 0; i < s.PageCount(); i++ {
		if p := s.PageAt(i); p != nil && pred(p) {
			return i
		}
	}
	return -1
}

// shellPageOf returns the shell's first page of type T, the zero T when the
// shell is nil or holds none.
func shellPageOf[T core.Widget](s nav.PageHost) T {
	var zero T
	if s == nil {
		return zero
	}
	if sh, ok := s.(*inputs.AppShell); ok && sh == nil {
		return zero
	}
	for i := 0; i < s.PageCount(); i++ {
		if p, ok := s.PageAt(i).(T); ok {
			return p
		}
	}
	return zero
}

// ShellSelectWhere selects the first page satisfying pred. Reports whether
// one was found.
func ShellSelectWhere(s nav.PageHost, pred func(core.Widget) bool) bool {
	if s == nil {
		return false
	}
	if sh, ok := s.(*inputs.AppShell); ok && sh == nil {
		return false
	}
	if i := ShellPageIndex(s, pred); i >= 0 {
		s.Select(i)
		return true
	}
	return false
}
