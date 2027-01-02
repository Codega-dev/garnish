//go:build wikireal

package wikipage

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/collab/gqlrelay"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/signin"
	"example.com/garnish/wikipage/wikireal"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestRealWiki does the whole job of a wiki through the widgets, against a real
// omni server with its auth, git and wiki plugins: a reader, two editors and a
// publisher, each in a window of their own with a pointer and keys of its own.
// The steps build on each other. `go run ./cmd/wiki-e2e` brings the server.
func TestRealWiki(t *testing.T) {
	s := &story{srv: wikireal.Open(t), home: t}
	for _, step := range []struct {
		name string
		do   func(*story)
	}{
		{"a reader reads", (*story).reads},
		{"addresses, links, Back and Forward", (*story).travels},
		{"hidden pages", (*story).hidden},
		{"a new draft", (*story).startsADraft},
		{"two pages in one save", (*story).savesTwoPages},
		{"a new page", (*story).makesAPage},
		{"a pasted image", (*story).pastesAnImage},
		{"page settings", (*story).changesSettings},
		{"a refused save and its findings", (*story).isRefused},
		{"a page as a PDF", (*story).makesPDFs},
		{"two people type on one page", (*story).coEdit},
		{"a stale save and its merge", (*story).merges},
		{"comments and suggestions arrive live", (*story).review},
		{"what a reader may not do", (*story).readerLimits},
		{"looking after a draft in the list", (*story).listsDrafts},
		{"publishing is refused, then done", (*story).publishes},
		{"an earlier version comes back", (*story).restores},
		{"a rename takes comments and links along", (*story).renames},
		{"an account without a name cannot sign", (*story).cannotSign},
		{"signing a page", (*story).signs},
		{"omni restarts", (*story).restarts},
		{"signing out and in", (*story).signsOutAndIn},
		{"a link to a file gives it", (*story).linksToFiles},
		{"a deleted page comes back", (*story).restoresAPage},
		{"another draft after one that is gone", (*story).losesADraft},
		{"a draft is published while somebody is asked about it", (*story).publishedMeanwhile},
		{"the file of a new page is named", (*story).namesAFile},
		{"somebody is named in a comment", (*story).mentions},
		{"a list of questions is answered", (*story).answersAList}, // the server can search from now on
		{"a second language and a guide", (*story).speaks},         // the wiki is another one after it
		{"a guide is changed, printed in part and published", (*story).guides},
		{"a second repository", (*story).addsARepository}, // and another again
	} {
		if !t.Run(step.name, func(t *testing.T) { s.at(t); step.do(s) }) {
			t.Fatal("the later steps need this one") // each builds on the one before
		}
	}
}

// story is the people of the test and what they work on.
type story struct {
	*testing.T
	srv                  *wikireal.Server
	home                 *testing.T // the whole test, for what outlives a step
	rita, eli, emma, pat *rig
	history              *fakeHistory
	draft                files.Ref
}

// signedBy waits for the margin to name who wrote in it, and nobody else.
func (r *rig) signedBy(names ...string) {
	r.Helper()
	slices.Sort(names)
	r.until("the margin to be signed by "+strings.Join(names, ", "), func() bool { return slices.Equal(signed(r.p), names) })
}

// at hands the story to a step: its failures are the step's.
func (s *story) at(t *testing.T) {
	s.T, s.srv = t, s.srv.In(t)
	for _, r := range []*rig{s.rita, s.eli, s.emma, s.pat} {
		if r != nil {
			r.T = t
		}
	}
}

func (s *story) binding(who, key string) Binding {
	return Binding{Endpoint: s.srv.Endpoint, Token: key, Viewer: Viewer{ID: s.srv.People[who].ID},
		Relay: &gqlrelay.Relay{Exec: gql.New(s.srv.Endpoint, key), Endpoint: s.srv.Endpoint, APIKey: key}}
}

// enter opens a window for one of the people. It stays open until the test binary
// ends: steps share the windows.
func (s *story) enter(who string, o Options) *rig {
	s.Helper()
	r := &rig{T: s.T, w: 1280, h: 820, patience: 30 * time.Second}
	o.Notify = func(n notify.Note) { r.notes = append(r.notes, n) }
	r.p = New(o)
	r.p.Wire(s.binding(who, s.srv.People[who].Key))
	theme.SetTheme(themes.Light())
	r.mw = mainwindow.NewMainWindow(r.p)
	r.in = dispatch.NewScriptInput()
	r.until(who+"'s rights and drafts", func() bool { return r.p.accessIn && r.p.draftsIn && r.p.live.was })
	return r
}

// together has the windows of others run while r waits.
func together(all ...*rig) {
	for _, r := range all {
		r.with = slices.DeleteFunc(slices.Clone(all), func(o *rig) bool { return o == r })
	}
}

// draw paints the window, as the application does each frame: a link can be
// clicked where it was last drawn, and images load as they are.
func (r *rig) draw() *canvas.CPUSurface {
	r.frame()
	surf := canvas.NewCPUSurface(r.w, r.h)
	surf.FillRect(image.Rect(0, 0, r.w, r.h), theme.Active().Tokens.SurfaceDim)
	r.mw.DrawSurface(surf)
	return surf
}

func (r *rig) shot(name string) {
	file := wikireal.ShotFile(name)
	if file == "" {
		return
	}
	r.draw()
	r.quiet(300 * time.Millisecond) // motion settles
	surf := r.draw()
	f, err := os.Create(file)
	if err != nil {
		r.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		r.Fatal(err)
	}
}

// point is where in the window a place in the text of the page in front is, which
// it scrolls to when it has to.
func (r *rig) point(text string, off int) (x, y int) {
	r.Helper()
	r.draw()
	ed := r.ed()
	b, p := ed.Bounds(), ed.PointForPosition(at(r.T, ed, text, off))
	if top := p.Y - ed.ScrollOffset(); top < 0 || top > b.H-40 {
		ed.SetScrollOffset(max(0, p.Y-b.H/2))
		r.draw()
	}
	return b.X + p.X + 1, b.Y + p.Y - ed.ScrollOffset() + 8
}

