package docpage

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/collab"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/slides"
	"github.com/ricochet2200/glimmer/slides/slideedit"
	"github.com/ricochet2200/glimmer/slidescript"
)

const tour = `---
title: Harbour tour
---

---
title: Welcome
background: images/pier.png
---

# Welcome

---
title: Market
---

# The market

![A stall](images/stall.png) and [the first slide](#slide-1), [the last](#slide-3), [prices](/prices/)

---
background: "#e8f1f8"
---

# The lighthouse
`

// deckBench is a page with a deck open, in a window, with a clock that moves when it is
// told to.
type deckBench struct {
	*testing.T
	p    *Page
	pane *SlidesTabPane
	at   time.Time
	w, h int
}

func openTour(t *testing.T, backend files.FS, opts Options, editable bool) *deckBench {
	t.Helper()
	p, _ := pageOver(t, backend, opts)
	b := &deckBench{T: t, p: p, at: time.Unix(1000, 0), w: 1200, h: 700}
	p.now = func() time.Time { return b.at }
	p.SetEditable(editable)
	p.OpenPath("/talks/tour.ss")
	if b.pane = p.slidesPane("/talks/tour.ss"); b.pane == nil {
		t.Fatal("the deck has no pane")
	}
	b.frame()
	return b
}

func tourFS(t *testing.T) *files.MemFS {
	t.Helper()
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/talks/tour.ss": tour}); err != nil {
		t.Fatal(err)
	}
	return mem
}

func (b *deckBench) frame() {
	b.p.Layout(render.Rect{W: b.w, H: b.h})
	var update func(core.Widget)
	update = func(w core.Widget) {
		w.Update()
		for _, c := range w.Children() {
			update(c)
		}
	}
	update(b.p)
	b.p.Layout(render.Rect{W: b.w, H: b.h})
}

func (b *deckBench) wait(d time.Duration) { b.at = b.at.Add(d); b.frame() }

func (b *deckBench) press(part string) {
	b.Helper()
	btn := b.pane.part(part).(*inputs.Button)
	if !btn.IsVisible() || !btn.IsEnabled() {
		b.Fatalf("%s cannot be pressed", part)
	}
	btn.TriggerClick()
	b.frame()
}

// parts are what shows of the slides and the text.
func (b *deckBench) parts() string {
	var out []string
	for _, part := range []string{"-canvas", "-stage", "-doc"} {
		if w := b.pane.part(part); w.Base().IsVisible() && !w.Bounds().IsEmpty() {
			out = append(out, part[1:])
		}
	}
	return strings.Join(out, " ")
}

// caretAt puts the caret where text begins.
func (b *deckBench) caretAt(text string) editors.Position {
	b.Helper()
	for _, l := range editors.LeavesInOrder(b.pane.Editor().Doc) {
		if i := strings.Index(l.Text(), text); i >= 0 {
			at := editors.Position{NodeID: l.NodeID(), Offset: len([]rune(l.Text()[:i]))}
			b.pane.Editor().Selection = editors.Range{Anchor: at, Focus: at}
			return at
		}
	}
	b.Fatalf("no %q in the text", text)
	return editors.Position{}
}

func (b *deckBench) shows(slide int) bool {
	view, s := b.pane.canvas().Bounds(), b.pane.Deck().Children()[slide].Bounds()
	return s.Y >= view.Y && s.Bottom() <= view.Bottom()
}

func TestADeckToRead(t *testing.T) {
	b := openTour(t, tourFS(t), Options{}, false)
	if b.parts() != "canvas" || b.pane.part("-show-source").Base().IsVisible() || b.pane.Toolbar().IsVisible() {
		t.Errorf("a reader sees %q", b.parts())
	}
	if n := b.pane.part("-count").(*inputs.Label).Text; n != "3 slides" {
		t.Errorf("count %q", n)
	}
	b.p.ScrollTo("/talks/tour.ss", "slide-3")
	b.frame()
	if !b.shows(2) || b.pane.slideShown() != 2 {
		t.Errorf("at slide %d", b.pane.slideShown()+1)
	}
	b.press("-present")
	if !b.pane.Deck().Presenting() {
		t.Error("Present shows nothing")
	}
}

