package docpage

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	_ "github.com/ricochet2200/glimmer/editors/slidetext" // the look and flavor "Slides Source"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/slides"
	"github.com/ricochet2200/glimmer/slides/slideedit"
	"github.com/ricochet2200/glimmer/slidescript"
)

// sourceStartsOpen is whether a deck that may be edited opens with its text beside it.
const sourceStartsOpen = false

// previewPause is how long after the last key the slides follow the text.
const previewPause = 150 * time.Millisecond

// SlidesTabPane is the pane card the page mounts for a deck of slides (.ss): a bar with
// Present, which shows the slides full screen, and under it the slides as a page to
// read. While the document may be edited a stage to edit on the slides themselves is
// there instead, with the commands to save and undo in the bar, and the Source button
// shows the text beside it. On a narrow page the text takes the place of the stage.
//
// The document is the text in an ordinary editor, shown or not: what is changed on the
// stage is changed there, so saving, undo and co-editing are those of any document.
//
// The static shape is declared in slides_tab_pane.glimmer.go Build(); every child id
// derives from the card's id (<id>-bar, <id>-present, <id>-show-source, <id>-toolbar,
// <id>-count, <id>-row, <id>-canvas, <id>-deck, <id>-stage, <id>-doc).
//
// **invariant:** the slides that show are the editor's text, no older than previewPause.
type SlidesTabPane struct {
	*core.BaseWidget
	now func() time.Time

	editing bool // somebody may change the text
	open    bool // the text shows beside the slides, where there is room
	narrow  bool // one of them shows at a time, and
	instead bool // it is the text

	drawn editors.Node // the document last given to the slides
	shown string       // and its text, with what was changed on the stage since
	due   time.Time    // when a changed text is drawn; zero for none
	caret editors.Position
	slide int // the slide the caret is in
	goal  int // the slide to show once there is a layout; -1 for none

	onLink    func(href string) // the host's, see DeckSetup
	onPicture func(at slideedit.PictureSlot)
}

// NewSlidesTabPane builds a pane without slides. The caller loads the text into
// Editor and binds the toolbar.
func NewSlidesTabPane(id string) *SlidesTabPane {
	p := &SlidesTabPane{BaseWidget: core.NewBaseWidget(id), now: time.Now, open: sourceStartsOpen, goal: -1}
	p.Build()
	// The stage and the text both ask for all the width there is, so each gets half.
	p.Stage().SetPreferredSize(9999, 0)
	p.Editor().SetPreferredSize(9999, 0)
	p.OnUpdate = p.follow
	p.OnKeyDown = p.key
	p.sync()
	return p
}

// Deck is the page of slides, or the slides of the stage while the document is edited.
func (p *SlidesTabPane) Deck() *slides.Deck {
	if p.editing {
		return p.Stage().Deck()
	}
	return p.reading()
}

// Stage resolves the stage by id: what shows while the document may be edited.
func (p *SlidesTabPane) Stage() *slideedit.DeckEditor {
	return core.FindByID(p, p.ID()+"-stage").(*slideedit.DeckEditor)
}

func (p *SlidesTabPane) reading() *slides.Deck {
	return core.FindByID(p, p.ID()+"-deck").(*slides.Deck)
}

// Editor resolves the editor of the deck's text by id.
func (p *SlidesTabPane) Editor() *editors.Editor {
	return core.FindByID(p, p.ID()+"-doc").(*editors.Editor)
}

// Toolbar resolves the pane's toolbar by id.
func (p *SlidesTabPane) Toolbar() *editors.EditorToolbar {
	return core.FindByID(p, p.ID()+"-toolbar").(*editors.EditorToolbar)
}

func (p *SlidesTabPane) canvas() *inputs.Container {
	return core.FindByID(p, p.ID()+"-canvas").(*inputs.Container)
}

func (p *SlidesTabPane) part(name string) core.Widget { return core.FindByID(p, p.ID()+name) }

// left is what stands to the left of the text, or alone: the slides to read, or the
// stage to edit them on.
func (p *SlidesTabPane) left() core.Widget {
	if p.editing {
		return p.Stage()
	}
	return p.canvas()
}

// sourceShown reports whether the text shows.
func (p *SlidesTabPane) sourceShown() bool {
	return p.editing && (p.narrow && p.instead || !p.narrow && p.open)
}

func (p *SlidesTabPane) toggleSource() {
	if p.narrow {
		p.instead = !p.instead
	} else {
		p.open = !p.open
	}
	p.sync()
}

