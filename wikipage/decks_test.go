package wikipage

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"example.com/garnish/docpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/slides"
)

const tour = "---\ntitle: Harbour tour\n---\n\n---\ntitle: Welcome\n---\n\n# Welcome\n\n[Who we are](/about/)\n\n---\ntitle: The market\n---\n\n# The market\n"

// talks is site with a deck, and a page that links to its second slide.
func talks() map[string]string {
	pages := site()
	pages["talks/tour.ss"] = tour
	pages["talks/_index.md"] = doc("Talks", "See [the tour](/talks/tour/#slide-2).")
	return pages
}

func (r *rig) slides() *docpage.SlidesTabPane {
	r.Helper()
	v, ok := r.widget("editor-" + r.p.active).(*docpage.SlidesTabPane)
	if !ok {
		r.Fatalf("%q shows no slides", r.p.active)
	}
	return v
}

func TestADeckIsAPage(t *testing.T) {
	h := history(t, "#/talks/tour/#slide-2")
	r := open(t, setup{pages: talks(), opts: solo()})
	r.showing("/talks/tour.ss")
	if got := r.p.PageTitle("/talks/tour.ss"); got != "Harbour tour" {
		t.Errorf("title %q", got)
	}
	r.until("the second slide", func() bool { return r.p.docs.ScrollOffset("/talks/tour.ss") > 0 })
	if len(r.slides().Deck().Children()) != 2 || r.ed().Editable() {
		t.Errorf("%d slides, editable %v", len(r.slides().Deck().Children()), r.ed().Editable())
	}
	// Links lead there and away, and its address is that of any page.
	r.p.docs.ScrollTo("/talks/tour.ss", "slide-1")
	r.frame()
	first := r.slides().Deck().Children()[0].(*slides.Slide).SlideRect()
	for y := first.Y; y < first.Bottom() && r.p.active == "/talks/tour.ss"; y += 6 { // the line of the link
		r.clickAt(first.X+first.W/10, y)
	}
	r.showing("/about.md")
	r.p.OpenHref("/talks/tour")
	r.showing("/talks/tour.ss")
	r.until("the address", func() bool { return h.url == "#/talks/tour/" })
	r.slides().Deck().Present(0)
	r.frame()
	if !r.slides().Deck().Presenting() {
		t.Error("it is not presented")
	}
}

func TestADeckBesideItsPage(t *testing.T) {
	h := history(t, "")
	pages := talks()
	pages["talks/tour.md"] = doc("Notes on the tour", "Notes.")
	r := open(t, setup{pages: pages, opts: solo()})
	r.page("/talks/tour.ss")
	r.until("its own address", func() bool { return h.url == "#/talks/tour.ss" })
	r.p.OpenHref("/talks/tour/")
	r.showing("/talks/tour.md")
}

func TestADeckIsEditedAndSaved(t *testing.T) {
	r := open(t, setup{pages: talks()})
	r.draft("d1")
	r.page("/talks/tour.ss")
	ed := r.ed()
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if l.Text() == "# The market" {
			ed.InsertText(editors.Position{NodeID: l.NodeID(), Offset: len(l.Text())}, " hall")
		}
	}
	r.until("the slides to follow", func() bool { return strings.Contains(r.slides().Deck().Source(), "market hall") })
	r.p.SaveAll()
	want := strings.Replace(tour, "# The market", "# The market hall", 1)
	r.until("the save", func() bool { src, _ := r.srv.Page("d1", "talks/tour.ss"); return src == want })
}

// A picture pasted into the text of a slide is stored by the wiki, and stands on that slide.
func TestAPictureOnASlide(t *testing.T) {
	r := open(t, setup{pages: talks()})
	r.draft("d1")
	r.page("/talks/tour.ss")
	stage := r.slides().Stage()
	stage.SetIndex(1)
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	_, _ = stage.TextEditor().OnInsertImage(data.Bytes(), "png")
	stage.SetIndex(0)
	r.until("the picture", func() bool { return strings.Contains(r.ed().Source(), "# The market\n\n![](images/tour") })
	if stage.Source() != r.ed().Source() {
		t.Errorf("the stage has %q", stage.Source())
	}
	_, _ = stage.TextEditor().OnInsertImage([]byte("<svg/>"), "svg")
	if last := r.notes[len(r.notes)-1]; !strings.Contains(last.Text, "SVG") {
		t.Errorf("an SVG says %+v", last)
	}
}