// An address with a slide in it is asked for before there is any layout.
func TestADeckOpensAtASlide(t *testing.T) {
	p, _ := pageOver(t, tourFS(t), Options{})
	b := &deckBench{T: t, p: p, w: 700, h: 350}
	p.SetEditable(false)
	p.OpenPath("/talks/tour.ss")
	p.ScrollTo("/talks/tour.ss", "slide-2")
	b.pane = p.slidesPane("/talks/tour.ss")
	b.frame()
	b.frame()
	view, s := b.pane.canvas().Bounds(), b.pane.Deck().Children()[1].Bounds()
	if s.Y < view.Y || s.Y > view.Y+40 {
		t.Errorf("slide 2 is at %d of a view from %d", s.Y, view.Y)
	}

	// Left and opened again, it is where it was.
	y := p.ScrollOffset("/talks/tour.ss")
	p.ClosePath("/talks/tour.ss")
	p.OpenPath("/talks/tour.ss")
	p.ScrollBack("/talks/tour.ss", y)
	for range 5 {
		b.frame()
	}
	if got := p.ScrollOffset("/talks/tour.ss"); y == 0 || got != y {
		t.Errorf("back at %d, was at %d", got, y)
	}
}

func TestTheSlidesFollowTheText(t *testing.T) {
	b := openTour(t, tourFS(t), Options{}, true)
	if b.parts() != "stage" || !b.pane.Toolbar().IsVisible() {
		t.Fatalf("an editor sees %q", b.parts())
	}
	b.press("-show-source")
	if b.parts() != "stage doc" {
		t.Fatalf("Source shows %q", b.parts())
	}
	lead := func() string { return b.pane.Deck().Show().Deck().Slides[1].Lead }
	ed := b.pane.Editor()
	at := b.caretAt("The market")
	b.wait(0)
	if b.pane.Stage().Index() != 1 {
		t.Error("the slide of the caret is not on the stage")
	}
	ed.InsertText(at, "Fish: ")
	b.wait(100 * time.Millisecond)
	if strings.Contains(lead(), "Fish") {
		t.Error("drawn while typing goes on")
	}
	ed.InsertText(at, "Fresh ")
	b.wait(100 * time.Millisecond)
	if strings.Contains(lead(), "Fish") {
		t.Error("the pause does not start again with a key")
	}
	b.wait(100 * time.Millisecond)
	if !strings.HasPrefix(lead(), "# Fresh Fish: The market") {
		t.Errorf("the slide says %q", lead())
	}
	b.press("-show-source")
	if b.parts() != "stage" {
		t.Errorf("with the text put away: %q", b.parts())
	}
	// Reading goes on at the slide that was edited, and editing at the one that was read.
	b.caretAt("The lighthouse")
	b.wait(0)
	b.p.SetEditable(false)
	b.frame()
	if b.parts() != "canvas" || !b.shows(2) || !strings.Contains(lead(), "Fresh Fish") {
		t.Errorf("reading %q at slide %d", b.parts(), b.pane.slideShown()+1)
	}
	b.p.ScrollTo("/talks/tour.ss", "slide-2")
	b.p.SetEditable(true)
	if i := b.pane.Stage().Index(); i != b.pane.slideShown() || i == 0 {
		t.Errorf("editing slide %d", i+1)
	}
}