// typeAt clicks at a place in the text and types there.
func (r *rig) typeAt(text string, off int, add string) {
	r.Helper()
	r.quiet(400 * time.Millisecond) // else it is the second half of a double click
	x, y := r.point(text, off)
	r.clickAt(x, y)
	r.caretTo(text, off)
	r.keys(add)
}

// caretTo has the arrow keys do what a click between two narrow letters missed.
func (r *rig) caretTo(text string, off int) {
	r.Helper()
	left := func() int {
		return runesBefore(r.ed(), r.ed().Selection.Focus) - runesBefore(r.ed(), at(r.T, r.ed(), text, off))
	}
	for range 4 {
		switch d := left(); {
		case d > 0:
			r.key(core.KeyArrowLeft)
		case d < 0:
			r.key(core.KeyArrowRight)
		default:
			return
		}
	}
	r.Fatalf("the caret is %d from %q at %d", left(), text, off)
}

// runesBefore counts the document up to a place, which can be the end of one leaf
// or the start of the next.
func runesBefore(ed *editors.Editor, p editors.Position) int {
	n := 0
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if l.NodeID() == p.NodeID {
			return n + p.Offset
		}
		n += l.RuneCount()
	}
	return -1
}

// pick clicks an entry of the menu beside the buttons.
func (r *rig) pick(label string) {
	r.Helper()
	r.press("wiki-more")
	menu := r.p.bar.menu
	i := slices.IndexFunc(menu.Items, func(it menus.MenuItem) bool { return it.Label == label })
	if i < 0 || menu.Items[i].Disabled || !menu.IsOpen() {
		r.Fatalf("the menu does not offer %q", label)
	}
	b := menu.RowBounds(i)
	r.clickAt(b.X+b.W/2, b.Y+b.H/2)
	if menu.IsOpen() {
		r.Fatalf("the click on %q did nothing", label)
	}
}

// fill clicks a text field and types into it.
func (r *rig) fill(id, text string) {
	r.Helper()
	in := r.widget(id).(*inputs.TextInput)
	r.press(id)
	r.keys(text)
	if in.Text() != text {
		r.Fatalf("%s holds %q after typing %q", id, in.Text(), text)
	}
}

// open opens a page by its row in the explorer.
func (r *rig) click(label, page string) {
	r.Helper()
	tree := r.p.docs.Explorer().Tree
	r.until("the row "+label, func() bool {
		return slices.ContainsFunc(tree.VisibleNodes(), func(n *inputs.TreeNode) bool { return n.Label == label })
	})
	r.row(tree, label)
	r.showing(page)
}

func (r *rig) rowLabels() []string {
	var out []string
	for _, n := range r.p.docs.Explorer().VisibleNodes() {
		out = append(out, n.Label)
	}
	return out
}

func (r *rig) shows(ref string) bool {
	return r.ed().Flavor.(editors.MarkdownFlavor).OnLoadImage(ref) != nil
}

func (r *rig) saved() {
	r.Helper()
	r.until("the save", func() bool {
		if n := r.notice(); n != "" {
			r.Fatalf("instead of the save: %s", n)
		}
		return !r.p.HasUnsavedChanges() && len(r.p.saving) == 0
	})
}

// chooseDraft picks a draft in the bar.
func (r *rig) chooseDraft(ref files.Ref, page string) {
	r.Helper()
	r.until("the draft in the list", func() bool { return ref == "" || r.p.draftRow(ref) != nil })
	r.p.OpenDraft(ref)
	r.until("the draft", func() bool { return r.p.ref == ref && r.p.active != "" })
	r.page(page)
	r.until("the page's review", func() bool { return r.p.docs.ReviewStatus().Failed == nil })
}

func hasSuffix(what string, list []string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.HasSuffix(s, what) })
}

// --- the steps -----------------------------------------------------------------------

func (s *story) reads() {
	s.history = &fakeHistory{url: "#/guides/setup/", fn: func(string) {}}
	browser.SetHistory(s.history)
	s.home.Cleanup(func() { browser.SetHistory(nil) })
	s.rita = s.enter("rita", solo())
	r := s.rita
	r.showing("/guides/setup.md")
	r.until("the image", func() bool { return r.shows("images/pier.png") })
	if r.ed().Editable() || r.visible("wiki-edit") || r.visible("wiki-publish") {
		s.Error("a reader is offered to edit")
	}
	if got := r.text("wiki-status"); !strings.HasPrefix(got, "Read only") {
		s.Errorf("status %q", got)
	}
	r.click("Policies", "/policies/_index.md")
	r.click("Fuel", "/policies/fuel.md")
	if got := r.ed().Source(); !strings.Contains(got, "Fuel by day.") {
		s.Errorf("Fuel says %q", got)
	}
}

func (s *story) travels() {
	r, h := s.rita, s.history
	h.arrive("#/")
	r.showing("/_index.md")
	x, y := r.point("Setup", 2)
	r.clickAt(x, y)
	r.showing("/guides/setup.md")
	x, y = r.point("the watch", 4)
	r.clickAt(x, y)
	r.showing("/guides/watch.md")
	if h.url != "#/guides/watch/" {
		s.Errorf("the address is %q", h.url)
	}
	if !r.p.Back() {
		s.Fatal("no Back")
	}
	r.showing("/guides/setup.md")
	if !r.p.Back() {
		s.Fatal("no second Back")
	}
	r.showing("/_index.md")
	if !r.p.Forward() {
		s.Fatal("no Forward")
	}
	r.showing("/guides/setup.md")
	h.arrive("#/guides/watch/") // the browser's own Forward
	r.showing("/guides/watch.md")
	h.arrive("#/guides/nowhere/")
	r.until("the word about it", func() bool { return strings.Contains(r.notice(), "There is no page at /guides/nowhere/") })
	h.arrive("#/")
	r.showing("/_index.md")
}

