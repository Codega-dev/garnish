package wikipage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// phone is the page in a window as narrow as a phone's: the chat covers the page while
// it is open, and the dialogs take the window's width, with a list above what it lists
// and not beside it.
//
// **invariant:** the sizes the page is built with are kept in sheet, wide and widths, and
// it gets them back.
type phone struct {
	on, covered bool
	sheet       int
	wide        map[core.Widget]core.SizeHints
	widths      []dialogs.DialogMaxWidth // of the dialogs, as in modals
}

// Layout implements core.Widget.
func (p *Page) Layout(r render.Rect) {
	if r.W > 0 {
		p.arrange(r.W, float64(r.W) < float64(core.BreakpointSm)*render.UIScale())
	}
	p.BaseWidget.Layout(r)
}

func (p *Page) arrange(w int, narrow bool) {
	sheet, _ := p.lookup("wiki-chat-sheet").(*inputs.Drawer)
	if sheet == nil {
		return
	}
	ph := &p.phone
	if narrow != ph.on {
		ph.on = narrow
		if narrow {
			ph.sheet = sheet.Size
		} else {
			sheet.Size = ph.sheet
		}
		p.lookup("wiki-chat-head").Base().SetVisible(narrow)
		for _, d := range []string{"wiki-drafts", "wiki-history"} {
			p.stack(d, narrow)
		}
		for i, d := range p.modals {
			d.FullWidth = narrow
			if narrow {
				ph.widths = append(ph.widths[:i], d.MaxWidthVariant)
				d.MaxWidthVariant = dialogs.DialogMaxWidthNone // the window is the limit
			} else {
				d.MaxWidthVariant = ph.widths[i]
			}
		}
	}
	if narrow {
		sheet.Size = w
	}
	if covered := narrow && sheet.Open; covered != ph.covered {
		ph.covered = covered
		p.docs.SetVisible(!covered)
	}
}

// stack puts the list of a dialog above its other part, or beside it again.
func (p *Page) stack(dialog string, narrow bool) {
	space := theme.Active().Tokens.Space
	row := p.lookup(dialog + "-row").(*inputs.Container)
	if narrow {
		row.SetLayout(layout.NewVerticalLayout(space(theme.GapUnitDefault)))
	} else {
		row.SetLayout(layout.NewHorizontalLayout(space(theme.GapUnitLoose)))
	}
	if p.phone.wide == nil {
		p.phone.wide = map[core.Widget]core.SizeHints{}
	}
	for part, height := range map[string]int{"-list": space(36), "-side": space(80)} {
		w := p.lookup(dialog + part)
		if narrow {
			p.phone.wide[w] = w.Base().Hints
			w.Base().Hints = core.SizeHints{StretchH: 1}
			w.Base().SetFixedSize(0, height)
		} else {
			w.Base().Hints = p.phone.wide[w]
		}
	}
}

// uncover closes a chat that covers the page, for what is about to show there.
func (p *Page) uncover() {
	if p.phone.covered {
		p.toggleChat()
	}
}