// A change on the stage is a change of its own part of the text, and one step to undo.
func TestEditingOnTheStage(t *testing.T) {
	b := openTour(t, tourFS(t), Options{}, true)
	ed, stage := b.pane.Editor(), b.pane.Stage()
	undone := func(what, want string) {
		t.Helper()
		if got := ed.Source(); got != want {
			t.Errorf("%s: the text is %q, not %q", what, got, want)
		}
		b.frame()
		if stage.Source() != ed.Source() || !ed.IsDirty() {
			t.Errorf("%s: the stage has %q, dirty %v", what, stage.Source(), ed.IsDirty())
		}
		undo := &core.KeyEvent{Key: core.KeyZ, Modifiers: core.PrimaryModifier()}
		b.pane.OnKeyDown(undo)
		b.wait(time.Second)
		if !undo.Handled || ed.Source() != tour || stage.Source() != tour {
			t.Errorf("%s: one undo leaves %q, and %q on the stage", what, ed.Source(), stage.Source())
		}
	}
	line := ed.Doc.Children()[1].NodeID()
	stage.SetPicture(slideedit.PictureSlot{Picture: slideedit.BackgroundPicture}, "images/quay.png")
	undone("another background", strings.Replace(tour, "images/pier.png", "images/quay.png", 1))
	stage.SetPicture(slideedit.PictureSlot{Slide: 0, Picture: slideedit.NewPicture}, "images/boat.png")
	undone("a new picture", strings.Replace(tour, "# Welcome\n", "# Welcome\n\n![](images/boat.png)\n", 1))
	if ed.Doc.Children()[1].NodeID() != line {
		t.Error("lines were written anew that had not changed")
	}

	// Words typed on the stage are one step.
	stage.SetIndex(2)
	stage.Select(slideedit.Selection{Kind: slideedit.SelectText, Text: slidescript.LeadText})
	text := stage.TextEditor()
	for _, c := range "Old" {
		leaves := editors.LeavesInOrder(text.Doc)
		last := leaves[len(leaves)-1]
		text.InsertText(editors.Position{NodeID: last.NodeID(), Offset: len([]rune(last.Text()))}, string(c))
		b.wait(20 * time.Millisecond)
	}
	if stage.Index() != 2 {
		t.Errorf("typing leads to slide %d", stage.Index()+1)
	}
	undone("typing", strings.Replace(tour, "# The lighthouse", "# The lighthouseOld", 1))

	// What others write in the moment before the stage has it stays.
	ed.InsertText(b.caretAt("The market"), "Fish: ")
	stage.SetPicture(slideedit.PictureSlot{Picture: slideedit.BackgroundPicture}, "images/quay.png")
	b.wait(time.Second)
	want := strings.Replace(strings.Replace(tour, "images/pier.png", "images/quay.png", 1), "The market\n\n!", "Fish: The market\n\n!", 1)
	if ed.Source() != want || stage.Source() != want {
		t.Errorf("both changes make %q, and %q on the stage", ed.Source(), stage.Source())
	}
}

func TestADeckOnAPhone(t *testing.T) {
	b := openTour(t, tourFS(t), Options{}, true)
	b.w = 390
	b.frame()
	if b.parts() != "stage" {
		t.Errorf("a phone starts with %q", b.parts())
	}
	b.press("-show-source")
	if b.parts() != "doc" {
		t.Errorf("Source shows %q", b.parts())
	}
	b.w = 1200
	b.frame()
	if b.parts() != "stage" {
		t.Errorf("wide again: %q", b.parts())
	}
}

func TestSavingAndFindingInADeck(t *testing.T) {
	mem := tourFS(t)
	var dirty int
	b := openTour(t, mem, Options{OnDirty: func(string) { dirty++ }}, true)
	ed := b.pane.Editor()
	ed.InsertText(b.caretAt("The market"), "Open: ")
	if got := b.p.DirtyEditorPaths(); !slices.Equal(got, []string{"/talks/tour.ss"}) || dirty != 1 {
		t.Errorf("dirty %v, %d calls", got, dirty)
	}
	b.p.SaveAll()
	want := strings.Replace(tour, "The market", "Open: The market", 1)
	if got := read(t, mem, "/talks/tour.ss"); got != want {
		t.Errorf("saved %q", got)
	}
	if b.p.HasUnsavedChanges() {
		t.Error("unsaved after the save")
	}
	// Somebody else writes the file, and it is read again.
	mem.WriteFile("/talks/tour.ss", []byte(tour), func(error) {})
	b.p.Reload("/talks/tour.ss")
	b.frame()
	if lead := b.pane.Deck().Show().Deck().Slides[1].Lead; !strings.HasPrefix(lead, "# The market") {
		t.Errorf("after reading again: %q", lead)
	}
}

// follow clicks the link to href on a slide.
func (b *deckBench) follow(slide int, href string) {
	b.Helper()
	s := b.pane.Deck().Children()[slide].(*slides.Slide)
	at, drawn := s.SlideRect(), b.pane.Deck().Show().Slide(slide)
	for y := 2; y < slides.CanvasH; y += 4 {
		for x := 2; x < slides.CanvasW; x += 4 {
			if drawn.LinkAt(float64(x), float64(y)) == href {
				s.OnClick(&core.MouseEvent{Pos: render.Point{X: at.X + x*at.W/slides.CanvasW, Y: at.Y + y*at.H/slides.CanvasH}})
				return
			}
		}
	}
	b.Fatalf("no link to %q", href)
}