func (s *story) hidden() {
	r := s.rita
	r.click("Guides", "/guides/_index.md")
	if hasSuffix("Winter berth", r.rowLabels()) {
		s.Errorf("the reader's list has the hidden page: %q", r.rowLabels())
	}
	s.history.arrive("#/guides/winter/")
	r.showing("/guides/winter.md")
	if !strings.Contains(r.ed().Source(), "Closed.") {
		s.Error("the hidden page does not open by its address")
	}
}

func (s *story) startsADraft() {
	s.eli = s.enter("eli", Options{})
	r := s.eli
	r.showing("/_index.md")
	if r.ed().Editable() {
		s.Error("a published page can be edited")
	}
	r.press("wiki-edit")
	r.fill("wiki-edit-name", "New season")
	r.press("wiki-edit-ok")
	r.until("the draft", func() bool { return r.p.ref != "" && r.p.active != "" && r.ed().Editable() })
	s.draft = r.p.ref
	r.until("it in the list", func() bool { return r.p.draftRow(s.draft) != nil })
	if d := r.p.draftRow(s.draft); d.CreatorName != s.srv.People["eli"].Name || d.Name != "New season" {
		s.Errorf("the draft is %+v", d)
	}
	r.click("Guides", "/guides/_index.md")
	if !hasSuffix("Winter berth", r.rowLabels()) {
		s.Errorf("the editor's list lacks the hidden page: %q", r.rowLabels())
	}
}

func (s *story) savesTwoPages() {
	r := s.eli
	r.click("Night watch", "/guides/watch.md")
	r.typeAt("Keep the light", 14, " on")
	r.click("Setup", "/guides/setup.md")
	r.typeAt("Moor at pier one", 13, "number ")
	if !r.p.unsavedText() {
		s.Fatal("the typing did not arrive")
	}
	r.pick("Save all")
	r.saved()
	log := s.srv.Log(string(s.draft))
	first, _, _ := strings.Cut(log, "\n"+"eli@") // commits begin with their author
	if !strings.HasPrefix(log, "eli@example.test ") || !strings.Contains(first, "guides/setup.md") || !strings.Contains(first, "guides/watch.md") {
		s.Errorf("the draft's log:\n%s", log)
	}
	if src, _ := s.srv.Source(string(s.draft), "guides/watch.md"); !strings.Contains(src, "Keep the light on.") {
		s.Errorf("the draft has %q", src)
	}
	if src, _ := s.srv.Source("", "guides/watch.md"); strings.Contains(src, "light on") {
		s.Error("the published page changed")
	}
}

func (s *story) makesAPage() {
	r := s.eli
	r.pick("New page…")
	r.fill("wiki-new-title", "Tides & moorings")
	r.press("wiki-new-ok")
	r.showing("/guides/tides-moorings.md")
	r.until("its title in the list", func() bool { return hasSuffix("Tides & moorings", r.rowLabels()) })
	b := r.ed().Bounds()
	r.clickAt(b.X+b.W/2, b.Y+80)
	r.keys("High water twice a day.")
	r.pick("Save all")
	r.saved()
	if src, _ := s.srv.Source(string(s.draft), "guides/tides-moorings.md"); strings.TrimSpace(src) != "---\ntitle: Tides & moorings\n---\n\nHigh water twice a day." {
		s.Errorf("the new page is %q", src)
	}
}

// primary is the key of the platform's commands.
var primary = map[bool]core.Key{true: core.KeyMeta, false: core.KeyControl}[core.PrimaryModifier() == core.ModMeta]

// chart is a picture worth looking at: waves.
func chart(w, h int, sea color.Color) []byte {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			var c color.Color = color.RGBA{228, 240, 250, 255}
			if y > h/2+int(float64(h)/4*wave(float64(x)/67)) {
				c = sea
			}
			m.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func wave(x float64) float64 { // a sine, near enough
	for x > 1 {
		x -= 2
	}
	return 4 * x * (1 - abs(x))
}

func abs(x float64) float64 { return max(x, -x) }

func (s *story) pastesAnImage() {
	r := s.eli
	data := chart(420, 160, color.RGBA{52, 120, 180, 255})
	// The page is in the draft only, and the wiki takes images for it all the same.
	r.ed().OnClipboardImage = func() ([]byte, string, bool) { return data, "png", true }
	x, y := r.point("twice a day.", 12)
	r.clickAt(x, y)
	r.key(core.KeyV, primary)
	r.until("the image", func() bool { return len(images(r.ed())) == 1 })
	if ref := images(r.ed())[0]; ref != "images/tides-moorings.png" || !r.shows(ref) {
		s.Errorf("the image is %q, shown %v", ref, r.shows(ref))
	}
	// The same name again, with other bytes, gets a number.
	other := chart(300, 60, color.RGBA{60, 150, 110, 255})
	r.ed().OnClipboardImage = func() ([]byte, string, bool) { return other, "png", true }
	r.key(core.KeyV, primary)
	r.until("the second image", func() bool { return slices.Contains(images(r.ed()), "images/tides-moorings_1.png") })
	r.ed().OnClipboardImage = nil
	r.pick("Save all")
	r.saved()
	b := r.ed().Bounds()
	r.in.X, r.in.Y = b.X+b.W/2, b.Y+b.H/2
	r.in.Drops = []core.DroppedFile{{Name: "x.svg", Data: []byte("<svg/>")}}
	r.frame()
	if n := r.note(imageTopic("/guides/tides-moorings.md")); n.Kind != notify.Error || !strings.Contains(n.Text, "SVG") {
		s.Errorf("a dropped SVG: %+v", n)
	}
	r.shot("1-editor-new-page-with-image")
}

func (s *story) changesSettings() {
	r := s.eli
	r.until("the form", func() bool { return r.p.schema != nil })
	meta := core.FindByID(r.p, "editor-"+r.p.active+"-meta").(*editors.MetaPanel)
	meta.SetExpanded(true)
	r.frame()
	var field *inputs.TextInput
	var find func(core.Widget)
	find = func(w core.Widget) {
		if in, ok := w.(*inputs.TextInput); ok && in.Label() == "Summary" {
			field = in
		}
		for _, c := range w.Children() {
			find(c)
		}
	}
	find(meta)
	if field == nil {
		s.Fatal("the settings have no Summary")
	}
	b := field.Bounds()
	r.clickAt(b.X+b.W/2, b.Y+b.H/2)
	r.keys("When to moor")
	r.key(core.KeyTab)
	meta.SetExpanded(false)
	r.pick("Save all")
	r.saved()
	if src, _ := s.srv.Source(string(s.draft), "guides/tides-moorings.md"); !strings.Contains(src, "description: \"When to moor\"\n") || !strings.HasPrefix(src, "---\ntitle: Tides & moorings\n") {
		s.Errorf("the page is %q", src)
	}
}

func (s *story) isRefused() {
	r := s.eli
	_, before := s.srv.Source(string(s.draft), "guides/tides-moorings.md")
	// A link as the link dialog makes one, to a page that is not there.
	r.ed().SetLink(over(s.T, r.ed(), "twice a day"), "twice a day", "lock.md")
	r.until("the check as it is typed", func() bool { return r.p.bar.pill.Errors() == 1 })
	r.pick("Save all")
	r.until("the refusal", func() bool { return strings.HasPrefix(r.notice(), "Not saved. 1 problem to fix first") })
	rows := r.rows("wiki-notice-list")
	if len(rows) != 1 || !strings.Contains(rows[0], "lock.md") {
		s.Errorf("the findings are %q", rows)
	}
	r.row(r.widget("wiki-notice-list").(*inputs.Tree), rows[0])
	if _, now := s.srv.Source(string(s.draft), "guides/tides-moorings.md"); now != before {
		s.Error("a refused save was written")
	}
	if !strings.Contains(r.ed().Source(), "lock.md") || !r.ed().IsDirty() {
		s.Error("the typed text is gone")
	}
	r.ed().SetLink(over(s.T, r.ed(), "twice a day"), "twice a day", "/old/")
	r.until("the check to pass", func() bool { return r.p.bar.pill.Errors() == 0 })
	// A link typed, with the page picked from what is offered.
	r.typeAt("twice a day.", 12, " See [the watch](watc")
	r.quiet(200 * time.Millisecond)
	r.key(core.KeyEnter)
	if got := r.ed().Source(); !strings.Contains(got, "[the watch](/guides/watch/)") {
		s.Fatalf("after picking the page: %q", got)
	}
	r.action("Save again")
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() && r.notice() == "" })
}

