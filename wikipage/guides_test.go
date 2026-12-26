package wikipage

import (
	"strings"
	"testing"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// guided is a wiki in two languages whose menu is a guide's. Its pages are in one
// folder, and their order is the guide's alone.
func guided() (map[string]string, func(*wikifake.Server)) {
	pages := map[string]string{
		"en/_index.md": doc("Harbour", "Welcome."), "de/_index.md": doc("Hafen", "Willkommen."),
		"en/crew.md": doc("Crew book", "For everybody."), "de/crew.md": doc("Handbuch", "Für alle."),
		"en/deck/tides.md": doc("Tides", "Twice a day. See the [ropes](/deck/ropes/)."), "de/deck/tides-de.md": doc("Gezeiten", "Zweimal am Tag."),
		"en/deck/ropes.md": doc("Ropes", "Coil them."), "en/deck/watch.md": doc("Watch", "Stay awake."),
		"en/deck/night.md": doc("At night", "Lamps on."), "de/deck/night.md": doc("Nachts", "Lampen an."),
		"en/deck/paint.md": doc("Paint", "Blue."),
	}
	return pages, func(s *wikifake.Server) {
		bilingual(s)
		s.PDFBytes = []byte("%PDF-1.7 the book")
		s.Guides = map[string]string{"books/crew.manifest": "# On board\ndeck/tides.md\ndeck/ropes.md\n## Night\n$ deck/night.md\ndeck/watch.md\n# Again\ndeck/tides.md\n"}
	}
}

// expand opens the rows, one after the other, by their arrows.
func (r *rig) expand(labels ...string) {
	r.Helper()
	fe := r.p.docs.Explorer()
	for _, label := range labels {
		for _, n := range fe.VisibleNodes() {
			if n.Label == label && !n.Expanded {
				fe.Tree.ToggleExpand(n)
			}
		}
		r.frame()
	}
}

func (r *rig) marked() string {
	var out []string
	for _, n := range r.p.docs.Explorer().SelectedNodes() {
		out = append(out, n.Label)
	}
	return strings.Join(out, " ")
}

// The page list of a wiki with a guide is the guide: its order and nesting, a section's
// own page with the section, in the language, and no page that it leaves out.
func TestAGuideIsTheMenu(t *testing.T) {
	pages, srv := guided()
	r := open(t, setup{pages: pages, srv: srv})
	r.showing("/en/_index.md")
	tree := r.p.docs.Explorer().Tree
	r.until("the guide", func() bool { return r.listed() == "Home/ Crew book/" })
	r.row(tree, "Crew book")
	r.showing("/en/crew.md")
	r.until("its sections", func() bool { return r.listed() == "Home/ Crew book/ On board/ Again/" })
	r.expand("Again", "On board")
	r.until("the pages", func() bool { return r.listed() == "Home/ Crew book/ On board/ Tides Ropes At night/ Again/ Tides" })
	r.row(tree, "Ropes")
	r.showing("/en/deck/ropes.md")
	if got := r.marked(); got != "Ropes" {
		t.Errorf("the marked row is %q", got)
	}
	r.row(tree, "At night")
	r.showing("/en/deck/night.md")
	r.until("the section to open", func() bool { return strings.Contains(r.listed(), "At night/ Watch Again/") })

	// The page is there twice, and the row that was clicked is the one marked.
	last := tree.VisibleNodes()[len(tree.VisibleNodes())-1]
	b := tree.Bounds()
	r.clickAt(b.X+b.W/2, b.Y+tree.RowOffset-tree.ScrollY+(len(tree.VisibleNodes())-1)*tree.RowHeightPx()+tree.RowHeightPx()/2)
	r.showing("/en/deck/tides.md")
	if sel := r.p.docs.Explorer().SelectedNodes(); len(sel) != 1 || sel[0] != last {
		t.Errorf("the marked rows are %q", r.marked())
	}
	r.p.followLink("/en/deck/tides.md", core.ClassifyLink("/deck/ropes/"))
	r.showing("/en/deck/ropes.md")

	r.choose("Deutsch")
	r.until("the German guide", func() bool { return strings.HasPrefix(r.listed(), "Home/ Handbuch/") })
	r.expand("Handbuch", "On board", "Again")
	r.until("its pages", func() bool { return r.listed() == "Home/ Handbuch/ On board/ Gezeiten Nachts/ Again/ Gezeiten" })
}

// An editor finds the pages that no guide has in a draft, and moves those only.
func TestEditingInAWikiWithAGuide(t *testing.T) {
	pages, srv := guided()
	r := open(t, setup{pages: pages, srv: srv})
	r.draft("d1")
	r.until("the list", func() bool { return r.listed() == "Home/ Crew book/ Not in a guide/" })
	r.expand("Not in a guide")
	r.expand("deck")
	r.until("the rest", func() bool { return r.listed() == "Home/ Crew book/ Not in a guide/ deck/ Paint" })
	r.row(r.p.docs.Explorer().Tree, "Paint")
	r.showing("/en/deck/paint.md")

	paint := r.rowsOf("Paint")
	section := r.rowsOf("On board")
	tides := r.rowsOf("Tides")
	for _, c := range []struct {
		do   func() error
		says string
	}{
		{func() error { return r.p.renameEntry(section[0], "x") }, "in the guide’s own file"},
		{func() error { return r.p.deleteEntries(section) }, "in the guide’s own file"},
		{func() error { return r.p.moveEntries(paint, section[0].Path) }, "in the guide’s own file"},
		{func() error { return r.p.renameEntry(tides[0], "water") }, "is in the guide “Crew book”"},
	} {
		r.p.opts.Notify.Clear(moveTopic)
		if err := c.do(); err != nil {
			t.Error(err)
		}
		r.until("why not: "+c.says, func() bool { return strings.Contains(r.note(moveTopic).Text, c.says) })
	}
	if len(r.srv.Requests("save_many")) > 0 {
		t.Error("something was moved")
	}
	_ = r.p.renameEntry(paint[0], "colours")
	r.until("the page's new name", func() bool { return r.has("d1", "en/deck/colours.md") })

	// A page made in a section goes beside the section's pages.
	r.p.openNew(section[0].Path, "Lamps", false)
	contains(t, "where it goes", r.text("wiki-new-where"), "“deck”", "Until a guide has it")
	r.press("wiki-new-ok")
	r.until("the new page", func() bool { return r.has("d1", "en/deck/lamps.md") })
}

// The guide of the page in front prints as one document, in the language.
func TestPrintingAGuide(t *testing.T) {
	pages, srv := guided()
	saved := map[string]string{}
	r := open(t, setup{pages: pages, srv: srv, opts: Options{
		SaveFile: func(name string, data []byte, done func(error)) { saved[name] = string(data); done(nil) },
	}})
	r.page("/de/deck/night.md")
	r.choose("Deutsch")
	r.until("the German guide", func() bool { return len(r.p.wiki.GuidesOf("/de/deck/night.md", files.Ref(""))) == 1 })
	r.menu("Save “Handbuch” as PDF…")
	r.until("the PDF", func() bool { return len(saved) == 1 })
	q := r.srv.Requests("pdf")
	if len(q) != 1 || q[0].Body["guide"] != "books/crew.manifest" || q[0].Body["lang"] != "de" || q[0].Body["path"] != nil {
		t.Errorf("asked for %+v", q)
	}
	r.page("/en/deck/paint.md")
	for _, it := range r.p.menuItems() {
		if strings.HasPrefix(it.Label, "Save “") {
			t.Errorf("a page in no guide has %q", it.Label)
		}
	}
}
