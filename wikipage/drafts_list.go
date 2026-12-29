package wikipage

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// listDrafts binds the list of drafts, which takes the place of the pages: a row for each
// draft with how it is doing and what can be done with it, and its details in the row on
// request.
//
// **invariant:** the pages stay open behind it, with their unsaved text.
func (p *Page) listDrafts() {
	p.listed = data.NewStrings()
	p.lookup("wiki-drafts-list").(*inputs.Container).SetSource(data.NewStringsRows(p.listed), func() (core.Widget, func(data.Row)) {
		r := newDraftRow(p)
		return r, func(row data.Row) { r.show(files.Ref(row.Label)) }
	})
}

// syncDrafts shows the drafts as last listed. A row that stays keeps its open details
// and the keyboard.
func (p *Page) syncDrafts() {
	if !p.listing {
		return
	}
	for i := p.listed.Len() - 1; i >= 0; i-- {
		if p.draftRow(files.Ref(p.listed.At(i))) == nil {
			p.listed.Remove(i)
		}
	}
	for i, d := range p.drafts {
		if at := slices.Index(p.listed.All(), string(d.ID)); at < 0 {
			p.listed.Insert(i, string(d.ID))
		} else {
			p.listed.SetAt(at, string(d.ID))
		}
	}
	icon, title, hint, action := "edit_note", "No drafts", "A draft holds changes to pages until somebody publishes them.", ""
	switch {
	case !p.draftsIn:
		icon, title, hint = "hourglass_empty", "Loading the drafts…", ""
	case p.draftsErr != nil:
		icon, title, hint, action = "error", "The drafts could not be listed", plain(p.draftsErr), "Try again"
	case p.access.Edit:
		action = "New draft"
	}
	state := p.lookup("wiki-drafts-state").(*inputs.EmptyState)
	state.SetIcon(icon)
	state.SetTitle(title)
	state.SetHint(hint)
	state.SetAction(action, "")
	list := p.draftsIn && p.draftsErr == nil && len(p.drafts) > 0
	state.SetVisible(!list)
	p.find("wiki-drafts-scroll").SetVisible(list)
}

// draftsAction is the button shown instead of a list.
func (p *Page) draftsAction() {
	if p.draftsErr != nil {
		p.loadDrafts()
		return
	}
	p.openEdit()
}

// DraftRow is one draft of the list. Its shape is declared in draft_row.glimmer.go.
type DraftRow struct {
	*core.BaseWidget
	page *Page
	ref  files.Ref
	// served is the plugin's screen in the details, nil without one.
	served ServedView
}

func newDraftRow(p *Page) *DraftRow {
	r := &DraftRow{BaseWidget: core.NewBaseWidget("wiki-draft-row"), page: p}
	r.SetSelf(r)
	r.Build()
	return r
}

func (r *DraftRow) find(id string) core.Widget { return core.FindByID(r, id) }

func (r *DraftRow) button(id string) *inputs.Button { return r.find(id).(*inputs.Button) }

// show draws the draft ref as last listed. On a phone the name is what opens it, and
// the errors are said in words, so that the name has room.
func (r *DraftRow) show(ref files.Ref) {
	p := r.page
	d := p.draftRow(ref)
	if d == nil {
		return
	}
	r.ref = ref
	r.find("wiki-draft-rule").Base().SetVisible(p.drafts[0].ID != ref)
	r.find("wiki-draft-name").(*inputs.Link).SetText(cmp.Or(d.Name, string(ref)))
	errs, status := d.Errors != nil && *d.Errors > 0, p.draftStatus(*d)
	chip := r.find("wiki-draft-errors").(*inputs.Chip)
	chip.SetText(status[0])
	chip.SetVisible(errs && !p.phone.on)
	if d.Errors != nil && (!errs || !p.phone.on) {
		status = status[1:]
	}
	who := "Made by " + cmp.Or(d.CreatorName, d.Creator, "somebody")
	if d.Created != "" {
		who += ", " + shortTime(d.Created)
	}
	r.find("wiki-draft-who").(*inputs.Label).SetText(strings.Join(append([]string{who}, status...), " · "))

	r.button("wiki-draft-edit").SetVisible(p.access.Edit && !p.phone.on)
	r.button("wiki-draft-publish").SetVisible(p.access.Publish)
	r.button("wiki-draft-discard").SetVisible(p.access.Edit)
	if r.find("wiki-draft-details").Base().IsVisible() {
		r.load()
	}
}