// setEditing says whether the text may be changed.
func (p *SlidesTabPane) setEditing(on bool) {
	if at := p.slideShown(); p.editing != on {
		p.editing = on
		p.show()
		if on {
			p.Stage().SetIndex(at)
		} else {
			p.goal = at
		}
	}
	p.Stage().SetEditable(on)
	p.sync()
}

// arrange puts the text in the place of the slides, or beside them again. Page.arrange
// calls it with every layout.
func (p *SlidesTabPane) arrange(narrow bool) {
	if p.narrow != narrow {
		p.narrow = narrow
		p.sync()
	}
}

// sync shows the parts there are to show.
func (p *SlidesTabPane) sync() {
	source := p.sourceShown()
	p.Editor().SetVisible(source)
	p.canvas().SetVisible(!p.editing)
	p.Stage().SetVisible(p.editing && !(source && p.narrow))
	p.Toolbar().SetVisible(p.editing)
	p.part("-bar-spacer").Base().SetVisible(!p.editing)
	p.part("-count").Base().SetVisible(!p.narrow)
	show := p.part("-show-source").(*inputs.Button)
	show.SetVisible(p.editing)
	show.SetChecked(source)
	p.Repaint()
}

// typed has the slides follow the text once the typing rests.
func (p *SlidesTabPane) typed() { p.due = p.now().Add(previewPause) }

// show gives the slides that show the text as it is.
func (p *SlidesTabPane) show() {
	ed := p.Editor()
	p.drawn, p.due, p.shown = ed.Doc, time.Time{}, ed.Source()
	if p.editing {
		p.Stage().SetSource(p.shown)
	} else {
		p.reading().SetSource(p.shown)
	}
	p.countSlides()
}

// edited makes a change of the stage in the text, as one step to undo.
func (p *SlidesTabPane) edited(e slideedit.Edited) {
	ed, was := p.Editor(), p.shown
	p.shown = e.Source
	if ed.Source() == was && !strings.Contains(was[e.Span.Start:e.Span.End]+e.Text, "\n") {
		// Within a line, where typing on joins the step before it.
		at := editors.Range{Anchor: p.position(e.Span.Start), Focus: p.position(e.Span.End)}
		if at.IsCollapsed() {
			ed.InsertText(at.Anchor, e.Text)
		} else {
			ed.ReplaceRange(at, e.Text)
		}
	} else if _, err := ed.ApplyIncoming(was, e.Source, ""); err != nil {
		p.show() // the stage shows what the text is
	}
	p.caret = ed.Selection.Focus
	p.due = p.now() // when others wrote too the stage has not seen that yet
}

// position is the place in the text at a byte offset of it.
func (p *SlidesTabPane) position(off int) editors.Position {
	var at editors.Position
	for _, line := range p.Editor().Doc.Children() { // slidetext: a paragraph for each line
		for _, leaf := range editors.LeavesInOrder(line) {
			text := leaf.Text()
			at = editors.Position{NodeID: leaf.NodeID(), Offset: len([]rune(text[:min(off, len(text))]))}
			if off <= len(text) {
				return at
			}
			off -= len(text)
		}
		off--
	}
	return at
}

// key takes the document's keys that nothing in the pane has taken: on the stage they
// are for the text, wherever it is.
func (p *SlidesTabPane) key(k *core.KeyEvent) {
	ed := p.Editor()
	if k.Handled || !p.editing || !k.Modifiers.Primary() {
		return
	}
	switch redo := k.Modifiers&core.ModShift != 0; {
	case k.Key == core.KeyS && ed.OnSave != nil:
		if ed.IsDirty() {
			ed.OnSave(ed.Path, ed.Source())
		}
	case k.Key == core.KeyZ && !redo:
		ed.Undo()
	case k.Key == core.KeyZ, k.Key == core.KeyY:
		ed.Redo()
	default:
		return
	}
	k.Handled = true
}

// follow keeps the slides in step with the text and shows the one the caret is in. It
// runs every frame.
func (p *SlidesTabPane) follow() {
	ed := p.Editor()
	fresh := ed.Doc != p.drawn // loaded anew, which no editor announces
	if fresh || !p.due.IsZero() && !p.now().Before(p.due) {
		p.show()
		if fresh {
			p.caret, p.slide = ed.Selection.Focus, 0
		}
	}
	if at := ed.Selection.Focus; p.due.IsZero() && at != p.caret {
		p.caret = at
		if i := p.slideAtCaret(); i != p.slide || p.editing {
			p.slide = i
			p.showSlide(i)
		}
	}
	p.reachGoal()
}

