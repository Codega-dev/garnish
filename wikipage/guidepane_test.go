package wikipage

import (
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/guideoutline"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

const crew = "/books/crew.manifest"

// onGuide opens text as the crew guide in the draft d1.
func onGuide(t *testing.T, text string, more ...func(*wikifake.Server)) (*rig, *GuidePane) {
	t.Helper()
	pages, srv := guided()
	r := open(t, setup{pages: pages, srv: func(s *wikifake.Server) {
		srv(s)
		s.Guides["books/crew.manifest"] = text
		s.Guides["books/shore.manifest"] = "deck/paint.md\n"
		for _, fn := range more {
			fn(s)
		}
	}})
	r.draft("d1")
	r.p.openPath(crew, "")
	r.showing(crew)
	var g *GuidePane
	r.until("the guide's pane", func() bool {
		for w := core.Widget(r.p.docs.EditorAt(crew)); w != nil; w = w.Parent() {
			if pane, ok := w.(*GuidePane); ok {
				g = pane
			}
		}
		return g != nil && g.checked == text && g.editable
	})
	return r, g
}

// shown is the outline as its rows say it: name, folder and state, a tab for each level.
func (g *GuidePane) lines() string {
	var b strings.Builder
	var walk func(n *inputs.TreeNode, depth int)
	walk = func(n *inputs.TreeNode, depth int) {
		for _, c := range n.Children {
			b.WriteString(strings.Repeat("\t", depth) + c.Label)
			for _, f := range []string{"folder", "state"} {
				if v, _ := c.Record[f].(string); v != "" {
					b.WriteString(" | " + v)
				}
			}
			b.WriteString("\n")
			walk(c, depth+1)
		}
	}
	walk(g.tree.Root(), 0)
	return b.String()
}

func (g *GuidePane) pick(t *testing.T, label string) *inputs.TreeNode {
	t.Helper()
	for row := range g.ids {
		if row.Label == label {
			g.tree.Select(row)
			return row
		}
	}
	t.Fatalf("no row %q in\n%s", label, g.lines())
	return nil
}

func (r *rig) guideIs(g *GuidePane, want string) {
	r.Helper()
	if got := g.ed.Source(); got != want {
		r.Fatalf("the guide is\n%s\nnot\n%s", got, want)
	}
}

// The outline has the titles of the pages, where they are, and what is wrong with a line.
func TestGuideAsAnOutline(t *testing.T) {
	r, g := onGuide(t, "# On board\n$ deck/tides.md\n$ deck/night.md\ndeck/gone.md\n## Inside\ndeck/ropes.md\nshore.manifest\n")
	want := "On board\n\tTides | deck\n\tAt night | deck | Extra section page\n\tdeck/gone.md | deck | Not found\n" +
		"\tInside\n\t\tRopes | deck | Missing in de\n\t\tShore | Guide\n"
	r.until("the rows", func() bool { return g.lines() == want })
	if got := r.p.PageTitle(crew); got != "Crew book" {
		t.Errorf("the tab is %q", got)
	}
	id := g.ID()
	contains(t, "the count", r.widget(id+"-problems-text").(*inputs.Notice).BodyText(), "3 problems in this guide")
	if s := r.widget(id + "-problems-text").(*inputs.Notice).Severity; s != inputs.NoticeError {
		t.Errorf("a missing file is severity %v", s)
	}

	// Show first opens the section that the problem is in, and goes on to the next.
	g.tree.ToggleExpand(g.pick(t, "On board"))
	var went []string
	for range 4 {
		g.showProblem()
		went = append(went, g.tree.SelectedNode().Label)
	}
	if got := strings.Join(went, ", "); got != "At night, deck/gone.md, Ropes, At night" {
		t.Errorf("it went to %s", got)
	}

	g.open(g.pick(t, "Ropes"))
	r.showing("/en/deck/ropes.md")
	r.p.openPath(crew, "")
	r.showing(crew)
	g.open(g.pick(t, "Shore"))
	r.showing("/books/shore.manifest")
}

// A page that only a language lacks is a warning, and a guide with nothing wrong has no
// count.
func TestGuideProblemsMinorOrNone(t *testing.T) {
	r, g := onGuide(t, "deck/ropes.md\n")
	n := r.widget(g.ID() + "-problems-text").(*inputs.Notice)
	contains(t, "the count", n.BodyText(), "1 problem in this guide", "missing in de")
	if n.Severity != inputs.NoticeWarning {
		t.Errorf("severity %v", n.Severity)
	}
	_, g = onGuide(t, "deck/tides.md\n")
	if core.FindByID(g, g.ID()+"-problems").Base().IsVisible() {
		t.Error("a good guide has a count")
	}
}

// Every edit of the outline is an edit of the text that keeps the rest of it, comments
// and empty lines too, and is undone in one step.
func TestEditingAGuideAsAnOutline(t *testing.T) {
	const text = "// for new people\n# On board\n\n$ deck/night.md\ndeck/tides.md\ndeck/ropes.md\n\n# Again\ndeck/watch.md\n"
	r, g := onGuide(t, text)
	for _, c := range []struct {
		name, row string
		do        func()
		want      string
	}{
		{"down", "Tides", func() { g.shift(1) }, strings.Replace(text, "deck/tides.md\ndeck/ropes.md\n", "deck/ropes.md\ndeck/tides.md\n", 1)},
		{"the star moves", "Tides", g.toggleIntro, strings.Replace(text, "$ deck/night.md\ndeck/tides.md\n", "deck/night.md\n$ deck/tides.md\n", 1)},
		{"taken out", "Ropes", g.remove, strings.Replace(text, "deck/ropes.md\n", "", 1)},
		{"in", "Again", g.indent, strings.Replace(text, "# Again", "## Again", 1)},
	} {
		g.pick(t, c.row)
		c.do()
		r.guideIs(g, c.want)
		r.frame()
		g.undo()
		r.guideIs(g, text)
		r.until("the rows after undoing "+c.name, func() bool { return g.text == text })
	}

	// Its own menu moves a page to another section.
	g.pick(t, "Tides")
	items := g.rowItems()
	i := slices.IndexFunc(items, func(it menus.MenuItem) bool { return it.Label == "Move to section" })
	if i < 0 || len(items[i].Items) != 1 || items[i].Items[0].Label != "Again" {
		t.Fatalf("the menu is %+v", items)
	}
	items[i].Items[0].OnClick()
	r.guideIs(g, "// for new people\n# On board\n\n$ deck/night.md\ndeck/ropes.md\n\n# Again\ndeck/watch.md\ndeck/tides.md\n")
	if !g.ed.IsDirty() {
		t.Error("nothing to save")
	}
	g.save()
	r.until("the save", func() bool { return r.has("d1", "books/crew.manifest") && !g.ed.IsDirty() })
}

// A section that was folded stays folded when the outline changes.
func TestFoldedSectionsStayFolded(t *testing.T) {
	r, g := onGuide(t, "# On board\ndeck/tides.md\ndeck/ropes.md\n# Again\ndeck/watch.md\n")
	again := g.pick(t, "Again")
	dispatch.SetFocus(g.tree)
	r.key(core.KeyArrowLeft)
	if again.Expanded {
		t.Fatal("the key folds nothing")
	}
	g.pick(t, "Ropes")
	g.remove()
	r.frame()
	if again := g.pick(t, "Again"); again.Expanded || !g.pick(t, "On board").Expanded {
		t.Error("another edit unfolds it, or folds the other")
	}
	g.pick(t, "Again")
	r.key(core.KeyArrowRight)
	g.pick(t, "Tides")
	g.remove()
	if !g.pick(t, "Again").Expanded {
		t.Error("unfolding is forgotten")
	}
}

// A new section is ready to be named, and its name is typed in the row.
func TestAddingASection(t *testing.T) {
	r, g := onGuide(t, "# On board\ndeck/tides.md\n")
	g.pick(t, "Tides") // it goes at the end, wherever the selection is
	r.press(g.ID() + "-section")
	r.guideIs(g, "# On board\ndeck/tides.md\n# New section\n")
	r.frame()
	if g.naming() == nil {
		t.Fatalf("nothing is being named; the focus is on %T", dispatch.Focused())
	}
	r.until("the server's answer", func() bool { return g.checked == g.text && g.late })
	r.in.Type("Ashore")
	r.frame()
	r.in.SetKey(core.KeyEnter, true)
	r.frame()
	r.in.SetKey(core.KeyEnter, false)
	r.until("the name", func() bool { return strings.HasSuffix(g.ed.Source(), "# Ashore\n") })
}

// Pages are dragged from the list into the place they are dropped at; a folder brings its
// pages, and a guide comes by its path from this one, never into itself.
func TestDroppingOnAGuide(t *testing.T) {
	const text = "# On board\ndeck/tides.md\n"
	r, g := onGuide(t, text)
	entry := func(p string) files.FileEntry { return files.FileEntry{Path: p, Name: p[strings.LastIndex(p, "/")+1:]} }
	drop := func(zone inputs.RowDropZone, on string, rows ...files.FileEntry) bool {
		ev := &inputs.RowDropEvent{PayloadType: files.DragPayloadType, Payload: rows, Zone: zone}
		if on != "" {
			ev.Target = g.pick(t, on)
		}
		g.dropped(ev)
		return ev.Accepted
	}
	drop(inputs.RowDropBefore, "Tides", entry("/de/deck/tides-de.md"))
	r.guideIs(g, "# On board\ndeck/tides.md\ndeck/tides.md\n")
	g.undo()
	r.until("the undo", func() bool { return g.text == text })
	drop(inputs.RowDropAfter, "On board", entry("/en/deck/ropes.md"))
	r.guideIs(g, "# On board\ndeck/ropes.md\ndeck/tides.md\n")
	g.undo()
	r.until("the undo", func() bool { return g.text == text })
	g.insert(0, guideoutline.End, []string{"/books/shore.manifest", crew, "/en/_index.md"})
	r.guideIs(g, "shore.manifest\n_index.md\n# On board\ndeck/tides.md\n")
	if drop(inputs.RowDropInto, "On board") {
		t.Error("it took nothing")
	}
}

// A section with something in it is taken out after a question, which can keep that.
func TestTakingOutASection(t *testing.T) {
	const text = "# On board\ndeck/tides.md\n## Night\ndeck/night.md\n"
	r, g := onGuide(t, text)
	g.pick(t, "Night")
	g.remove()
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.guideIs(g, text)
	r.press("wiki-ask-ok")
	r.guideIs(g, "# On board\ndeck/tides.md\ndeck/night.md\n")
	g.pick(t, "On board")
	g.remove()
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-other")
	r.guideIs(g, "")
}

// A guide that somebody else changes while the person is asked about it stays as they made it.
func TestAGuideChangedMeanwhile(t *testing.T) {
	const theirs = "# Ashore\ndeck/ropes.md\n# On board\ndeck/tides.md\n"
	r, g := onGuide(t, "# On board\ndeck/tides.md\n")
	incoming := func() {
		t.Helper()
		if _, err := g.ed.ApplyIncoming(g.ed.Source(), theirs, ""); err != nil {
			t.Fatal(err)
		}
		r.until("their guide", func() bool { return g.text == theirs })
	}
	g.pick(t, "On board")
	g.remove()
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	incoming()
	r.press("wiki-ask-other")
	r.guideIs(g, theirs)
	if !slices.ContainsFunc(r.notes, func(n notify.Note) bool { return strings.Contains(n.Text, "changed in the meantime") }) {
		t.Errorf("said %+v", r.notes)
	}
}

// Pages are chosen from a list with a filter, and other guides too.
func TestAddingPages(t *testing.T) {
	r, g := onGuide(t, "# On board\ndeck/tides.md\n")
	g.pick(t, "On board")
	g.addPages()
	r.until("the guides in the list", func() bool { return strings.Contains(strings.Join(r.rows("wiki-guide-add-list"), "\n"), "Shore") })
	contains(t, "where", r.text("wiki-guide-add-where"), "“On board”")
	list := r.widget("wiki-guide-add-list").(*inputs.Tree)
	tick := func(query string) {
		r.p.input("wiki-guide-add-query").SetText(query)
		r.p.findForGuide(query)
		list.SetSelected(list.Root().Children[0], true)
		r.p.pickedForGuide()
	}
	tick("ropes")
	tick("shore")
	if got := r.text("wiki-guide-add-count"); got != "2 pages chosen" {
		t.Errorf("the count is %q", got)
	}
	r.press("wiki-guide-add-ok")
	r.guideIs(g, "# On board\ndeck/tides.md\ndeck/ropes.md\nshore.manifest\n")
}

// What is no outline shows as text, says why, and is an outline again when that is put
// right. The text is also there for whoever prefers it.
func TestGuideAsText(t *testing.T) {
	r, g := onGuide(t, "# On board\ndeck/tides.md\n")
	mode := g.button("mode")
	if g.ed.IsVisible() || mode.Label.Text != "Edit as text" {
		t.Fatalf("it starts as text, with %q", mode.Label.Text)
	}
	g.toggleText()
	if !g.ed.IsVisible() || g.tree.IsVisible() || r.p.remembered().Get(guideTextKey) == "" {
		t.Error("the choice did not take")
	}
	g.toggleText()
	if _, err := g.ed.ApplyIncoming(g.ed.Source(), "# On board\n#\n", ""); err != nil {
		t.Fatal(err)
	}
	r.until("the text", func() bool { return g.ed.IsVisible() && !mode.Enabled })
	contains(t, "why", r.widget(g.ID()+"-problems-text").(*inputs.Notice).BodyText(), "cannot show as an outline", "Line 2")
	g.undo()
	r.until("the outline", func() bool { return g.tree.IsVisible() })
}

// On a phone the bar has room for adding and saving; the rest is in its menu.
func TestGuideOnAPhone(t *testing.T) {
	r, g := onGuide(t, "deck/tides.md\n")
	r.w, r.h = 390, 844
	r.frame()
	r.frame()
	for _, name := range []string{"section", "pages", "more", "save"} {
		b := g.button(name)
		if at := b.Bounds(); !b.IsVisible() || at.X+at.W > r.w {
			t.Errorf("%s is at %+v", name, at)
		}
	}
	r.press(g.ID() + "-more")
	var labels []string
	for _, it := range g.menu.Items {
		labels = append(labels, it.Label)
	}
	if got := strings.Join(labels, ", "); got != "Undo, Redo, Edit as text, Guide settings" {
		t.Errorf("the menu has %s", got)
	}
}

// The published guide can be read and not changed.
func TestGuideReadOnly(t *testing.T) {
	pages, srv := guided()
	r := open(t, setup{pages: pages, srv: srv})
	r.p.openPath(crew, "")
	r.showing(crew)
	r.quiet(50 * time.Millisecond)
	id := r.p.docs.EditorAt(crew).ID()
	id = strings.TrimSuffix(id, "-doc")
	for _, name := range []string{"section", "pages", "up", "remove", "undo", "save"} {
		if core.FindByID(r.p, id+"-"+name).Base().IsVisible() {
			t.Errorf("%s can be pressed", name)
		}
	}
}

// The settings of a guide are its own page's, which is made when there is none.
func TestGuideSettings(t *testing.T) {
	r, g := onGuide(t, "deck/tides.md\n")
	g.settings()
	r.showing("/en/crew.md")
	r.p.guideSettings("/books/shore.manifest")
	r.showing("/en/shore.md")
	if !r.has("d1", "en/shore.md") {
		t.Error("the page is not written")
	}
}

// A publish that the server holds for a change log says of which guides, opens the page
// to write it in, and can go on without.
func TestPublishAsksForTheChangeLog(t *testing.T) {
	r, _ := onGuide(t, "deck/tides.md\n", func(s *wikifake.Server) {
		s.ChangeLogs = []map[string]any{{"guide": "books/crew.manifest", "title": "Crew book", "page": "en/crew.md", "pages": []string{"en/deck/tides.md"}}}
	})
	r.p.sendPublish("d1", wikifs.PublishOptions{})
	r.until("the refusal", func() bool { return strings.Contains(r.notice(), "do not say what changed") })
	if got := strings.Join(r.rows("wiki-notice-list"), " "); got != "Crew book: Tides" {
		t.Errorf("the rows are %q", got)
	}
	r.action("Publish without")
	r.until("the publish", func() bool {
		q := r.srv.Requests("draft.publish")
		return len(q) == 2 && q[1].Body["skip_change_logs"] == true
	})
}

func TestPathInGuide(t *testing.T) {
	r, _ := onGuide(t, "")
	for file, want := range map[string]string{
		"/en/deck/tides.md": "deck/tides.md", "/de/deck/tides-de.md": "deck/tides.md", "/de/_index.md": "_index.md",
		"/books/shore.manifest": "shore.manifest", "/shore/x.manifest": "../shore/x.manifest", "/loose.md": "loose.md",
	} {
		if got := r.p.pathInGuide(crew, file); got != want {
			t.Errorf("%s is %q, not %q", file, got, want)
		}
	}
	if !wikifs.IsGuidePath(crew) || wikifs.IsGuidePath("/en/crew.md") {
		t.Error("guides are told apart by their ending")
	}
}

// A guide has an address, which opens it.
func TestTheAddressOfAGuide(t *testing.T) {
	pages, srv := guided()
	h := history(t, "")
	r := open(t, setup{pages: pages, srv: srv, opts: solo()})
	r.p.openPath(crew, "")
	r.showing(crew)
	at := r.p.Address(crew, "")
	if !strings.HasPrefix(at, "#/books/crew.manifest") {
		t.Errorf("its address is %q", at)
	}
	r.page("/en/crew.md")
	h.arrive(at)
	r.showing(crew)
}