// The wiki's roles have no grant on Files nor on the groups, so all of it comes
// from the wiki.
func (s *story) makesPDFs() {
	for who, r := range map[string]*rig{"rita": s.rita, "eli": s.eli} {
		page := "/guides/setup.md"
		r.page(page)
		var name string
		var data []byte
		r.p.opts.SaveFile = func(n string, b []byte, done func(error)) { name, data = n, b; done(nil) }
		r.pick("Save as PDF…")
		r.until("the PDF", func() bool { return data != nil })
		var kept struct{ Name, URL string }
		s.srv.Must(who, "pdf", map[string]any{"draft": string(r.p.ref), "path": strings.TrimPrefix(page, "/")}, &kept)
		if !bytes.HasPrefix(data, []byte("%PDF-")) || name != "Setup.pdf" || name != kept.Name || !bytes.Equal(data, s.srv.Fetch(kept.URL)) {
			s.Errorf("%s got %d bytes as %q, which are not the wiki's %q", who, len(data), name, kept.Name)
		}
	}
}

func (s *story) coEdit() {
	s.emma = s.enter("emma", Options{})
	a, b := s.eli, s.emma
	together(a, b)
	const page = "/guides/tides-moorings.md"
	b.chooseDraft(s.draft, page)
	a.page(page)
	a.until("each to know of the other", func() bool { return a.p.docs.CoEditors(page) == 1 && b.p.docs.CoEditors(page) == 1 })
	b.until("the image on the other screen", func() bool { return b.shows("images/tides-moorings.png") })
	a.typeAt("High water", 0, "Now: ")
	b.until("Eli's typing", func() bool { return strings.Contains(b.ed().Source(), "Now: High water") })
	b.typeAt("twice a day", 11, " or so")
	a.until("Emma's typing", func() bool { return strings.Contains(a.ed().Source(), " or so.") })
	if a.ed().Source() != b.ed().Source() {
		s.Errorf("they see\n%q\n%q", a.ed().Source(), b.ed().Source())
	}
	// Each takes back their own, whoever wrote last.
	both := func(what string, has, not string) {
		s.Helper()
		a.until(what, func() bool {
			src := a.ed().Source()
			return src == b.ed().Source() && strings.Contains(src, has) && !strings.Contains(src, not)
		})
	}
	a.key(core.KeyZ, primary)
	both("Eli's undo", " or so.", "Now: ")
	b.key(core.KeyZ, primary)
	both("Emma's undo", "High water", " or so")
	b.key(core.KeyZ, primary, core.KeyShift)
	a.key(core.KeyZ, primary, core.KeyShift)
	a.until("both to have it again", func() bool {
		src := a.ed().Source()
		return src == b.ed().Source() && strings.Contains(src, "Now: High water") && strings.Contains(src, " or so.")
	})
	// Eli puts in an image, and Emma sees it.
	a.ed().OnClipboardImage = func() ([]byte, string, bool) { return chart(200, 50, color.RGBA{190, 90, 70, 255}), "png", true }
	x, y := a.point("Now: ", 2)
	a.clickAt(x, y)
	a.key(core.KeyV, primary)
	b.until("Eli's image to show", func() bool {
		return slices.Contains(images(b.ed()), "images/tides-moorings_2.png") && b.p.docs != nil && b.shows("images/tides-moorings_2.png")
	})
	a.ed().OnClipboardImage = nil
	b.shot("2-two-people-on-one-page")
	b.pick("Save all")
	b.saved()
	a.until("Eli's page to be saved too", func() bool { return !a.p.HasUnsavedChanges() })
	if src, _ := s.srv.Source(string(s.draft), page); src != a.ed().Source()+"\n" || a.notice() != "" {
		s.Errorf("saved %q, Eli has %q and is told %q", src, a.ed().Source(), a.notice())
	}
	// What was written before the save can be taken back after it, at both.
	b.clickAt(b.point(" or so", 2)) // the menu had the focus
	b.key(core.KeyZ, primary)
	both("Emma's undo after the save", "Now: High water", " or so")
	b.key(core.KeyZ, primary, core.KeyShift)
	both("Emma's redo", " or so.", "\x00")
	a.until("nothing to be unsaved", func() bool { return !a.p.HasUnsavedChanges() && !b.p.HasUnsavedChanges() })
}

