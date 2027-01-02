package wikipage

import (
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// phone is the page in a window as narrow as a phone's: the chat covers the page while
// it is open, and the dialogs take the window's width.
//
// **invariant:** the sizes the page is built with are kept in sheet and widths, and
// it gets them back.
type phone struct {
	on, covered bool
	sheet       int
	widths      []dialogs.DialogMaxWidth // of the dialogs, as in modals
}

// Layout implements core.Widget.
func (p *Page) Layout(r render.Rect) {
	if r.W > 0 {
		p.arrange(r.W, float64(r.W) < float64(core.BreakpointSm)*render.UIScale())
	}
	p.BaseWidget.Layout(r)
	if p.pane != "" {
		// The bar and the host go by whether it is narrow. Laying it out here, after it was
		// laid out without room, would have a long document wrapped again in every frame.
		p.docs.ArrangeFor(r.W)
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
		p.docs.SetVisible(!covered && p.pane == "")
		if p.pane != "" {
			p.find(p.pane).SetVisible(!covered)
		}
	}
}

// setDialogWidth has d be at most w wide, on a phone from when the window is wider again.
func (p *Page) setDialogWidth(d *dialogs.Dialog, w dialogs.DialogMaxWidth) {
	if i := slices.Index(p.modals, d); p.phone.on && i >= 0 {
		p.phone.widths[i] = w
		return
	}
	d.MaxWidthVariant = w
}

// uncover takes away what is in the place of the page, a chat on a phone or what
// Page.pane names, for what is about to show there.
func (p *Page) uncover() {
	if p.phone.covered {
		p.toggleChat()
	}
	if p.pane != "" {
		p.showPane("")
		p.newRef = true // the address was its own
	}
}

// uncoverBar shows the page behind the list of drafts or the search, for a message in its bar.
func (p *Page) uncoverBar() {
	if p.pane != "" {
		p.closePane()
	}
}
