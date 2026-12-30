//go:build wikireal

package wikipage

import (
	"bytes"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func (s *story) guides() {
	const guide = "/books/book.manifest"
	s.srv.Push("en/book.md", strings.Replace(doc("Crew book", "For all."), "\n---\n", "\npartial: true\n---\n", 1))
	s.eli = s.enter("eli", Options{})
	r := s.eli
	together(r)
	r.until("the published pages", func() bool { return r.p.active != "" })
	r.until("the wiki to have what was pushed", func() bool { // else the draft begins without it
		var pg struct{ Source string }
		s.srv.Must("eli", "page", map[string]any{"path": "en/book.md"}, &pg)
		return strings.Contains(pg.Source, "partial: true")
	})
	s.newDraft("guides", "/en/ropes.md")
	r.pick("Guides…")
	r.until("the guides", func() bool {
		return r.p.lookup("wiki-guides-list") != nil && strings.Join(r.rows("wiki-guides-list"), " ") == "Crew book"
	})
	r.row(r.widget("wiki-guides-list").(*inputs.Tree), "Crew book")
	r.frame()
	r.press("wiki-guides-open")
	r.showing(guide)
	var g *GuidePane
	r.until("its outline", func() bool {
		for w := core.Widget(r.p.docs.EditorAt(guide)); w != nil && g == nil; w = w.Parent() {
			g, _ = w.(*GuidePane)
		}
		return g != nil && g.editable && g.checked != "" && strings.Contains(g.lines(), "Paint | Missing in de")
	})
	r.shot("guide-outline")

	g.pick(s.T, "Colours")
	r.press(g.ID() + "-outdent")
	r.press(g.ID() + "-section")
	r.until("the name to type", func() bool { return g.naming() != nil })
	r.in.Type("Stores")
	r.frame()
	r.key(core.KeyEnter)
	const want = "# On board\n/ropes.md\n# Colours\npaint.md\n# Stores\n"
	r.until("the new text", func() bool { return g.ed.Source() == want })
	r.press(g.ID() + "-save")
	r.until("the save", func() bool { return !g.ed.IsDirty() })
	var kept struct{ Source string }
	s.srv.Must("eli", "guide", map[string]any{"path": guide[1:], "draft": string(s.draft)}, &kept)
	if kept.Source != want {
		s.Errorf("the draft has %q", kept.Source)
	}

	var all, part []byte
	r.p.opts.SaveFile = func(_ string, b []byte, done func(error)) { part = b; done(nil) }
	print := func() []byte {
		part = nil
		r.press("wiki-print-ok")
		r.until("the PDF", func() bool { return part != nil })
		return part
	}
	r.pick("Save “Crew book” as PDF…")
	choice := func() {
		r.until("the choice", func() bool {
			return r.servedOpen() && r.p.lookup("wiki-print-list") != nil && len(r.rows("wiki-print-list")) > 1
		})
	}
	choice()
	if got := strings.Join(r.rows("wiki-print-list"), " "); got != "Crew book On board Ropes Colours Paint" {
		s.Errorf("the choice is %s", got)
	}
	r.shot("guide-print")
	all = print()
	r.pick("Save “Crew book” as PDF…")
	choice()
	list := r.widget("wiki-print-list").(*inputs.Tree)
	for _, row := range list.VisibleNodes() {
		if row.Label == "Paint" {
			list.SetSelected(row, false)
		}
	}
	r.until("the count without it", func() bool { return strings.HasPrefix(r.text("wiki-print-count"), "2 of 3") })
	if part := print(); !bytes.HasPrefix(part, []byte("%PDF-")) || bytes.Equal(part, all) {
		s.Error("the part is all of it")
	}

	s.pat = s.enter("pat", Options{})
	pat := s.pat
	together(pat, r)
	pat.until("the published pages", func() bool { return pat.p.active != "" })
	pat.chooseDraft(s.draft, "/en/_index.md")
	pat.press("wiki-publish")
	pat.until("the check", func() bool { return pat.servedOpen() && !pat.p.servedPage.view.Missing() })
	pat.press("wiki-send-ok")
	pat.until("the publish", func() bool { return pat.p.ref == "" && pat.p.active != "" })
	if src := s.srv.Published(guide[1:]); src != strings.TrimSpace(want) {
		s.Errorf("the repository has %q", src)
	}
	s.draft = ""
}