func TestLinksOnSlides(t *testing.T) {
	var got []string
	b := openTour(t, tourFS(t), Options{ConfigureDeck: func(s *DeckSetup) {
		if s.Path != "/talks/tour.ss" || s.Editor.Doc != nil && s.Editor.Source() != "" {
			t.Errorf("setup of %s with %q", s.Path, s.Editor.Source())
		}
		s.OnLink = func(href string) { got = append(got, href) }
	}}, false)
	b.follow(1, "/prices/")
	b.follow(1, "#slide-1")
	b.follow(1, "#slide-3")
	b.frame()
	if !slices.Contains(got, "/prices/") || !b.shows(2) {
		t.Errorf("followed %q, at slide %d", got, b.pane.slideShown()+1)
	}
}

func TestPicturesOfADeck(t *testing.T) {
	f := &fetchFS{MemFS: tourFS(t), blobs: map[string][]byte{"images/pier.png": tinyPNG(t), "images/stall.png": tinyPNG(t)}}
	var load func(string) image.Image
	b := openTour(t, f, Options{ConfigureDeck: func(s *DeckSetup) { load = s.Flavor.OnLoadImage }}, true)
	if len(f.asked) != 1 || !slices.Equal(f.asked[0], []string{"images/pier.png", "images/stall.png"}) {
		t.Fatalf("asked for %q", f.asked)
	}
	before := b.pane.Deck().Show().Slide(0)
	f.deliver()
	b.frame()
	if load("images/pier.png") == nil || b.pane.Deck().Show().Slide(0) == before {
		t.Error("the slides are not drawn again with their pictures")
	}
	// One written later is fetched when it is drawn.
	b.pane.Editor().InsertText(b.caretAt("The lighthouse"), "![x](images/late.png) ")
	b.wait(time.Second)
	b.pane.Deck().Show().Slide(2)
	b.frame()
	if len(f.asked) != 2 || !slices.Equal(f.asked[1], []string{"images/late.png"}) {
		t.Fatalf("asked for %q", f.asked)
	}
	before = b.pane.Deck().Show().Slide(2)
	f.blobs = map[string][]byte{"images/late.png": tinyPNG(t)}
	f.deliver()
	b.frame()
	b.frame()
	if b.pane.Deck().Show().Slide(2) == before {
		t.Error("the late picture is not drawn")
	}
}

func TestTwoPeopleInADeck(t *testing.T) {
	mem := tourFS(t)
	relay := &fakeCollabRelay{subs: map[string][]func(collab.Event){}}
	enter := func(who string) *Page {
		p := unmountAtEnd(t, New())
		p.Options.Author = func() string { return who }
		p.UseFS(mem, "/")
		p.UseCollab(stamped{relay, who}, stamped{relay, who})
		p.Wire(nil)
		t.Cleanup(p.CloseAllEditors)
		p.OpenPath("/talks/tour.ss")
		return p
	}
	a, b := enter("uA"), enter("uB")
	pumpEditors(t, "both to be there", []*Page{a, b}, func() bool {
		return a.CoEditors("/talks/tour.ss") == 1 && b.CoEditors("/talks/tour.ss") == 1
	})
	mine := &deckBench{T: t, p: a, pane: a.slidesPane("/talks/tour.ss")}
	mine.pane.Editor().InsertText(mine.caretAt("The market"), "Our: ")
	theirs := b.slidesPane("/talks/tour.ss")
	want := strings.Replace(tour, "The market", "Our: The market", 1)
	pumpEditors(t, "the text to travel", []*Page{a, b}, func() bool { return theirs.Editor().Source() == want })
	theirs.now = func() time.Time { return time.Now().Add(time.Second) }
	theirs.follow()
	if lead := theirs.Deck().Show().Deck().Slides[1].Lead; !strings.HasPrefix(lead, "# Our: The market") {
		t.Errorf("their slide says %q", lead)
	}
	a.SaveAll()
	pumpEditors(t, "the save to be adopted", []*Page{a, b}, func() bool { return !b.HasUnsavedChanges() })
	if got := read(t, mem, "/talks/tour.ss"); got != want {
		t.Errorf("saved %q", got)
	}
}

func TestMistakesShowInTheText(t *testing.T) {
	b := openTour(t, tourFS(t), Options{}, true)
	ed := b.pane.Editor()
	ed.InsertText(b.caretAt("# The lighthouse"), ":::nonsense ")
	testwait.UntilDo(t, 5*time.Second, "a word about a fence that does not exist", b.frame, func() bool { return len(ed.Diagnostics) > 0 })
}
