package wikipage

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"example.com/garnish/app/guideoutline"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// GuideDialogs is the shelf of the dialog about guides, declared in
// guide_dialogs.glimmer.go: the pages to add to one. Like dialogShelf it takes no room
// and is never shown.
//
// **invariant:** Layout never reaches a child.
type GuideDialogs struct {
	*core.BaseWidget
	page *Page
}

func newGuideDialogs() *GuideDialogs {
	d := &GuideDialogs{BaseWidget: core.NewBaseWidget("wiki-guide-dialogs")}
	d.SetSelf(d)
	d.Build()
	d.SetVisible(false)
	return d
}

// Measure implements core.Widget.
func (d *GuideDialogs) Measure(render.Constraints) render.Size { return render.Size{} }

// Layout implements core.Widget.
func (d *GuideDialogs) Layout(r render.Rect) { d.SetBounds(r) }

func (d *GuideDialogs) findForGuide(q string) { d.page.findForGuide(q) }
func (d *GuideDialogs) pickedForGuide()       { d.page.pickedForGuide() }
func (d *GuideDialogs) closeAdd()             { d.page.closeDialog("wiki-guide-add-dialog") }
func (d *GuideDialogs) addToGuide()           { d.page.addToGuide() }

// guideDialogs is what that dialog shows, and the names of the guides.
type guideDialogs struct {
	titles map[string]string // by guide file, as last heard
	list   []wikifs.GuideFile

	pane   *GuidePane            // that asks for pages
	asked  *guideoutline.Outline // what it showed then
	parent int                   // and where they go in it
	index  int
	offers []wikifs.Page   // what the list shows
	picked map[string]bool // files ticked, also those the filter hides
	order  []string        // of the ticks
	ticks  bool            // the list is being filled
}

// guideTitle is a guide's title, or its file's name before the server has said it.
func (p *Page) guideTitle(file string) string {
	if t := p.guides.titles[file]; t != "" {
		return t
	}
	return lastWords(strings.TrimSuffix(file, path.Ext(file)))
}

// nameGuide takes a guide's title from the server.
func (p *Page) nameGuide(file, title string) {
	if p.guides.titles == nil {
		p.guides.titles = map[string]string{}
	}
	if title != "" && p.guides.titles[file] != title {
		p.guides.titles[file] = title
		p.docs.RefreshTitles()
	}
}

// openGuides lists the guides, with how many lines of each need a look.
func (p *Page) openGuides() { p.openServed("guides") }

// deleteFile deletes a file of the draft that is shown, and closes it. title is what to
// call it.
func (p *Page) deleteFile(file, title string) {
	view, heard := p.view, p.live.heard
	view.WriteBatch([]files.BatchOp{{Kind: files.BatchRemove, Path: file}}, func(r files.BatchResult) {
		if p.view != view {
			return
		}
		if r.Err != nil {
			p.opts.Notify.Error(guideTopic, "“"+cmp.Or(title, file)+"” was not deleted: "+plain(r.Err)+".")
			return
		}
		p.docs.ClosePath(file)
		p.savedPages(heard)
	})
}

// frontOf is a guide's own page as it is made: its title, and the person as its owner.
func (p *Page) frontOf(title string) []byte {
	text := "---\ntitle: " + yamlText(title) + "\n"
	if name := p.bind.Viewer.Name; name != "" {
		text += "owner: " + yamlText(name) + "\n"
	}
	return []byte(text + "---\n\n")
}

// guideSettings opens a guide's own page, whose settings are the guide's. A guide without
// one gets it.
func (p *Page) guideSettings(file string) {
	view := p.view
	failed := func(err error) {
		p.opts.Notify.Error(guideTopic, "The page of this guide could not be opened: "+plain(err)+".")
	}
	view.CheckGuide(file, "", func(c wikifs.GuideCheck, err error) {
		switch {
		case p.view != view:
		case err != nil:
			failed(err)
		case c.PageExists:
			p.openPath(c.Page, "")
		case !p.canEdit():
			p.opts.Notify.Info(guideTopic, "This guide has no page of its own, and so no settings.")
		default:
			heard := p.live.heard
			view.WriteFile(c.Page, p.frontOf(c.Title), func(err error) {
				if p.view != view {
					return
				}
				if err != nil {
					failed(err)
					return
				}
				p.savedPages(heard)
				p.openPath(c.Page, "")
			})
		}
	})
}

// pathInGuide is how the guide names a file of the wiki.
func (p *Page) pathInGuide(guide, file string) string { return p.wiki.PathInGuide(guide, file) }