func (s *story) merges() {
	r := s.eli
	// Somebody who does not edit along saves another text of the page.
	beside := func(page string, change func(string) string) {
		s.Helper()
		src, version := s.srv.Source(string(s.draft), page)
		if change(src) == src {
			s.Fatalf("nothing to change in %q", src)
		}
		var out struct{ Status string }
		s.srv.Must("emma", "save_many", map[string]any{"draft": string(s.draft), "message": "Beside the editor",
			"files": []any{map[string]any{"path": page, "source": change(src), "base_version": version}}}, &out)
		if out.Status != "saved" {
			s.Fatalf("Emma's save: %+v", out)
		}
	}
	// In different places: both texts are in the merged page.
	r.page("/guides/setup.md")
	r.typeAt("Moor at", 4, " well")
	beside("guides/setup.md", func(src string) string { return strings.TrimSpace(src) + "\n\nSleep in turns.\n" })
	r.until("the word that it changed", func() bool { return strings.Contains(r.notice(), "Somebody else changed this page") })
	r.pick("Save all")
	r.until("the refusal", func() bool { return strings.HasPrefix(r.notice(), "Not saved.") })
	r.action("Merge their changes")
	r.until("the merge", func() bool {
		return strings.Contains(r.ed().Source(), "Moor well at") && strings.Contains(r.ed().Source(), "Sleep in turns.")
	})
	r.pick("Save all")
	r.saved()
	if got, _ := s.srv.Source(string(s.draft), "guides/setup.md"); !strings.Contains(got, "Moor well at") || !strings.Contains(got, "Sleep in turns.") {
		s.Errorf("the merged page is %q", got)
	}

	// In one place: the person decides, and the page is not saved before.
	r.page("/guides/watch.md")
	r.typeAt("light on", 0, "small ")
	beside("guides/watch.md", func(src string) string { return strings.Replace(src, "light on", "great light on", 1) })
	r.until("the word that it changed", func() bool { return strings.Contains(r.notice(), "Somebody else changed this page") })
	r.action("Merge their changes")
	r.until("the clash", func() bool { return strings.HasPrefix(r.notice(), "You both changed 1 place.") })
	r.shot("3-both-changed-one-place")
	saves := s.srv.Log(string(s.draft))
	r.pick("Save all")
	r.quiet(500 * time.Millisecond)
	if s.srv.Log(string(s.draft)) != saves {
		s.Error("the page was saved with a place nobody has settled")
	}
	r.action("Take theirs here")
	r.until("it to be settled", func() bool { return r.notice() == "" })
	// All of it is theirs, so there is nothing to save.
	r.until("the page to be as saved", func() bool { return !r.p.HasUnsavedChanges() && len(r.p.saving) == 0 && r.notice() == "" })
	if got, _ := s.srv.Source(string(s.draft), "guides/watch.md"); !strings.Contains(got, "great light on.") || strings.Contains(got, "small") {
		s.Errorf("the merged page is %q", got)
	}
}

func (s *story) review() {
	const page = "/guides/watch.md"
	eli, emma, rita := s.eli, s.emma, s.rita
	together(eli, emma, rita)
	rita.chooseDraft(s.draft, page)
	emma.page(page)
	eli.page(page)
	me := s.srv.People

	// The reader asks about a word; both editors have it at once.
	rita.ed().Selection = over(s.T, rita.ed(), "light")
	rita.compose("Which light?")
	want := me["rita"].ID + ":Which light?"
	for who, r := range map[string]*rig{"Eli": eli, "Emma": emma} {
		r.until("the comment on "+who+"'s screen", func() bool { return said(r.ed()) == want })
	}
	// Emma answers and suggests, which the reader sees.
	id := emma.ed().Comments.Threads()[0].ID
	follow(margin(emma.p, id+".row-reply"))
	emma.frame()
	emma.press(margin(emma.p, id+".inline-text").ID())
	emma.keys("The big one.")
	emma.press(margin(emma.p, id+".inline-submit").ID())
	rita.until("the answer", func() bool { return said(rita.ed()) == want+"+"+me["emma"].ID+":The big one." })
	emma.ed().SetSuggesting(true)
	emma.typeAt("great light", 0, "very ")
	emma.ed().DeleteRange(over(s.T, emma.ed(), "Keep "))
	emma.ed().SetSuggesting(false)
	list := me["emma"].ID + " + -Keep ; " + me["emma"].ID + " +very  -"
	for who, r := range map[string]*rig{"Eli": eli, "Rita": rita} {
		r.until("the suggestions on "+who+"'s screen", func() bool { return suggestedOn(r.ed()) == list })
	}
	eli.until("the number in the bar", func() bool { return strings.Contains(eli.text("wiki-status"), "2 suggestions to settle") })
	if src, _ := s.srv.Source(string(s.draft), page); strings.Contains(src, "very") {
		s.Error("a suggestion is in the saved text")
	}
	eli.until("everything to be stored", func() bool {
		return !eli.p.HasUnsavedChanges() && !emma.p.HasUnsavedChanges() && !rita.p.HasUnsavedChanges()
	})
	for _, r := range []*rig{eli, emma, rita} {
		r.signedBy(me["rita"].Name, me["emma"].Name)
	}
	eli.shot("4-editor-suggestions-and-comments")
	rita.shot("5-reader-comments")
}

