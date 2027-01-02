package docpage

import (
	"slices"
	"strconv"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/prompts"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// ProseTabPane is the pane card the page mounts for a prose tab
// (markdown, .docx): a formatting toolbar above a recessed canvas that
// carries the document as a paper sheet, with a fixed-width comment
// margin beside it while there are comments or somebody asks for it. A
// front-matter panel sits above the sheet, hidden and unbound until a host asks
// for it. An editor with the theme.EditorPage variant has the pane to itself,
// without canvas or sheet. The static shape (toolbar, canvas, panel, editor,
// comments) is declared in prose_tab_pane.glimmer.go Build(); every child id
// derives from the card's id (<id>-toolbar, <id>-row, <id>-canvas,
// <id>-meta, <id>-doc, <id>-comments). The host configures the editor (SetFlavor,
// plus Reload where it was built from source), binds the toolbar with
// SetEditor, and wires the comment source over the editor's store.
//
// A document whose text people may write themselves can be shown as that text instead
// (offerSource, ShowSource).
//
// Between toolbar and sheet are the controls for suggested edits, for a document
// whose suggestions are stored (offerSuggesting): a bar while there are any, and
// a note on what can be suggested while the mode is on.
type ProseTabPane struct {
	*core.BaseWidget
	// offered is offerSuggesting's switch; seen is what the bar shows.
	offered bool
	seen    struct {
		sel        editors.Range
		suggesting bool
		stale      bool
	}
	page bool // fillWithPage's switch
	// narrow is what arrange did last; margin is the comments' width when they are
	// beside the document.
	narrow bool
	margin int
	// open is whether the comments are beside the document, where there is room;
	// counted is how many there were when they were last looked at.
	open    bool
	counted int
	source  sourceView
	onLink  func(core.LinkTarget) // the host's (Options.OnLink), nil for none
}

func (p *ProseTabPane) followLink(t core.LinkTarget) {
	if p.onLink != nil {
		p.onLink(t)
	}
}

// NewProseTabPane builds a prose tab pane: an unbound toolbar above a
// canvas sheet plus a comment margin. The caller configures the editor,
// binds the toolbar and the comment source.
func NewProseTabPane(id string) *ProseTabPane {
	p := &ProseTabPane{BaseWidget: core.NewBaseWidget(id)}
	p.Build()
	// The designer writes an icon's size as a number, which would not follow the theme.
	for _, name := range []string{"-show-source", "-show-comments"} {
		core.FindByID(p, id+name).(*inputs.Button).SetIconSize(theme.Active().Tokens.Space(theme.IconUnitMd))
	}
	// The margin is narrow, and the count beside its filter can need two lines.
	if count, ok := core.FindByID(p, id+"-comments.thread-count").(*inputs.Label); ok {
		count.Wrap = true
		count.SetStretch(1, 0)
		core.FindByID(p, id+"-comments.thread-bar").Base().SetLayoutCrossAlign(core.AlignCenter)
	}
	p.OnUpdate = func() {
		p.syncSource()
		p.syncSuggestions()
		p.fitCanvas()
		core.FindByID(p, id+"-meta-rule").Base().SetVisible(p.page && p.Meta().OwnVisible())
	}
	return p
}

// fillWithPage lets the document be the pane, for an editor whose variant is
// theme.EditorPage: that surface has no frame and a margin of its own, so the mat
// around a paper sheet would be a second one. The front matter is a strip across it
// with a line below, no card of its own.
func (p *ProseTabPane) fillWithPage() {
	p.page = true
	tok := theme.Active().Tokens
	_ = catalog.ApplyVariant(p.Meta(), "Container", "Plain")
	p.Meta().Fill = theme.ColorValue{Token: "SurfaceDim"}
	p.Meta().SetShape(render.Sharp)
	side, top := tok.Space(theme.InsetUnitMd), tok.Space(theme.GapUnitTight)
	p.Meta().SetStyle(&render.Style{Padding: render.Box{Left: side, Top: top, Right: side, Bottom: top}})
	canvas := core.FindByID(p, p.ID()+"-canvas").(*inputs.Container)
	canvas.SetStyle(nil)
	_ = catalog.ApplyVariant(canvas, "Container", "Plain")
	canvas.Fill = theme.ColorValue{}
}

// fitCanvas has the canvas scroll while the open front-matter panel leaves the
// document less height than it can be shown in; its foot would be cut off. The rest
// of the time only the document scrolls.
func (p *ProseTabPane) fitCanvas() {
	canvas := core.FindByID(p, p.ID()+"-canvas").(*inputs.Container)
	meta, doc := p.Meta(), p.Editor()
	want := inputs.OverflowDefault
	if meta.IsVisible() && doc.IsVisible() {
		pad := canvas.EffectivePadding()
		if room := canvas.Bounds().H; room > 0 && meta.Bounds().H+doc.Hints.Min.H+pad.Top+pad.Bottom > room {
			want = inputs.OverflowAuto
		}
	}
	if canvas.OverflowY != want {
		canvas.OverflowY = want
		canvas.Repaint()
	}
}

// Toolbar resolves the pane's toolbar by id.
func (p *ProseTabPane) Toolbar() *editors.EditorToolbar {
	return core.FindByID(p, p.ID()+"-toolbar").(*editors.EditorToolbar)
}

// Editor resolves the pane's editor by id.
func (p *ProseTabPane) Editor() *editors.Editor {
	return core.FindByID(p, p.ID()+"-doc").(*editors.Editor)
}

// Comments resolves the pane's comment margin by id.
func (p *ProseTabPane) Comments() *inputs.Discussion {
	return core.FindByID(p, p.ID()+"-comments").(*inputs.Discussion)
}

// countComments hears how many comments and suggestions there are. The first one opens
// the margin; after that it is as the person has it.
func (p *ProseTabPane) countComments(n int) {
	p.open = p.open || n > 0 && p.counted == 0
	p.counted = n
}

func (p *ProseTabPane) toggleComments() { p.open = !p.open }

// Meta resolves the pane's front-matter panel by id.
func (p *ProseTabPane) Meta() *editors.MetaPanel {
	return core.FindByID(p, p.ID()+"-meta").(*editors.MetaPanel)
}

// offerSuggesting puts the Editing / Suggesting button in the toolbar and the
// controls for suggestions under it, or takes them away.
func (p *ProseTabPane) offerSuggesting(on bool) {
	if p.offered == on {
		return
	}
	p.offered, p.seen.stale = on, true
	tb := p.Toolbar()
	mode := editors.SuggestModeCommand()
	tb.PrefixCommands = slices.DeleteFunc(tb.PrefixCommands, func(c editors.Command) bool { return c.Label == mode.Label })
	if on {
		tb.PrefixCommands = append([]editors.Command{mode}, tb.PrefixCommands...)
	}
	tb.Refresh()
}

// suggestionsChanged has the bar look again.
func (p *ProseTabPane) suggestionsChanged() { p.seen.stale = true }

func (p *ProseTabPane) part(name string) core.Widget {
	return core.FindByID(p, p.ID()+"-suggest"+name)
}

// syncSuggestions brings the bar in line with the document and the caret.
func (p *ProseTabPane) syncSuggestions() {
	ed := p.Editor()
	if !p.seen.stale && p.seen.sel == ed.Selection && p.seen.suggesting == ed.Suggesting {
		return
	}
	p.seen.stale, p.seen.sel, p.seen.suggesting = false, ed.Selection, ed.Suggesting
	list := p.placed()
	p.part("").Base().SetVisible(p.offered && len(list) > 0 && !p.source.on)
	note := p.part("-note").(*inputs.Notice)
	note.SetVisible(p.offered && ed.Suggesting)
	if len(list) == 0 {
		return
	}
	text := strconv.Itoa(len(list)) + " suggestions"
	if len(list) == 1 {
		text = "1 suggestion"
	}
	p.part("-count").(*inputs.Label).SetText(text)
	_, here := ed.SuggestionAt(ed.Selection.Focus)
	p.part("-accept").(*inputs.Button).SetEnabled(here)
	p.part("-reject").(*inputs.Button).SetEnabled(here)
}

// placed are the suggestions that have a place in the text.
func (p *ProseTabPane) placed() []editors.Suggestion {
	return slices.DeleteFunc(p.Editor().Suggestions(), func(s editors.Suggestion) bool { return s.Lost })
}

func (p *ProseTabPane) previousSuggestion() {
	p.Editor().NextSuggestion(-1)
	p.Editor().AcceptFocus()
}

func (p *ProseTabPane) nextSuggestion() {
	p.Editor().NextSuggestion(1)
	p.Editor().AcceptFocus()
}

// settleHere accepts or rejects the suggestion at the caret and goes on to the
// next.
func (p *ProseTabPane) settleHere(accept bool) {
	ed := p.Editor()
	s, ok := ed.SuggestionAt(ed.Selection.Focus)
	if !ok {
		return
	}
	settle(ed, []editors.Suggestion{s}, accept)
	p.nextSuggestion()
}

// settleAll asks, and then settles every suggestion in one undo step.
func (p *ProseTabPane) settleAll(accept bool) {
	n := len(p.placed())
	if n == 0 {
		return
	}
	verb, what := "Reject", "this suggestion"
	if accept {
		verb = "Accept"
	}
	if n > 1 {
		what = "all " + strconv.Itoa(n) + " suggestions"
	}
	prompts.Confirm(p, verb+" "+what+"?", verb, func() { settle(p.Editor(), p.placed(), accept) })
}

func settle(ed *editors.Editor, list []editors.Suggestion, accept bool) {
	var ids []string
	for _, s := range list {
		ids = append(ids, s.IDs...)
	}
	if accept {
		ed.AcceptSuggestion(ids...)
	} else {
		ed.RejectSuggestion(ids...)
	}
}
