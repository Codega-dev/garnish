package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// tabViewShell is an AppShell backed by a glimmer TabView. Rail and top-tabs
// are the same widget in different orientations; only the constructor flags
// differ.
//
// Page indices are stack indices. Destination tabs are added before the
// trailing spacer/action entries, so for destinations rail index == stack
// index and Select translates 1:1. SubscribePageChanged guards the mapping
// so a future rail composition can't leak a spacer index to callers.
//
// **invariant:** destinations precede spacer/action entries on the rail, so
// page index i is rail index i.
type tabViewShell struct {
	kind  ShellKind
	inner *inputs.TabView
}

var _ AppShell = (*tabViewShell)(nil)

// NewRailShell builds an empty icon-only left nav rail shell.
func NewRailShell(id string) AppShell {
	tv := inputs.NewTabView(id)
	tv.RailWidth = 80
	tv.Vertical = true
	tv.IconOnly = true
	tv.NavRail = true
	return &tabViewShell{kind: ShellRail, inner: tv}
}

// NewTopTabsShell builds an empty horizontal top-tab shell.
func NewTopTabsShell(id string) AppShell {
	tv := inputs.NewTabView(id)
	tv.Emphasis = inputs.TabPrimary
	return &tabViewShell{kind: ShellTopTabs, inner: tv}
}

// WrapTabViewShell adapts an existing TabView (e.g. one Build() installed)
// into an AppShell of the given kind without rebuilding the tree.
func WrapTabViewShell(tv *inputs.TabView, kind ShellKind) AppShell {
	return &tabViewShell{kind: kind, inner: tv}
}

// TabView returns the underlying widget for callers that need rail-specific
// APIs (tests, designer tooling).
func (s *tabViewShell) TabView() *inputs.TabView { return s.inner }

func (s *tabViewShell) Kind() ShellKind          { return s.kind }
func (s *tabViewShell) Widget() core.Widget      { return s.inner }
func (s *tabViewShell) PageCount() int           { return s.inner.Stack().Count() }
func (s *tabViewShell) PageAt(i int) core.Widget { return s.inner.Stack().PageAt(i) }
func (s *tabViewShell) Active() int              { return s.inner.Stack().Active }

func (s *tabViewShell) AddPage(title, icon string, content core.Widget) {
	s.inner.AddTab(title, content)
	if icon != "" {
		s.inner.SetTabIcon(s.inner.Stack().Count()-1, icon)
	}
}

func (s *tabViewShell) Select(i int) {
	if i < 0 || i >= s.PageCount() {
		return
	}
	s.inner.Select(i)
}

func (s *tabViewShell) SetPageTitle(i int, title string) {
	s.inner.SetTabLabel(i, title)
}

func (s *tabViewShell) SetPageIcon(i int, icon string) {
	s.inner.SetTabIcon(i, icon)
}

func (s *tabViewShell) SubscribePageChanged(fn func(int)) func() {
	return s.inner.SubscribeTabChanged(func(railIdx int) {
		// Action/spacer entries never publish, but guard anyway so the
		// page-index contract holds regardless of rail composition.
		if railIdx < 0 || railIdx >= s.PageCount() {
			return
		}
		fn(railIdx)
	})
}

// AttachProjectMenu installs items on the rail's trailing action entry,
// adding the spacer + action when Build() didn't (fresh shells). Reuses the
// existing entry otherwise so designer-saved layouts keep their structure.
func (s *tabViewShell) AttachProjectMenu(items []menus.MenuItem) {
	tv := s.inner
	for i := tv.RailLen() - 1; i >= 0; i-- {
		if !tv.IsAction(i) {
			continue
		}
		if btn := tv.HeaderButton(i); btn != nil {
			btn.Menu = items
		}
		return
	}
	tv.AddSpacer()
	tv.AddMenuAction("", items)
}

// NewAppShell builds an empty shell of the given kind. Unknown kinds fall
// back to the rail so a persisted name never fails to open.
func NewAppShell(kind ShellKind, id string) AppShell {
	switch kind {
	case ShellTopTabs:
		return NewTopTabsShell(id)
	case ShellDrawer:
		return NewDrawerShell(id)
	case ShellSidebar:
		return NewSidebarShell(id)
	case ShellSearch:
		return NewSearchShell(id)
	case ShellTopBar:
		return NewTopBarShell(id)
	default:
		return NewRailShell(id)
	}
}