func (r *DraftRow) open()    { r.page.openListed(r.ref) }
func (r *DraftRow) publish() { r.page.publishDraft(r.ref) }
func (r *DraftRow) discard() { r.page.discard(r.ref) }

// toggle shows and hides the details.
func (r *DraftRow) toggle() {
	details, more := r.find("wiki-draft-details"), r.button("wiki-draft-more")
	if details.Base().IsVisible() {
		details.Base().SetVisible(false)
		more.SetIconName("expand_more")
		more.SetTooltip("Show details")
		return
	}
	details.Base().SetVisible(true)
	more.SetIconName("expand_less")
	more.SetTooltip("Hide details")
	if r.served == nil && !r.find("wiki-draft-own").Base().IsVisible() {
		setText(r, "wiki-draft-note", "Loading…", "")
	}
	r.load()
}

// load reads the details, which has the server check the draft.
func (r *DraftRow) load() {
	p, w := r.page, r.page.wiki
	p.withViews(func() {
		w.DraftDetails(r.ref, func(row map[string]any, err error) {
			if p.wiki != w || p.draftRow(r.ref) == nil {
				return
			}
			if err != nil {
				setText(r, "wiki-draft-note", "This draft could not be read: "+plain(err), "")
				return
			}
			setText(r, "wiki-draft-note", "", "")
			r.setDetails(p.draftText(row))
		})
	})
}

// setDetails shows a wiki.draft.details answer: in the plugin's screen where the host
// draws those, else in the row's own words.
func (r *DraftRow) setDetails(row map[string]any) {
	if r.served == nil {
		if r.served = r.page.served("drafts", map[string]func(){"draft.publish": r.publish, "draft.discard": r.discard}); r.served != nil {
			// The row has these.
			for _, id := range []string{"wiki-drafts-heading", "wiki-drafts-name", "wiki-drafts-actions"} {
				if w := core.FindByID(r.served, id); w != nil {
					w.Base().SetVisible(false)
				}
			}
			slot := r.find("wiki-draft-served").(*inputs.Container)
			slot.SetVisible(true)
			stamp(slot, r.served)
		}
	}
	if r.served != nil {
		r.served.SetRow(row)
		return
	}
	r.find("wiki-draft-own").Base().SetVisible(true)
	changed := "Last changed " + text(row, "updated")
	if to := cmp.Or(text(row, "assignee_name"), text(row, "assignee")); to != "" {
		changed += ", assigned to " + to
	}
	setText(r, "wiki-draft-changed", changed, "")
	setText(r, "wiki-draft-pages", text(row, "pages"), "No pages changed yet")
	setText(r, "wiki-draft-check-error", text(row, "error"), "")
	setText(r, "wiki-draft-comments", text(row, "comments_text"), "No comments")
}

// OpenDrafts shows the wiki's drafts in the place of the pages, as "Drafts…" in the
// page's menu does. The pages stay open behind them.
func (p *Page) OpenDrafts() {
	p.start()
	if !p.listing {
		p.uncover() // of the chat
		p.leavePage()
		p.showDrafts(true)
	}
	p.give(p.draftsAddress())
	p.loadDrafts()
}

// DraftsShown reports whether the list of drafts is in the place of the pages.
func (p *Page) DraftsShown() bool { return p.listing }

// showDrafts puts the list of drafts in the place of the pages, or takes it away.
func (p *Page) showDrafts(on bool) {
	if on == p.listing {
		return
	}
	gone := p.docs.Base()
	if !on {
		gone = p.find("wiki-drafts")
	}
	for w := dispatch.Focused(); w != nil; w = w.Parent() {
		if w.Base() == gone {
			p.focus(nil) // keys would go to what nobody sees
			break
		}
	}
	p.listing = on
	p.find("wiki-drafts").SetVisible(on)
	p.docs.SetVisible(!on && !p.phone.covered)
	p.syncDrafts()
}

// closeDrafts shows the page behind the list again, or the front page.
func (p *Page) closeDrafts() {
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
