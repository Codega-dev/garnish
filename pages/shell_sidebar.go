package pages

import (
	"fmt"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
)

// sidebarWidth is the always-visible nav extent.
//
// Build's `sidebar.Size = 240` in shell_sidebar.glimmer.go must match.
const sidebarWidth = 240

// shellSidebar is an AppShell with permanent navigation: a labeled nav
// sidebar pinned to the left of the content stack (M3 permanent navigation
// drawer). There is nothing to open or close — every destination is always
// one click away, which suits wide desktop apps where the icon-only rail
// hides too much.
//
// The sidebar header carries the app title and the project menu button, so
// AddPage order never disturbs the menu placement: pages append to the nav
// list below the header.
//
// **invariant:** pages in the stack and buttons in the nav stay aligned by
// index; exactly one page is active; the sidebar is always hit-testable.
type shellSidebar struct {
	*core.BaseWidget
	drawer     *inputs.Drawer
	title      *inputs.Label
	projectBtn *inputs.Button
	nav        *inputs.ButtonGroup
	navBtns    []*inputs.Button
	stack      *inputs.StackedWidget
}

// sidebarShell is the historic spelling of shellSidebar: the behaviour
// file's stem (shell_sidebar.go) predates the type name, and out-of-tree
// callers still assert the old spelling. It is an alias so both names
// denote the same widget and existing assertions keep compiling.
type sidebarShell = shellSidebar

var _ AppShell = (*shellSidebar)(nil)

// NewSidebarShell builds an empty permanent-sidebar shell.
func NewSidebarShell(id string) AppShell {
	s := &shellSidebar{BaseWidget: core.NewBaseWidget(id)}
	s.SetSelf(s)

	// The nav is a vertical ButtonGroup with the Navigation look, not a
	// button row: the group owns the exclusive selection (checked
	// destination, focus ring, theme reactivity) while the shell keeps
	// routing clicks to Select.
	s.Build()
	s.drawer = core.FindByID(s, id+"-sidebar").(*inputs.Drawer)
	s.title = core.FindByID(s, id+"-title").(*inputs.Label)
	s.projectBtn = core.FindByID(s, id+"-project").(*inputs.Button)
	s.nav = core.FindByID(s, id+"-nav").(*inputs.ButtonGroup)
	s.stack = core.FindByID(s, id+"-stack").(*inputs.StackedWidget)
	return s
}

func (s *shellSidebar) Kind() ShellKind     { return ShellSidebar }
func (s *shellSidebar) Widget() core.Widget { return s }

func (s *shellSidebar) AddPage(title, icon string, content core.Widget) {
	idx := s.stack.Count()
	s.stack.AddPage(content)
	btn := s.nav.AddButton(fmt.Sprintf("%s-nav-%d", s.ID(), idx), title)
	if icon != "" {
		btn.SetStartIcon(icon)
	}
	s.navBtns = append(s.navBtns, btn)
	if s.stack.Count() == 1 {
		// First page: mirror the stack's active page so the rail shows a
		// selection from the start. The group's Changed has no listener —
		// the shell is the source of truth — so this only paints state.
		s.nav.Select(0)
	}
	btn.SubscribeClicked(func() {
		s.Select(idx)
	})
}

func (s *shellSidebar) PageCount() int           { return s.stack.Count() }
func (s *shellSidebar) PageAt(i int) core.Widget { return s.stack.PageAt(i) }
func (s *shellSidebar) Active() int              { return s.stack.Active }

func (s *shellSidebar) Select(i int) {
	if i < 0 || i >= s.stack.Count() {
		return
	}
	s.stack.Select(i)
	s.nav.Select(i)
}

func (s *shellSidebar) SetPageTitle(i int, title string) {
	if i < 0 || i >= len(s.navBtns) || s.navBtns[i] == nil {
		return
	}
	s.navBtns[i].Text = title
	s.navBtns[i].Repaint()
}

func (s *shellSidebar) SetPageIcon(i int, icon string) {
	if i < 0 || i >= len(s.navBtns) || s.navBtns[i] == nil {
		return
	}
	s.navBtns[i].SetStartIcon(icon)
}

func (s *shellSidebar) SubscribePageChanged(fn func(int)) func() {
	return s.stack.SubscribePageChanged(fn)
}

// AttachProjectMenu installs items on the sidebar header's trailing menu
// button.
func (s *shellSidebar) AttachProjectMenu(items []menus.MenuItem) {
	s.projectBtn.Menu = items
}

// SetTitle names the app in the sidebar header.
func (s *shellSidebar) SetTitle(title string) { s.title.SetText(title) }

// Update forwards to the drawer so any slide easing runs.
func (s *shellSidebar) Update() { s.drawer.Update() }

func (s *shellSidebar) Measure(c render.Constraints) render.Size {
	stackSz := s.stack.Measure(c)
	natural := render.Size{W: sidebarWidth + stackSz.W, H: stackSz.H}
	return s.ClampToHints(natural, c)
}

func (s *shellSidebar) Layout(r render.Rect) {
	s.SetBounds(r)
	sideW := sidebarWidth
	if sideW > r.W {
		sideW = r.W
	}
	s.drawer.Layout(render.Rect{X: r.X, Y: r.Y, W: sideW, H: r.H})
	s.stack.Layout(render.Rect{X: r.X + sideW, Y: r.Y, W: r.W - sideW, H: r.H})
}

func (s *shellSidebar) Draw(surface canvas.Surface) {
	s.drawer.Draw(surface)
	s.stack.Draw(surface)
}
