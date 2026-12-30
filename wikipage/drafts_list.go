package wikipage

import (
	"strings"

	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// syncDrafts shows the plugin's page with the drafts in the place of the pages, or says why
// there is none to show yet.
//
// **invariant:** the pages stay open behind it, with their unsaved text.
func (p *Page) syncDrafts() {
	p.tongues.sync()
	if !p.DraftsShown() {
		return
	}
	icon, title, hint, action := "hourglass_empty", "Loading the drafts…", "", ""
	served := false
	switch {
	case !p.draftsIn:
	case p.draftsErr != nil:
		icon, title, hint, action = "error", "The drafts could not be listed", plain(p.draftsErr), "Try again"
	default:
		served = p.syncServedDrafts()
	}
	p.find("wiki-drafts-served").SetVisible(served)
	state := p.lookup("wiki-drafts-state").(*inputs.EmptyState)
	state.SetIcon(icon)
	state.SetTitle(title)
	state.SetHint(hint)
	state.SetAction(action, "")
	state.SetVisible(!served)
	p.syncRepoTabs()
	p.missWanted()
}

// draftsAction asks again for the drafts that could not be listed.
func (p *Page) draftsAction() { p.loadDrafts() }

// OpenDrafts shows the wiki's drafts in the place of the pages, as "Drafts…" in the
// page's menu does. The pages stay open behind them.
func (p *Page) OpenDrafts() {
	p.start()
	if !p.DraftsShown() {
		p.uncover() // of the chat, or another list
		p.leavePage()
		if l := &p.servedList; l.view != nil && l.view.Missing() {
			l.wiki = nil // the server may have it by now
		}
		p.showDrafts(true)
	}
	p.give(p.draftsAddress())
	p.loadDrafts()
	p.countDrafts()
}

// DraftsShown reports whether the list of drafts is in the place of the pages.
func (p *Page) DraftsShown() bool { return p.pane == draftsID }

// draftsID is the id of the list of drafts, as Page.pane has it.
const draftsID = "wiki-drafts"

// showDrafts puts the list of drafts in the place of the pages, or takes away what is
// there.
func (p *Page) showDrafts(on bool) {
	if on {
		p.showPane(draftsID)
		return
	}
	p.showPane("")
}

// showPane puts a list, by its id, in the place of the pages, or shows the pages again
// with "".
func (p *Page) showPane(id string) {
	if id == p.pane {
		return
	}
	gone := p.docs.Base()
	if p.pane != "" {
		gone = p.find(p.pane)
	}
	for w := dispatch.Focused(); w != nil; w = w.Parent() {
		if w.Base() == gone {
			p.focus(nil) // keys would go to what nobody sees
			break
		}
	}
	if p.pane != "" {
		gone.SetVisible(false)
	}
	if p.pane = id; id != "" {
		p.find(id).SetVisible(true)
	}
	p.docs.SetVisible(id == "" && !p.phone.covered)
	p.syncDrafts()
}

// closeDrafts shows the page behind the list again, or the front page.
func (p *Page) closeDrafts() { p.closePane() }

func (p *Page) closePane() {
	p.uncover()
	if p.active == "" {
		p.OpenHome()
		return
	}
	p.addressChanged(p.active, p.atAnchor)
}

// openListed opens a draft of the list at a page it changes: the one behind the list
// if that is one, else the first.
func (p *Page) openListed(ref files.Ref) {
	d := p.draftRow(ref)
	if ref == p.ref || d == nil {
		p.closeDrafts()
		return
	}
	pages := make([]string, len(d.Pages))
	for i, pg := range d.Pages {
		pages[i] = "/" + strings.TrimPrefix(pg, "/")
	}
	p.guard(func() {
		p.uncover()
		p.showRef(ref, pages...)
	}, nil)
}