// compose writes a comment in the margin, which is away until there are comments.
func (r *rig) compose(text string) {
	r.Helper()
	if !r.p.docs.CommentsShown() {
		r.p.docs.ToggleComments()
		r.frame()
	}
	r.press(margin(r.p, "composer-text").ID())
	r.keys(text)
	r.press(margin(r.p, "composer-submit").ID())
}

func (s *story) readerLimits() {
	r := s.rita
	before := r.ed().Source()
	x, y := r.point("light", 2)
	r.clickAt(x, y)
	r.keys("zzz")
	if r.ed().Source() != before || r.ed().Editable() {
		s.Error("a reader changed the text")
	}
	if n := r.p.docs.CoEditors("/guides/watch.md"); n != 0 || s.eli.p.docs.CoEditors("/guides/watch.md") != 1 {
		s.Errorf("the reader is in the co-editing: %d here, %d at Eli's", n, s.eli.p.docs.CoEditors("/guides/watch.md"))
	}
	if margin(r.p, "suggestion:"+s.eli.ed().Suggestions()[0].ID()+".row-proposal-accept") != nil {
		s.Error("a reader is offered to accept")
	}
	// Nor would the server let them, past the page.
	b := s.binding("rita", s.srv.People["rita"].Key)
	channel := channelFor(s.draft, "/guides/watch.md")
	if err := b.Relay.Publish(s.Context(), channel, map[string]any{"kind": "presence"}); !errors.Is(err, collab.ErrRefused) {
		s.Errorf("publishing on the co-editing channel: %v", err)
	}
	ctx, stop := context.WithTimeout(s.Context(), 15*time.Second)
	defer stop()
	if err := b.Relay.Watch(ctx, channel, func(collab.Event) { s.Error("the reader heard typing") }, func() {}, func() {}); !errors.Is(err, collab.ErrRefused) {
		s.Errorf("listening on the co-editing channel: %v", err)
	}
	src, version := s.srv.Source(string(s.draft), "guides/watch.md")
	file := map[string]any{"path": "guides/watch.md", "source": src + "x\n", "base_version": version}
	if code, _ := s.srv.Call("rita", "save_many", map[string]any{"draft": string(s.draft), "message": "x", "files": []any{file}}, nil); code != http.StatusForbidden {
		s.Errorf("a reader's save: %d", code)
	}
}

// sayStop is what the plugin's page says is in the way of a draft, "" before it is there.
func (r *rig) sayStop() string {
	if !r.servedOpen() || r.p.servedPage.view.Missing() || !r.visible("wiki-send-stop") {
		return ""
	}
	return r.text("wiki-send-stop")
}

func (s *story) publishes() {
	s.pat = s.enter("pat", Options{})
	pat, eli := s.pat, s.eli
	together(pat, eli, s.emma, s.rita)
	const page = "/guides/watch.md"
	pat.chooseDraft(s.draft, "/_index.md")
	pat.press("wiki-publish")
	pat.until("what is in the way", func() bool { return strings.Contains(pat.sayStop(), "Suggested edits") })
	if pat.p.button("wiki-send-ok").Enabled {
		s.Error("a draft with suggestions can be published")
	}
	pat.row(pat.widget("wiki-send-list").(*inputs.Tree), pat.rows("wiki-send-list")[1]) // under "Suggested edits"
	pat.showing(page)
	if src := s.srv.Published("guides/watch.md"); !strings.Contains(src, "Keep the light.") {
		s.Errorf("a refused publish changed the published page: %q", src)
	}
	pat.shot("6-publish-refused")
	// Eli accepts one and rejects the other.
	ids := eli.ed().Suggestions()
	eli.press(margin(eli.p, "suggestion:"+ids[0].ID()+".row-proposal-accept").ID())
	eli.pick("Save all")
	eli.saved()
	eli.press(margin(eli.p, "suggestion:"+ids[1].ID()+".row-proposal-reject").ID())
	pat.until("nothing left on Pat's screen", func() bool { return len(pat.ed().Suggestions()) == 0 })
	pat.until("the bar to say so", func() bool { return pat.text("wiki-status") == "No errors" })
	pat.press("wiki-publish")
	pat.until("the check", func() bool { return pat.servedOpen() && !pat.p.servedPage.view.Missing() })
	pat.press("wiki-send-ok")
	pat.until("the published pages", func() bool { return pat.p.ref == "" && pat.p.active == page })
	pat.until("the new text", func() bool { return strings.Contains(pat.ed().Source(), "great light on.") })
	if src := s.srv.Published("guides/watch.md"); !strings.Contains(src, "the great light on.") || strings.Contains(src, "Keep") || strings.Contains(src, "very") {
		s.Errorf("the repository has %q", src)
	}
	if src := s.srv.Published("guides/tides-moorings.md"); !strings.Contains(src, "Now: High water [twice a day](/old/) or so.") {
		s.Errorf("the repository has %q", src)
	}
	// The others had it open.
	for who, r := range map[string]*rig{"Eli": eli, "Emma": s.emma, "Rita": s.rita} {
		r.until(who+" to be told", func() bool { return strings.HasPrefix(r.notice(), "This draft is gone") })
		r.action("Go to the published pages")
		r.until(who+"'s published pages", func() bool { return r.p.ref == "" && r.p.active != "" })
		r.page(page)
		r.until("the new text at "+who+"'s", func() bool { return strings.Contains(r.ed().Source(), "great light on.") })
	}
	s.draft = ""
}

// newDraft has Eli make a draft and open a page of it.
func (s *story) newDraft(name, page string) {
	s.Helper()
	r := s.eli
	r.press("wiki-edit")
	r.fill("wiki-edit-name", name)
	r.press("wiki-edit-ok")
	r.until("the draft", func() bool { return r.p.ref != "" && r.p.active != "" && r.ed().Editable() })
	s.draft = r.p.ref
	r.page(page)
}

