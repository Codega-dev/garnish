package pages

import (
	"fmt"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
)

// topbarShell is an AppShell with a title bar: the top bar names the app,
// carries one button per page, and ends in the project menu, with the
// content stack below (M3 small top app bar with inline destinations).
// There is no tab strip and no drawer — navigation lives in the bar itself.
//
// **invariant:** pages in the stack and buttons in the bar stay aligned by
// index; exactly one page is active; the bar is always hit-testable.
type topbarShell struct {
	*core.BaseWidget
	bar        *inputs.Container
	title      *inputs.Label
	nav        *inputs.ButtonGroup
	navBtns    []*inputs.Button
	projectBtn *inputs.Button
	stack      *inputs.StackedWidget
}

var _ AppShell = (*topbarShell)(nil)

// NewTopBarShell builds an empty top-bar shell.
func NewTopBarShell(id string) AppShell {
	s := &topbarShell{BaseWidget: core.NewBaseWidget(id)}
	s.SetSelf(s)
	s.Build()
	s.bar, _ = core.FindByID(s, id+"-bar").(*inputs.Container)
	s.title, _ = core.FindByID(s, id+"-title").(*inputs.Label)
	s.nav, _ = core.FindByID(s, id+"-nav").(*inputs.ButtonGroup)
	s.projectBtn, _ = core.FindByID(s, id+"-project").(*inputs.Button)
	s.stack, _ = core.FindByID(s, id+"-stack").(*inputs.StackedWidget)
	return s
}

func (s *topbarShell) Kind() ShellKind     { return ShellTopBar }
func (s *topbarShell) Widget() core.Widget { return s }

func (s *topbarShell) AddPage(title, icon string, content core.Widget) {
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

func (s *topbarShell) PageCount() int           { return s.stack.Count() }
func (s *topbarShell) PageAt(i int) core.Widget { return s.stack.PageAt(i) }
func (s *topbarShell) Active() int              { return s.stack.Active }

func (s *topbarShell) Select(i int) {
	if i < 0 || i >= s.stack.Count() {
		return
	}
	s.stack.Select(i)
	s.nav.Select(i)
}

func (s *topbarShell) SetPageTitle(i int, title string) {
	if i < 0 || i >= len(s.navBtns) || s.navBtns[i] == nil {
		return
	}
	s.navBtns[i].Text = title
	s.navBtns[i].Repaint()
}

func (s *topbarShell) SetPageIcon(i int, icon string) {
	if i < 0 || i >= len(s.navBtns) || s.navBtns[i] == nil {
		return
	}
	s.navBtns[i].SetStartIcon(icon)
}

func (s *topbarShell) SubscribePageChanged(fn func(int)) func() {
	return s.stack.SubscribePageChanged(fn)
}

// AttachProjectMenu installs items on the top bar's trailing menu button.
func (s *topbarShell) AttachProjectMenu(items []menus.MenuItem) {
	s.projectBtn.Menu = items
}

// SetTitle names the app in the top bar.
func (s *topbarShell) SetTitle(title string) { s.title.SetText(title) }

func (s *topbarShell) Measure(c render.Constraints) render.Size {
	barSz := s.bar.Measure(c)
	stackSz := s.stack.Measure(c)
	natural := render.Size{W: stackSz.W, H: barSz.H + stackSz.H}
	if barSz.W > natural.W {
		natural.W = barSz.W
	}
	return s.ClampToHints(natural, c)
}

func (s *topbarShell) Layout(r render.Rect) {
	s.SetBounds(r)
	barH := drawerBarHeight
	if barH > r.H {
		barH = r.H
	}
	s.bar.Layout(render.Rect{X: r.X, Y: r.Y, W: r.W, H: barH})
	s.stack.Layout(render.Rect{X: r.X, Y: r.Y + barH, W: r.W, H: r.H - barH})
}

func (s *topbarShell) Draw(surface canvas.Surface) {
	s.bar.Draw(surface)
	s.stack.Draw(surface)
}