func (p *SlidesTabPane) showSlide(i int) {
	if p.editing {
		p.Stage().SetIndex(i)
	} else {
		p.reading().ScrollToSlide(i)
	}
}

func (p *SlidesTabPane) countSlides() {
	n := p.Deck().Show().Len()
	text := strconv.Itoa(n) + " slides"
	if n == 1 {
		text = "1 slide"
	}
	p.part("-count").(*inputs.Label).SetText(text)
	p.part("-present").(*inputs.Button).SetEnabled(n > 0)
}

// slideAtCaret is the slide whose text the caret is in, the first one above them all.
func (p *SlidesTabPane) slideAtCaret() int {
	ed, at := p.Editor(), 0
	for _, line := range ed.Doc.Children() { // slidetext: a paragraph for each line
		for _, leaf := range editors.LeavesInOrder(line) {
			text := leaf.Text()
			if leaf.NodeID() == ed.Selection.Focus.NodeID {
				at += len(string([]rune(text)[:min(ed.Selection.Focus.Offset, len([]rune(text)))]))
				return max(0, slidescript.Locate(ed.Source()).SlideAt(at))
			}
			at += len(text)
		}
		at++
	}
	return p.slide
}

// slideShown is the slide the person is at: the one on the stage, or the first of the page
// of which at least half shows.
func (p *SlidesTabPane) slideShown() int {
	if p.editing {
		return p.Stage().Index()
	}
	view := p.canvas().Bounds()
	for i, s := range p.reading().Children() {
		b := s.Bounds()
		if 2*(min(b.Bottom(), view.Bottom())-max(b.Y, view.Y)) >= b.H {
			return i
		}
	}
	return max(0, p.reading().SlideAt(view)) // each is higher than the view
}

// refresh draws the slides anew, for a picture that has come.
func (p *SlidesTabPane) refresh() {
	p.reading().Refresh()
	p.Stage().Refresh()
}

func (p *SlidesTabPane) present() { p.Deck().Present(p.slideShown()) }

// scrollTo brings the slide that fragment names ("slide-2", from 1) to the top, once
// there is a layout. It reports whether fragment names a slide.
func (p *SlidesTabPane) scrollTo(fragment string) bool {
	n, ok := strings.CutPrefix(strings.TrimPrefix(fragment, "#"), "slide-")
	i, err := strconv.Atoi(n)
	if !ok || err != nil || i < 1 {
		return false
	}
	p.goal = i - 1
	p.reachGoal()
	return true
}

func (p *SlidesTabPane) reachGoal() {
	if p.goal >= 0 && p.editing && p.Editor().Doc == p.drawn {
		p.Stage().SetIndex(p.goal)
		p.goal = -1
	}
	if p.goal < 0 || p.canvas().Bounds().IsEmpty() || p.reading().Bounds().IsEmpty() || p.Editor().Doc != p.drawn {
		return
	}
	if all := p.reading().Children(); p.goal < p.reading().Show().Len() {
		_, y := p.canvas().ScrollOffset()
		p.canvas().ScrollTo(0, y+all[p.goal].Bounds().Y-p.canvas().Bounds().Y-p.canvas().EffectivePadding().Top)
	}
	p.goal = -1
}

// followLink opens the links on a slide that are the page's own business, as in the text
// of a page: "#slide-3" is in this deck, and an address of the application opens in it.
func (p *SlidesTabPane) followLink(href string) {
	if p.scrollTo(href) {
		return
	}
	if p.onLink != nil {
		p.onLink(href)
	}
	if t := core.ClassifyLink(href); t.Kind == core.LinkApp {
		_ = nav.Open(strings.TrimSpace(t.Href)) // a link never fails a click
	}
}

// pickPicture has the host ask for a picture.
func (p *SlidesTabPane) pickPicture(at slideedit.PictureSlot) {
	if p.onPicture != nil {
		p.onPicture(at)
	}
}

// ── The page's side ─────────────────────────────────────────────────────────

// DeckSetup is one deck of slides as it opens. The page has already set its defaults,
// so a hook changes only what it wants different.
type DeckSetup struct {
	Path string
	// Flavor reads the text on the slides. Set IconLookup for icons.
	Flavor editors.MarkdownFlavor
	// Editor has the deck's text, and holds no document yet. Add validators here.
	Editor *editors.Editor
	// Stage is where the slides are edited. Set the deck's own settings and how pictures
	// are chosen here, and what its TextEditor does with a pasted one.
	Stage *slideedit.DeckEditor
	// OnLink gets every link that is clicked on a slide but those to a slide of the same
	// deck ("#slide-3"), which the page follows. An address of the application
	// (core.LinkApp) it gets too, before the page has the application's router open it
	// (nav.Open): do something with it only where that is not enough. Nil leaves links to
	// other documents and websites alone.
	OnLink func(href string)
	// OnPicture has the person choose a picture for a place on a slide. It is called
	// where the stage picks pictures (slideedit.DeckEditor.PicksPictures).
	OnPicture func(at slideedit.PictureSlot)
	// Speaker reads a presentation aloud. There is one in a browser.
	Speaker slides.Speaker
}

