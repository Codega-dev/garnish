package pages

import (
	"fmt"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
)

// drawerBarHeight is the top bar strip; drawerWidth the nav drawer extent.
const (
	drawerBarHeight = 48
	drawerWidth     = 240 // Build's drawer.Size = 240 must match
)

// drawerShell is an AppShell with hamburger navigation: a top bar (menu
// button + title + project menu) over the content stack, with page buttons
// in a temporary drawer overlaying from the left.
//
// Selecting a page closes the drawer. There is no scrim/outside-click
// dismiss in v1 — the hamburger toggles, like the nav buttons.
//
// **invariant:** pages in the stack and buttons in the drawer stay aligned
// by index; exactly one page is active; Children hides the closed drawer so
// invisible buttons never hit-test.
type drawerShell struct {
	*core.BaseWidget
	bar        *inputs.Container
	menuBtn    *inputs.Button
	title      *inputs.Label
	projectBtn *inputs.Button
	stack      *inputs.StackedWidget
	drawer     *inputs.Drawer
	nav        *inputs.ButtonGroup
	navBtns    []*inputs.Button
}

var _ AppShell = (*drawerShell)(nil)

// NewDrawerShell builds an empty hamburger-drawer shell.
func NewDrawerShell(id string) AppShell {
	s := &drawerShell{BaseWidget: core.NewBaseWidget(id)}
	s.SetSelf(s)

	s.Build()
	s.bar = core.FindByID(s, id+"-bar").(*inputs.Container)
	s.menuBtn = core.FindByID(s, id+"-menu").(*inputs.Button)
	s.title = core.FindByID(s, id+"-title").(*inputs.Label)
	s.projectBtn = core.FindByID(s, id+"-project").(*inputs.Button)
	s.stack = core.FindByID(s, id+"-stack").(*inputs.StackedWidget)
	s.drawer = core.FindByID(s, id+"-drawer").(*inputs.Drawer)
	s.nav = core.FindByID(s, id+"-nav").(*inputs.ButtonGroup)

	s.menuBtn.SubscribeClicked(func() {
		s.drawer.Toggle()
		s.Repaint()
	})
	return s
}

func (s *drawerShell) Kind() ShellKind     { return ShellDrawer }
func (s *drawerShell) Widget() core.Widget { return s }

func (s *drawerShell) AddPage(title, icon string, content core.Widget) {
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

func (s *drawerShell) PageCount() int           { return s.stack.Count() }
func (s *drawerShell) PageAt(i int) core.Widget { return s.stack.PageAt(i) }
func (s *drawerShell) Active() int              { return s.stack.Active }

func (s *drawerShell) Select(i int) {
	if i < 0 || i >= s.stack.Count() {
		return
	}
	s.stack.Select(i)
	s.nav.Select(i)
	// Any navigation dismisses the drawer — the nav gets out of the way
	// whether the user tapped a button or the app routed programmatically.
	s.drawer.Open = false
	s.Repaint()
}

func (s *drawerShell) SetPageTitle(i int, title string) {
	if i < 0 || i >= len(s.navBtns) || s.navBtns[i] == nil {
		return
	}
	s.navBtns[i].Text = title
	s.navBtns[i].Repaint()
}

func (s *drawerShell) SetPageIcon(i int, icon string) {
	if i < 0 || i >= len(s.navBtns) || s.navBtns[i] == nil {
		return
	}
	s.navBtns[i].SetStartIcon(icon)
}

func (s *drawerShell) SubscribePageChanged(fn func(int)) func() {
	return s.stack.SubscribePageChanged(fn)
}

// AttachProjectMenu installs items on the top bar's trailing menu button.
func (s *drawerShell) AttachProjectMenu(items []menus.MenuItem) {
	s.projectBtn.Menu = items
}

// SetTitle names the app in the top bar.
func (s *drawerShell) SetTitle(title string) { s.title.SetText(title) }

// Update eases the drawer slide toward its open/closed target.
func (s *drawerShell) Update() { s.drawer.Update() }

func (s *drawerShell) Measure(c render.Constraints) render.Size {
	barSz := s.bar.Measure(c)
	stackSz := s.stack.Measure(c)
	natural := render.Size{W: stackSz.W, H: barSz.H + stackSz.H}
	if barSz.W > natural.W {
		natural.W = barSz.W
	}
	return s.ClampToHints(natural, c)
}

func (s *drawerShell) Layout(r render.Rect) {
	s.SetBounds(r)
	barH := drawerBarHeight
	if barH > r.H {
		barH = r.H
	}
	s.bar.Layout(render.Rect{X: r.X, Y: r.Y, W: r.W, H: barH})
	s.stack.Layout(render.Rect{X: r.X, Y: r.Y + barH, W: r.W, H: r.H - barH})
	s.drawer.Layout(render.Rect{X: r.X, Y: r.Y, W: drawerWidth, H: r.H})
}

func (s *drawerShell) Draw(surface canvas.Surface) {
	s.bar.Draw(surface)
	s.stack.Draw(surface)
	if s.drawer.Open {
		s.drawer.Draw(surface)
	}
}

// Children exposes the declared children (bar, stack, drawer), leaving out
// the drawer while it is closed — a closed drawer must not intercept hits.
func (s *drawerShell) Children() []core.Widget {
	all := s.BaseWidget.Children()
	if s.drawer == nil || s.drawer.Open {
		return all
	}
	out := make([]core.Widget, 0, len(all))
	for _, c := range all {
		if c != core.Widget(s.drawer) {
			out = append(out, c)
		}
	}
	return out
}

// AllChildren lists every declared child, the drawer included, so FindByID
// resolves nav and inactive pages regardless of drawer state.
func (s *drawerShell) AllChildren() []core.Widget {
	return s.BaseWidget.Children()
}
