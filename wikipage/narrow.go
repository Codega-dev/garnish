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
	wide        [2]core.SizeHints        // of the history dialog's parts
	widths      []dialogs.DialogMaxWidth // of the dialogs, as in modals
}

// Layout implements core.Widget.
func (p *Page) Layout(r render.Rect) {
	if r.W > 0 {
		p.arrange(r.W, float64(r.W) < float64(core.BreakpointSm)*render.UIScale())
	}
	p.BaseWidget.Layout(r)
	if p.listing {
		p.docs.Layout(r) // the bar and the host go by whether it is narrow
	}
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
		p.stackHistory(narrow)
		p.syncDrafts()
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
		p.docs.SetVisible(!covered && !p.listing)
		p.find("wiki-drafts").SetVisible(!covered && p.listing)
	}
}

// stackHistory puts the list of the history dialog above its other part, or beside it
// again.
func (p *Page) stackHistory(narrow bool) {
	space := theme.Active().Tokens.Space
	row := p.lookup("wiki-history-row").(*inputs.Container)
	if narrow {
		row.SetLayout(layout.NewVerticalLayout(space(theme.GapUnitDefault)))
	} else {
		row.SetLayout(layout.NewHorizontalLayout(space(theme.GapUnitLoose)))
	}
	for i, height := range []int{space(36), space(80)} {
		w := p.find([]string{"wiki-history-list", "wiki-history-side"}[i])
		if narrow {
			p.phone.wide[i] = w.Hints
			w.Hints = core.SizeHints{StretchH: 1}
			w.SetFixedSize(0, height)
		} else {
			w.Hints = p.phone.wide[i]
		}
	}
}

// uncover takes away what is in the place of the page, a chat on a phone or the list of
// drafts, for what is about to show there.
func (p *Page) uncover() {
	if p.phone.covered {
		p.toggleChat()
	}
	if p.listing {
		p.showDrafts(false)
		p.newRef = true // the address was the list's
	}
}

// uncoverBar shows the page behind the list of drafts, for a message in its bar.
func (p *Page) uncoverBar() {
	if p.listing {
		p.closeDrafts()
	}
}
