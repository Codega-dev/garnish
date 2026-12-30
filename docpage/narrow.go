package docpage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// Part is one of the three things the page shows side by side when it has the room.
type Part int

const (
	PartDocument Part = iota
	PartFiles
	PartComments
)

// narrowState is the page on a window too narrow for its parts to be side by side,
// a phone's: one of them has the whole width.
//
// **invariant:** the splitter keeps its own ratio, handle and floor in wide, and
// gets them back.
type narrowState struct {
	on   bool
	part Part
	// comments is whether the document in front has any, or may get some.
	comments bool
	wide     struct{ ratio, handle, floor float64 }
}

// Narrow reports whether the page shows one part at a time. The host then offers a
// way to each, see Show.
func (p *Page) Narrow() bool { return p.narrow.on }

// Shown is the part that a narrow page shows.
func (p *Page) Shown() Part { return p.narrow.part }

// HasComments reports whether there is anything to show as PartComments.
func (p *Page) HasComments() bool { return p.narrow.comments }

func (p *Page) showDocument() { p.Show(PartDocument) }

// Show puts a part on a narrow page. Opening a document or going to another tab
// shows the document. On a wide page every part is there already.
func (p *Page) Show(part Part) {
	if p.narrow.part != part {
		p.narrow.part = part
		p.Repaint()
	}
}

// Layout implements core.Widget.
func (p *Page) Layout(r render.Rect) {
	p.ArrangeFor(r.W) // without room, as under a chat that covers it, it stays as it was
	p.BaseWidget.Layout(r)
}

// ArrangeFor sets up the page's parts for a width without laying them out. A host that
// hides the page behind another calls it, so that Narrow keeps telling the truth.
//
// **Requires:** nothing; a width of 0 or less changes nothing.
func (p *Page) ArrangeFor(width int) {
	if width > 0 {
		p.arrange(float64(width) < float64(core.BreakpointSm)*render.UIScale())
	}
}

func (p *Page) arrange(narrow bool) {
	split, _ := core.FindByID(p, "files-page-outer").(*inputs.Splitter)
	if split == nil || split.First == nil || split.Second == nil {
		return
	}
	n := &p.narrow
	if narrow && !n.on {
		n.wide.ratio, n.wide.handle, n.wide.floor = split.Ratio, split.HandleMult, split.MinPaneMult
		split.HandleMult, split.MinPaneMult, split.Hints.Min.W = 0, 0, 0
	}
	if !narrow && n.on {
		split.Ratio, split.HandleMult, split.MinPaneMult = n.wide.ratio, n.wide.handle, n.wide.floor
	}
	n.on = narrow
	files := narrow && n.part == PartFiles
	if files {
		split.Ratio = 1
	} else if narrow {
		split.Ratio = 1e-9 // 0 would have the splitter choose
	}
	split.First.Base().SetVisible(!narrow || files)
	split.Second.Base().SetVisible(!files)
	if c := core.FindByID(p, "files-explorer-close"); c != nil {
		c.Base().SetVisible(files)
	}
	for i := 0; p.editorsTabs != nil && i < p.editorsTabs.Stack().Count(); i++ {
		if pane, ok := p.editorsTabs.Stack().PageAt(i).(*ProseTabPane); ok {
			pane.arrange(narrow, narrow && n.part == PartComments && n.comments)
		}
		if pane, ok := p.editorsTabs.Stack().PageAt(i).(*SlidesTabPane); ok {
			pane.arrange(narrow)
		}
	}
}

// arrange gives the document or its comments the whole width, or puts the comments
// beside the document. Page.syncMargin shows and hides the comments themselves.
func (p *ProseTabPane) arrange(narrow, comments bool) {
	c, sheet := p.Comments(), core.FindByID(p, p.ID()+"-canvas")
	sheet.Base().SetVisible(!comments)
	if narrow == p.narrow {
		return
	}
	p.narrow = narrow
	h := &c.Hints
	if narrow {
		p.margin = h.Max.W
		h.Min.W, h.Max.W = 0, 0
		c.SetStretch(1, 1)
	} else {
		h.Min.W, h.Max.W = p.margin, p.margin
		c.SetStretch(0, 1)
	}
}
