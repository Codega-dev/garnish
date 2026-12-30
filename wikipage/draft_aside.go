package wikipage

import (
	"net/url"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// draftAside is what is being done to a draft beside its pages: mentioning somebody in
// its comments, following a link to its row.
type draftAside struct {
	mentions int            // counts the questions for people after an "@"; an earlier one's answer is dropped
	wanted   files.Ref      // the row to open once it is listed
	nobody   *wikifs.WikiFS // the wiki whose server does not tell this person who there is
}

// draftLink is an address other people can open: of the list of drafts, with the
// draft's details open. "" where nobody could open one.
func (p *Page) draftLink(ref files.Ref) string {
	at, here := webAddress(), p.draftsAddress()
	if at == "" || here == "" {
		return ""
	}
	return at + here + "&draft=" + url.QueryEscape(string(ref))
}

func (p *Page) copyDraftLink(ref files.Ref) {
	link := p.draftLink(ref)
	if link == "" {
		p.opts.Notify.Info(draftTopic+string(ref), "This application has no address that others could open.")
		return
	}
	if err := clipboard.SetClipboard(link); err != nil {
		p.opts.Notify.Error(draftTopic+string(ref), "The link was not copied: "+plain(err))
		return
	}
	p.opts.Notify.Success(draftTopic+string(ref), "Copied the link to “"+p.draftName(ref)+"”")
}

// missWanted says so when an address asks for the row of a draft that is no more.
func (p *Page) missWanted() {
	ref := p.aside.wanted
	if ref == "" || !p.draftsIn || p.draftsErr != nil || p.draftRow(ref) != nil {
		return
	}
	p.aside.wanted = ""
	p.opts.Notify.Error(draftTopic+string(ref), "That draft is gone: somebody published or discarded it.")
}

// openRename asks for another name for a draft.
func (p *Page) openRename(ref files.Ref) {
	p.openServedWith("rename_draft", map[string]any{"draft": string(ref), "name": p.draftName(ref)})
}

// openAssign asks who is to look after a draft.
func (p *Page) openAssign(ref files.Ref) {
	assigned := ""
	if d := p.draftRow(ref); d != nil {
		assigned = d.Assignee
	}
	p.openServedWith("assign_draft", map[string]any{"draft": string(ref), "title": "Assign “" + p.draftName(ref) + "”", "assigned": assigned})
}

// draftItems are the menu's actions on the draft shown.
func (p *Page) draftItems() []menus.MenuItem {
	ref := p.ref
	return []menus.MenuItem{{Label: "Rename this draft…", IconName: theme.IconEdit, OnClick: func() { p.openRename(ref) }},
		{Label: "Assign this draft…", OnClick: func() { p.openAssign(ref) }}}
}