// openSlides builds the tab of a deck.
func (p *Page) openSlides(id, path, src string) (core.Widget, *editors.Editor) {
	pane := NewSlidesTabPane(id)
	if p.now != nil {
		pane.now = p.now
	}
	ed := pane.Editor()
	ed.Path = path
	onLoad, _ := p.ImageLoader(path)
	set := DeckSetup{Path: path, Flavor: editors.MarkdownFlavor{OnLoadImage: onLoad, StrikeCompletedTasks: true},
		Editor: ed, Stage: pane.Stage(), Speaker: newSpeaker(p.post)}
	if p.Options.ConfigureDeck != nil {
		p.Options.ConfigureDeck(&set)
	}
	pane.onLink, pane.onPicture = set.OnLink, set.OnPicture
	pane.reading().Speaker, pane.Stage().Deck().Speaker = set.Speaker, set.Speaker
	pane.reading().SetFlavor(set.Flavor)
	pane.Stage().SetFlavor(set.Flavor)
	ed.Reload(src)
	p.Adopt(path, ed, pane.Toolbar())
	pane.setEditing(!p.readOnly)
	p.prefetchDeck(ed, path, src)
	pane.follow()
	return pane, ed
}

// slidesPane is the pane of the deck open at file, nil when no deck is.
func (p *Page) slidesPane(file string) *SlidesTabPane {
	i, open := p.openEditors[file]
	if !open || p.editorsTabs == nil {
		return nil
	}
	v, _ := p.editorsTabs.Stack().PageAt(i).(*SlidesTabPane)
	return v
}

// prefetchDeck asks a backend that fetches images itself for those of a deck, the
// pictures behind slides among them, all at once. fetchLateImages asks for the ones
// that are written later.
func (p *Page) prefetchDeck(ed *editors.Editor, file, src string) {
	fetcher, ok := p.fs.(ImageFetcher)
	l := p.images[file]
	deck, err := slidescript.Parse(src)
	if !ok || l == nil || err != nil {
		return
	}
	var refs []string
	seen := map[string]bool{"": true}
	add := func(ref string) {
		if !seen[ref] && !elsewhereRe.MatchString(ref) {
			refs = append(refs, ref)
		}
		seen[ref] = true
	}
	for _, s := range deck.Slides {
		if bg := s.Config.Background; !slidescript.IsColor(bg) {
			add(bg)
		}
	}
	for _, m := range imageRefRe.FindAllStringSubmatch(src, -1) {
		add(m[1])
	}
	if len(refs) == 0 {
		return
	}
	l.waiting = true
	fetcher.FetchDocRelativeAsync(context.Background(), file, refs, func(blobs map[string][]byte) {
		got := l.keep(refs, blobs)
		p.post(func() {
			l.waiting = false
			if v := p.slidesPane(file); got && v != nil && v.Editor() == ed {
				v.refresh()
			}
		})
	})
}

// scroller is what shows an open document and can be put back to where it was.
type scroller interface {
	Bounds() render.Rect
	ScrollOffset() int
	SetScrollOffset(y int)
	Repaint()
}

// deckScroller is the slides of a deck as a scroller.
type deckScroller struct{ in *inputs.Container }

func (d deckScroller) Bounds() render.Rect   { return d.in.Bounds() }
func (d deckScroller) ScrollOffset() int     { _, y := d.in.ScrollOffset(); return y }
func (d deckScroller) SetScrollOffset(y int) { d.in.ScrollTo(0, y) }
func (d deckScroller) Repaint()              { d.in.Repaint() }

// scrollerAt is the scroller of the document open at file, nil when none is.
func (p *Page) scrollerAt(file string) scroller {
	if v := p.slidesPane(file); v != nil {
		return deckScroller{v.canvas()}
	}
	if ed := p.editorByPath[file]; ed != nil {
		return ed
	}
	return nil
}

// ScrollOffset is how far the document open at file is scrolled, for ScrollBack; 0
// when none is open there.
func (p *Page) ScrollOffset(file string) int {
	if s := p.scrollerAt(file); s != nil {
		return s.ScrollOffset()
	}
	return 0
}