func (s *story) renames() {
	eli, rita := s.eli, s.rita
	s.newDraft("Tidy up", "/guides/watch.md")
	rita.chooseDraft(s.draft, "/guides/watch.md")
	rita.compose("Still true?")
	want := s.srv.People["rita"].ID + ":Still true?"
	eli.until("the comment", func() bool { return said(eli.ed()) == want })
	_ = eli.p.renameEntry(files.FileEntry{Path: "/guides/watch.md", Name: "watch.md", Label: "Night watch"}, "night-watch")
	eli.until("the question about links", func() bool { return eli.isOpen("wiki-ask-dialog") })
	contains(s.T, "question", eli.text("wiki-ask-body"), "Setup", "Tides & moorings")
	eli.press("wiki-ask-ok")
	eli.showing("/guides/night-watch.md")
	eli.until("the comment on the moved page", func() bool { return said(eli.ed()) == want && !eli.p.HasUnsavedChanges() })
	for _, page := range []string{"guides/setup.md", "guides/tides-moorings.md"} {
		if src, _ := s.srv.Source(string(s.draft), page); strings.Contains(src, "(watch.md)") || strings.Contains(src, "/watch/") || !strings.Contains(src, "night-watch") {
			s.Errorf("the link on %s: %q", page, src)
		}
	}
	if code, _ := s.srv.Call("rita", "page", map[string]any{"draft": string(s.draft), "path": "guides/watch.md"}, nil); code == http.StatusOK {
		s.Error("the old page is still there")
	}
	rita.until("Rita to hear of it", func() bool { return rita.notice() != "" })
	eli.page("/guides/setup.md")
	x, y := eli.point("the watch", 4)
	eli.in.SetKey(primary, true)
	eli.clickAt(x, y)
	eli.in.SetKey(primary, false)
	eli.showing("/guides/night-watch.md")
}

func (s *story) cannotSign() {
	eli, pat := s.eli, s.pat
	var out struct{ Status string }
	s.srv.Must("eli", "save_many", map[string]any{"draft": string(s.draft), "message": "Pilots", "files": []any{map[string]any{"path": "policies/pilots.md", "base_version": "",
		"source": "---\ntitle: Pilots\nsignatures:\n  - " + s.srv.People["pat"].Email + "\n---\n\nTake one.\n"}}}, &out)
	eli.pick("Signatures…")
	eli.until("the state", func() bool { return eli.visible("wiki-sign-view") })
	eli.press("wiki-signatures-request")
	eli.press("wiki-ask-ok")
	eli.until("the answer", func() bool { return strings.HasPrefix(eli.text("wiki-sign-note"), "Asked") })
	eli.p.closeReviews()
	pat.chooseDraft(s.draft, "/policies/pilots.md")
	pat.pick("Signatures…")
	pat.until("the reason", func() bool {
		return strings.HasPrefix(pat.text("wiki-sign-note"), "You cannot sign “Pilots” yet: your account has no name")
	})
	if pat.widget("wiki-signatures-sign").(*inputs.Button).Enabled {
		s.Error("Sign is on")
	}
	pat.shot("7-cannot-sign")
	pat.p.closeReviews()
	pat.compose("Which boats?")
	pat.signedBy("You")
	eli.page("/policies/pilots.md")
	eli.signedBy(noName)
}

// signs has Emma sign natively: the program opens the browser, which stands here as a
// command that writes the address down and a client that fills the provider's form.
func (s *story) signs() {
	if s.srv.People["emma"].Password == "" {
		s.Skip("the omni is from before the passwords were told")
	}
	emma, bin := s.emma, s.TempDir()
	asked := filepath.Join(bin, "address")
	for _, name := range []string{"open", "xdg-open"} {
		script := "#!/bin/sh\nprintf %s \"$1\" > '" + asked + ".part' && mv '" + asked + ".part' '" + asked + "'\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			s.Fatal(err)
		}
	}
	s.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	key := s.srv.People["emma"].Key
	emma.p.opts.SigningProof = func(done func(string, error)) func() {
		return signin.Prove(signin.ProofRequest{App: "wiki-e2e", Origin: strings.TrimSuffix(s.srv.Endpoint, "/query"), Key: key}, done)
	}
	s.srv.Must("eli", "save_many", map[string]any{"draft": string(s.draft), "message": "Anchors", "files": []any{map[string]any{"path": "policies/anchors.md", "base_version": "",
		"source": "---\ntitle: Anchors\nsignatures:\n  - " + s.srv.People["emma"].Email + "\n---\n\nTwo at least.\n"}}}, nil)
	s.srv.Must("eli", "signatures.request", map[string]any{"draft": string(s.draft)}, nil)
	emma.chooseDraft(s.draft, "/policies/anchors.md")
	emma.pick("Signatures…")
	// signIn signs who in with the browser that the program opened.
	signIn := func(who string) {
		s.Helper()
		var address []byte
		emma.until("the browser", func() bool { address, _ = os.ReadFile(asked); return address != nil })
		_ = os.Remove(asked)
		jar, _ := cookiejar.New(nil)
		browser := &http.Client{Jar: jar, Timeout: 30 * time.Second}
		form, err := browser.Get(string(address))
		if err != nil {
			s.Fatal(err)
		}
		form.Body.Close()
		back, err := browser.PostForm(form.Request.URL.String(), url.Values{"email": {s.srv.People[who].Email}, "password": {s.srv.People[who].Password}})
		if err != nil {
			s.Fatal(err)
		}
		back.Body.Close()
	}
	for _, c := range []struct{ who, says string }{{"eli", "Nothing was signed"}, {"emma", "You signed 1 page."}} {
		emma.until("Sign", func() bool {
			b, ok := emma.p.lookup("wiki-signatures-sign").(*inputs.Button)
			return ok && b.Enabled
		})
		emma.widget("wiki-signatures-title").(*inputs.TextInput).SetText("Harbour master")
		emma.press("wiki-signatures-sign")
		emma.press("wiki-ask-ok")
		signIn(c.who)
		emma.until("how it ended after "+c.who+" signed in", func() bool { return strings.HasPrefix(emma.text("wiki-sign-note"), c.says) })
	}
	emma.shot("8-signed")
	emma.p.closeReviews()
}

