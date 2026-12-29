package wikipage

import (
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/menus"
)

// reads reports whether the published pages show as Options.AsSite has them.
func (p *Page) reads() bool { return p.opts.AsSite && p.ref == "" }

// owner is who answers for the page in front, as its settings say, for somebody who may
// edit it; "" otherwise.
func (p *Page) owner() string {
	ed := p.docs.EditorAt(p.active)
	if ed == nil || !p.reads() || !p.access.Edit {
		return ""
	}
	if v, ok := ed.Meta().Get("owner"); ok && v.Kind == editors.MetaString {
		return v.Str
	}
	return ""
}

// pdf saves the page in front as a PDF, or asks whether a guide it is in is meant.
func (b *DraftBar) pdf() {
	p := b.page
	guides := p.wiki.GuidesOf(p.active, p.ref)
	if len(guides) == 0 {
		p.savePDF()
		return
	}
	items := []menus.MenuItem{{Label: "This page", OnClick: p.savePDF}}
	for _, g := range guides {
		items = append(items, menus.MenuItem{Label: "All of “" + g.Title + "”", OnClick: func() { p.saveGuidePDF(g) }})
	}
	b.menu.SetItems(items)
	b.menu.ShowAnchored(b.button("wiki-read-pdf"))
}

func (b *DraftBar) history() { b.page.openHistory() }
