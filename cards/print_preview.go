package cards

import (
	"fmt"
	"image"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/print"
	"github.com/ricochet2200/glimmer/theme"
)

// PrintPreview is a design-surface pager over a rendered print document:
// the current sheet scaled into view plus Prev / "N of M" / Next chrome.
// A host renders a tree with print.RenderDocument and hands the widget the
// source (SetDocument re-renders, so it always reflects the current
// document), then embeds it wherever a preview belongs — a dialog, a side
// panel, a dedicated page.
//
// **invariant:** the displayed sheet, pager text, and button enables always
// describe the same index: refresh is the sole mutator of all three, and
// every entry point (SetDocument, SetPage, Next, Prev) funnels through it.
type PrintPreview struct {
	*core.BaseWidget
	spec   print.PageSpec
	opts   print.Options
	images []*image.RGBA
	idx    int

	sheet *inputs.Image
	pager *inputs.Label
	prev  *inputs.Button
	next  *inputs.Button
}

// NewPrintPreview constructs an empty preview (no document: "No pages",
// both buttons disabled).
func NewPrintPreview(id string) *PrintPreview {
	p := &PrintPreview{BaseWidget: core.NewBaseWidget(id)}
	p.SetSelf(p)
	p.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	p.sheet = inputs.NewImage(id+"-sheet", nil)
	p.sheet.Fit = inputs.FitContain
	p.sheet.SetFixedSize(360, 508) // A4 ratio at a dialog-friendly size
	p.pager = inputs.NewLabel(id+"-pager", "No pages")
	p.prev = inputs.NewButton(id+"-prev", "‹ Prev")
	p.prev.SetVariant(theme.ButtonText)
	p.next = inputs.NewButton(id+"-next", "Next ›")
	p.next.SetVariant(theme.ButtonText)
	p.prev.SubscribeClicked(func() { p.Prev() })
	p.next.SubscribeClicked(func() { p.Next() })
	nav := inputs.NewContainer(id + "-nav")
	nav.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	nav.AddChild(p.prev)
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	nav.AddChild(p.pager)
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	nav.AddChild(p.next)
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	p.AddChild(p.sheet)
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	p.AddChild(nav)
	p.refresh()
	return p
}

// SetDocument renders root through the print pipeline and shows the first
// sheet. A nil root (or nothing paginatable) yields the empty state.
func (p *PrintPreview) SetDocument(root core.Widget, spec print.PageSpec, opts print.Options) {
	res := print.RenderDocument(root, spec, opts)
	p.images = res.Images
	p.spec = spec
	p.opts = opts
	p.idx = 0
	p.refresh()
}

// PageCount reports the rendered sheet count.
func (p *PrintPreview) PageCount() int { return len(p.images) }

// CurrentPage is the 1-based displayed sheet, or 0 when empty.
func (p *PrintPreview) CurrentPage() int {
	if len(p.images) == 0 {
		return 0
	}
	return p.idx + 1
}

// PageText is the pager caption ("2 of 5", "No pages" when empty).
func (p *PrintPreview) PageText() string { return p.pager.Text }

// SetPage shows sheet i (0-based), clamped into range.
func (p *PrintPreview) SetPage(i int) {
	if i < 0 {
		i = 0
	}
	if i >= len(p.images) {
		i = len(p.images) - 1
	}
	p.idx = i
	p.refresh()
}

// Next advances one sheet, stopping at the last.
func (p *PrintPreview) Next() { p.SetPage(p.idx + 1) }

// Prev goes back one sheet, stopping at the first.
func (p *PrintPreview) Prev() { p.SetPage(p.idx - 1) }

// refresh is the sole state mutator: sheet image, pager caption, and both
// button enables always agree. At either end the exhausted direction
// disables (the universal pager convention) rather than hiding.
func (p *PrintPreview) refresh() {
	if len(p.images) == 0 {
		p.idx = 0
		p.sheet.Source = nil
		p.pager.SetText("No pages")
		p.prev.SetEnabled(false)
		p.next.SetEnabled(false)
		p.sheet.Repaint()
		return
	}
	if p.idx < 0 {
		p.idx = 0
	}
	if p.idx >= len(p.images) {
		p.idx = len(p.images) - 1
	}
	p.sheet.Source = p.images[p.idx]
	p.sheet.Repaint()
	p.pager.SetText(fmt.Sprintf("%d of %d", p.idx+1, len(p.images)))
	p.prev.SetEnabled(p.idx > 0)
	p.next.SetEnabled(p.idx < len(p.images)-1)
}