func (s *story) restarts() {
	eli, emma, rita := s.eli, s.emma, s.rita
	together(eli, emma, rita, s.pat)
	const page = "/guides/setup.md"
	eli.page(page)
	emma.chooseDraft(s.draft, "/old.md")
	rita.page(page)
	eli.typeAt("Moor well at", 12, " all times at")
	s.srv.StopOmni()
	eli.typeAt("all times", 9, " and tides")
	eli.compose("Written while it was down")
	eli.pick("Save all")
	eli.until("the failure", func() bool { return strings.HasPrefix(eli.notice(), "Not saved") })
	eli.until("the bar to say that the connection is lost", func() bool { return strings.Contains(eli.text("wiki-status"), "Connection lost") })
	if !strings.Contains(eli.ed().Source(), "Moor well at all times and tides at") {
		s.Fatalf("the text is %q", eli.ed().Source())
	}
	s.srv.StartOmni()
	eli.patience = 90 * time.Second // the wait between tries has grown
	defer func() { eli.patience = 30 * time.Second }()
	eli.until("everybody's connection", func() bool { return eli.p.live.on() && emma.p.live.on() && rita.p.live.on() })
	want := s.srv.People["eli"].ID + ":Written while it was down"
	rita.until("the comment to follow", func() bool { return strings.Contains(said(rita.ed()), want) })
	eli.pick("Save all")
	eli.until("the save", func() bool { return !eli.p.HasUnsavedChanges() && eli.notice() == "" })
	rita.until("the text to reach the reader", func() bool { return strings.Contains(rita.ed().Source(), "Moor well at all times and tides at") })
	// And co-editing works again.
	emma.page(page)
	eli.until("each to know of the other", func() bool { return eli.p.docs.CoEditors(page) == 1 && emma.p.docs.CoEditors(page) == 1 })
	emma.typeAt("all times", 0, "nearly ")
	eli.until("Emma's typing", func() bool { return strings.Contains(eli.ed().Source(), "nearly all times") })
	emma.pick("Save all")
	emma.saved()
	eli.until("Eli's page to be saved too", func() bool { return !eli.p.HasUnsavedChanges() })
}

func (s *story) signsOutAndIn() {
	r := s.emma
	together(r)
	r.page("/old.md")
	r.typeAt("No smoking", 10, " here")
	out := s.binding("emma", "")
	out.Relay = nil
	r.p.Retarget(out)
	r.pick("Save all")
	r.until("the refusal", func() bool { return strings.Contains(r.notice(), "nobody is signed in") })
	if !strings.Contains(r.ed().Source(), "No smoking here.") {
		s.Error("signing out dropped the text")
	}
	r.p.Retarget(s.binding("emma", s.srv.SignIn("emma")))
	r.until("the live updates", func() bool { return r.p.live.was })
	r.pick("Save all")
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() && r.notice() == "" })
	if src, _ := s.srv.Source(string(s.draft), "old.md"); !strings.Contains(src, "No smoking here.") {
		s.Errorf("the draft has %q", src)
	}
	r.pick("Discard this draft…") // Eli's, so she is asked twice
	r.press("wiki-ask-ok")
	r.until("the second question", func() bool { return strings.Contains(r.text("wiki-ask-body"), "was made by "+s.srv.People["eli"].Name) })
	r.press("wiki-ask-ok")
	r.until("the published pages", func() bool { return r.p.ref == "" && r.p.active != "" })
}

func (s *story) speaks() {
	for file, text := range map[string]string{
		"de/_index.md": doc("Mannschaft", "Siehe [Taue](/ropes/) und [Farbe](/paint/)."),
		"en/ropes.md":  doc("Ropes", "Coil them."), "de/ropes-de.md": doc("Taue", "Aufrollen."),
		"en/paint.md": doc("Paint", "Blue."),
		"en/book.md":  doc("Crew book", "For all."), "de/book.md": doc("Handbuch", "Für alle."),
		"books/book.manifest": "# On board\n/ropes.md\n## Colours\npaint.md\n",
	} {
		s.srv.Push(file, text)
	}
	s.srv.Push("en/_index.md", doc("Crew", "See the [ropes](/ropes/)."))
	s.emma.until("the wiki to have what was pushed", func() bool {
		code, _ := s.srv.Call("rita", "page", map[string]any{"path": "en/_index.md"}, nil)
		return code == http.StatusOK
	})
	s.srv.Speak("en,de")
	browser.SetHistory(&fakeHistory{url: "#/", fn: func(string) {}})
	r := s.enter("rita", solo())
	together(r)
	r.showing("/en/_index.md")
	r.until("the guide", func() bool { return r.listed() == "Home/ Crew book/" })
	r.click("Crew book", "/en/book.md")
	r.expand("On board")
	r.until("its section", func() bool { return strings.Contains(r.listed(), "On board/ Ropes Colours/") })
	r.click("Ropes", "/en/ropes.md")
	r.shot("guide")

	r.choose("Deutsch")
	r.showing("/de/ropes-de.md")
	r.until("the German guide", func() bool { return strings.HasPrefix(r.listed(), "Home/ Handbuch/") })
	r.page("/de/_index.md")
	x, y := r.point("Farbe", 2) // nobody translated it
	r.clickAt(x, y)
	r.showing("/en/paint.md")
	r.until("the word about it", func() bool { return strings.Contains(r.notice(), "not translated") })
	r.shot("not-translated")

	r.page("/de/ropes-de.md")
	var name string
	var data []byte
	r.p.opts.SaveFile = func(n string, b []byte, done func(error)) { name, data = n, b; done(nil) }
	r.pick("Save “Handbuch” as PDF…")
	r.until("the printed guide", func() bool { return data != nil })
	if !bytes.HasPrefix(data, []byte("%PDF-")) || name != "Handbuch.pdf" {
		s.Errorf("%d bytes as %q", len(data), name)
	}
	r.choose("English") // the choice is kept for whoever comes next
	r.showing("/en/ropes.md")
}
