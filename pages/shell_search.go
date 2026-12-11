package pages

import (
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
)

// searchShell is an AppShell with a search header: a top bar carrying a
// search field and the project menu, with pages switching in a primary tab
// strip underneath (M3 search + tabs). Hosts subscribe to the search field
// to filter the active page; the shell itself only routes pages. The chrome
// is declared in shell_search.glimmer.go.
//
// **invariant:** pages in the tab strip stay aligned by page index; exactly
// one page is active; the search bar never disturbs the page order.
type searchShell struct {
	*core.BaseWidget
	bar        *inputs.Container
	search     *inputs.TextInput
	projectBtn *inputs.Button
	tabs       *inputs.TabView
}

var _ AppShell = (*searchShell)(nil)

// NewSearchShell builds an empty search-header shell.
func NewSearchShell(id string) AppShell {
	s := &searchShell{BaseWidget: core.NewBaseWidget(id)}
	s.SetSelf(s)

	s.Build()
	s.bar, _ = core.FindByID(s, id+"-bar").(*inputs.Container)
	s.search, _ = core.FindByID(s, id+"-search").(*inputs.TextInput)
	s.projectBtn, _ = core.FindByID(s, id+"-project").(*inputs.Button)
	s.tabs, _ = core.FindByID(s, id+"-tabs").(*inputs.TabView)
	return s
}

func (s *searchShell) Kind() ShellKind     { return ShellSearch }
func (s *searchShell) Widget() core.Widget { return s }

func (s *searchShell) AddPage(title, icon string, content core.Widget) {
	s.tabs.AddTab(title, content)
	if icon != "" {
		s.tabs.SetTabIcon(s.tabs.Stack().Count()-1, icon)
	}
}

func (s *searchShell) PageCount() int           { return s.tabs.Stack().Count() }
func (s *searchShell) PageAt(i int) core.Widget { return s.tabs.Stack().PageAt(i) }
func (s *searchShell) Active() int              { return s.tabs.Stack().Active }

func (s *searchShell) Select(i int) {
	if i < 0 || i >= s.PageCount() {
		return
	}
	s.tabs.Select(i)
}

func (s *searchShell) SetPageTitle(i int, title string) {
	s.tabs.SetTabLabel(i, title)
}

func (s *searchShell) SetPageIcon(i int, icon string) {
	s.tabs.SetTabIcon(i, icon)
}

func (s *searchShell) SubscribePageChanged(fn func(int)) func() {
	return s.tabs.SubscribeTabChanged(func(tabIdx int) {
		if tabIdx < 0 || tabIdx >= s.PageCount() {
			return
		}
		fn(tabIdx)
	})
}

// AttachProjectMenu installs items on the search bar's trailing menu button.
func (s *searchShell) AttachProjectMenu(items []menus.MenuItem) {
	s.projectBtn.Menu = items
}

// SearchInput exposes the header search field so hosts can subscribe to it.
func (s *searchShell) SearchInput() *inputs.TextInput { return s.search }

// SetSearchPlaceholder names what the search field is searching.
func (s *searchShell) SetSearchPlaceholder(placeholder string) {
	s.search.SetPlaceholder(placeholder)
}

// SubscribeSearchChanged fires fn with the field text on every edit.
func (s *searchShell) SubscribeSearchChanged(fn func(string)) func() {
	return s.search.SubscribeChanged(fn)
}

func (s *searchShell) Measure(c render.Constraints) render.Size {
	barSz := s.bar.Measure(c)
	tabsSz := s.tabs.Measure(c)
	natural := render.Size{W: tabsSz.W, H: barSz.H + tabsSz.H}
	if barSz.W > natural.W {
		natural.W = barSz.W
	}
	return s.ClampToHints(natural, c)
}

func (s *searchShell) Layout(r render.Rect) {
	s.SetBounds(r)
	barH := drawerBarHeight
	if barH > r.H {
		barH = r.H
	}
	s.bar.Layout(render.Rect{X: r.X, Y: r.Y, W: r.W, H: barH})
	s.tabs.Layout(render.Rect{X: r.X, Y: r.Y + barH, W: r.W, H: r.H - barH})
}

func (s *searchShell) Draw(surface canvas.Surface) {
	s.bar.Draw(surface)
	s.tabs.Draw(surface)
}