func TestNewPresentation(t *testing.T) {
	r := open(t, setup{pages: talks()})
	r.draft("d1")
	r.page("/talks/tour.ss")
	r.menu("New presentation…")
	contains(t, "where", r.text("wiki-new-where"), "Talks")
	if r.p.dialog("wiki-new-dialog").Title != "New presentation" || r.visible("wiki-new-folder") {
		t.Error("the dialog asks for a page")
	}
	r.p.input("wiki-new-title").SetText("Q: what now?")
	r.press("wiki-new-ok")
	r.showing("/talks/q-what-now.ss")
	src, _ := r.srv.Page("d1", "talks/q-what-now.ss")
	if src != "---\ntitle: \"Q: what now?\"\n---\n\n---\ntitle: \"Q: what now?\"\n---\n\n# Q: what now?\n" {
		t.Errorf("created %q", src)
	}
	if !r.ed().Editable() || len(r.slides().Deck().Children()) != 1 {
		t.Error("the new presentation is not open for writing")
	}
	// The explorer has a button for it, and a page after a presentation is a page.
	r.press("files-explorer-new-slides")
	if !r.isOpen("wiki-new-dialog") {
		t.Fatal("the button asks nothing")
	}
	r.p.dialog("wiki-new-dialog").Close()
	r.menu("New page…")
	if r.p.dialog("wiki-new-dialog").Title != "New page" || !r.visible("wiki-new-folder") {
		t.Error("the dialog asks for a presentation")
	}
}

func TestADeckKeepsItsKind(t *testing.T) {
	r := open(t, setup{pages: talks()})
	r.draft("d1")
	r.page("/talks/tour.ss")
	_ = r.p.renameEntry(entry("/talks/tour.ss", "Harbour tour", false), "walk")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-ok")
	r.showing("/talks/walk.ss")
	if src, _ := r.srv.Page("d1", "talks/_index.md"); !strings.Contains(src, "(/talks/walk/#slide-2)") {
		t.Errorf("the link is %q", src)
	}
}

// The slides are what a link into a deck can name.
func TestLinksIntoADeck(t *testing.T) {
	r := open(t, setup{pages: talks()})
	r.draft("d1")
	r.page("/talks/_index.md")
	r.until("the slides", func() bool { return len(r.p.headingsOf("/talks/tour.ss")) == 2 })
	if hs := r.p.headingsOf("/talks/tour.ss"); hs[1] != (heading{"The market", "slide-2"}) {
		t.Errorf("%+v", hs)
	}
}

func TestThePDFOfADeck(t *testing.T) {
	var name string
	var data []byte
	save := func(n string, b []byte, done func(error)) { name, data = n, b; done(nil) }
	r := open(t, setup{pages: talks(), opts: Options{SaveFile: save}})
	r.draft("d1")
	r.page("/talks/tour.ss")
	r.menu("Save as PDF…") // the server makes none
	r.until("the PDF drawn here", func() bool { return bytes.HasPrefix(data, []byte("%PDF-")) })
	if n := bytes.Count(data, []byte("/Type /Page\n")) + bytes.Count(data, []byte("/Type /Page ")) + bytes.Count(data, []byte("/Type/Page/")); name != "Harbour tour.pdf" || n != 2 {
		t.Errorf("%q has %d pages", name, n)
	}
}

// What the server finds in a deck is shown at its line, with its remedies.
func TestFindingsInADeck(t *testing.T) {
	r := open(t, setup{pages: talks(), srv: func(s *wikifake.Server) {
		s.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"files": []any{map[string]any{"path": "talks/tour.ss", "findings": []any{map[string]any{"severity": "warning", "code": "broken_link", "message": "No page is there.", "line": 11, "column": 1,
				"anchor": map[string]any{"kind": "link", "target": "/about/"}, "fixes": []any{map[string]any{"label": "Tools", "replace": "/guides/tools/"}}, "new": true}}}}}, op == "validate"
		}
	}})
	r.draft("d1")
	r.page("/talks/tour.ss")
	ed := r.ed()
	var found editors.Diagnostic
	r.until("the finding", func() bool {
		for _, d := range ed.Diagnostics {
			if d.Message == "No page is there." {
				found = d
				return true
			}
		}
		return false
	})
	if text := editors.FindNode(ed.Doc, found.Range.Anchor.NodeID).Text(); found.WholeFile || string([]rune(text)[found.Range.Anchor.Offset:found.Range.Focus.Offset]) != "/about/" {
		t.Errorf("the finding is at %+v of %q", found.Range, text)
	}
	found.Fixes[0].Apply(ed)
	if !strings.Contains(ed.Source(), "[Who we are](/guides/tools/)") {
		t.Errorf("mended to %q", ed.Source())
	}
}

type listener struct{ langs []string }

func (s *listener) Speak(_, lang string, _ func()) { s.langs = append(s.langs, lang) }
func (s *listener) Stop()                          {}

func TestADeckIsReadInItsLanguage(t *testing.T) {
	var s listener
	var v slides.Speaker = speakerIn{&s, "de"}
	v.Speak("Hallo", "", nil)
	v.Speak("Hello", "en", nil)
	if strings.Join(s.langs, " ") != "de en" {
		t.Errorf("read in %q", s.langs)
	}
}