// filesOf are the pages that rows of the page list stand for: a page, a section's own, or
// all that are in a folder, its own first.
func (p *Page) filesOf(rows []files.FileEntry) []string {
	var out []string
	add := func(file string) {
		if !slices.Contains(out, file) {
			out = append(out, file)
		}
	}
	for _, e := range rows {
		if own, ok := p.wiki.RowPage(e, p.ref); ok {
			add(own)
		}
		if e.IsDir && !wikifs.IsGuideRow(e.Path) {
			var in []string
			for _, pg := range p.pages() {
				if strings.HasPrefix(pg.Path, strings.TrimSuffix(e.Path, "/")+"/") {
					in = append(in, pg.Path)
				}
			}
			slices.Sort(in)
			for _, file := range in {
				add(file)
			}
		}
	}
	return out
}

// askForPages has the person choose pages, and other guides, to put in a guide.
func (p *Page) askForPages(g *GuidePane) {
	parent, index := g.insertAt()
	p.guides.pane, p.guides.asked, p.guides.parent, p.guides.index = g, g.outline, parent, index
	p.guides.picked, p.guides.order = map[string]bool{}, nil
	where := "They go at the end of the guide."
	if in := g.outline.Find(parent); in != nil {
		where = "They go in the section “" + in.Name + "”."
	}
	p.label("wiki-guide-add-where", where)
	p.input("wiki-guide-add-query").SetText("")
	p.findForGuide("")
	p.dialog("wiki-guide-add-dialog").OpenIn(p)
	p.focus(p.input("wiki-guide-add-query"))
	view := p.view
	view.Guides(func(_ string, list []wikifs.GuideFile, err error) {
		if p.view == view && err == nil {
			p.guides.list = list
			p.findForGuide(p.input("wiki-guide-add-query").Text())
		}
	})
}

// findForGuide lists what matches query: the pages of the language shown, and the other
// guides.
func (p *Page) findForGuide(query string) {
	g := &p.guides
	if g.pane == nil {
		return
	}
	langs, _ := p.languages()
	home := strings.TrimSuffix(p.wiki.HomeFolder(), "/") + "/"
	var all []wikifs.Page
	for _, pg := range p.pages() {
		if len(langs) == 0 || strings.HasPrefix(pg.Path, home) {
			all = append(all, pg)
		}
	}
	for _, f := range g.list {
		if f.Path != g.pane.path {
			all = append(all, wikifs.Page{Path: f.Path, Title: f.Title, URL: f.Path})
		}
	}
	g.offers = matching(all, query)
	t := p.lookup("wiki-guide-add-list").(*inputs.Tree)
	root := &inputs.TreeNode{Expanded: true}
	for _, pg := range g.offers {
		icon := "article"
		if wikifs.IsGuidePath(pg.Path) {
			icon = "menu_book"
		}
		root.Children = append(root.Children, &inputs.TreeNode{Label: pg.Title + "  ·  " + pg.URL, Icon: icon})
	}
	g.ticks = true
	t.SetRoot(root)
	for i, pg := range g.offers {
		t.SetSelected(root.Children[i], g.picked[pg.Path])
	}
	g.ticks = false
	p.countForGuide()
}

// pickedForGuide takes the ticks of the list. Those of pages it does not show stay.
func (p *Page) pickedForGuide() {
	g := &p.guides
	if g.ticks {
		return
	}
	t := p.lookup("wiki-guide-add-list").(*inputs.Tree)
	for i, row := range t.Root().Children {
		file := g.offers[i].Path
		if on := t.IsSelected(row); on == g.picked[file] {
			continue
		} else if on {
			g.picked[file] = true
			g.order = append(g.order, file)
		} else {
			delete(g.picked, file)
			g.order = slices.DeleteFunc(g.order, func(f string) bool { return f == file })
		}
	}
	p.countForGuide()
}

func (p *Page) countForGuide() {
	text := ""
	if n := len(p.guides.order); n > 0 {
		text = count(n, "page") + " chosen"
	}
	p.label("wiki-guide-add-count", text)
	p.button("wiki-guide-add-ok").SetEnabled(text != "")
}

func (p *Page) addToGuide() {
	g := p.guides
	p.closeDialog("wiki-guide-add-dialog")
	if g.pane != nil && p.docs.EditorAt(g.pane.path) == g.pane.ed && g.pane.still(g.asked) {
		g.pane.insert(g.parent, g.index, g.order)
	}
}
