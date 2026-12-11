package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// PrintingHelp is the in-app printing guide: a pure-Go page (no
// .glimmer.go) describing the print pipeline and the override contract.
// It doubles as the worked example of a structural print override —
// BuildPrint returns the compact paper composition, omitting the
// screen-only preview section.
//
// **invariant:** BuildPrint never mutates the screen children; the screen
// tree stays interactive while the print tree paginates.
type PrintingHelp struct {
	*core.BaseWidget
}

// NewPrintingHelp builds the screen composition.
func NewPrintingHelp() *PrintingHelp {
	p := &PrintingHelp{BaseWidget: core.NewBaseWidget("printing-help")}
	p.build(false)
	return p
}

// BuildPrint implements print.Builder: the paper composition drops the
// live-preview section (meaningless on paper) and keeps the pipeline and
// override contract.
func (p *PrintingHelp) BuildPrint() core.Widget {
	alt := &PrintingHelp{BaseWidget: core.NewBaseWidget("printing-help-print")}
	alt.build(true)
	return alt
}

func (p *PrintingHelp) build(compact bool) {
	root := inputs.NewContainer("ph-root")
	root.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	root.AddChild(sectionLabel("ph-title", "Printing", theme.UITextStyleHeadline))
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	root.AddChild(sectionLabel("ph-pipe",
		"Pipeline: ForPrint (BuildPrint wins) → ApplyPrintVariants (registered Print variants) → ExpandForPrint (scrolled content in full) → Paginate (splittable prose and tables divide; the rest is atomic) → Layout + Draw each page, raster or vector. See glimmer/print and cmd/print-pdf.",
		theme.UITextStyleBody))
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	root.AddChild(sectionLabel("ph-overrides",
		"Overrides, in precedence order: 1) BuildPrint for a different paper composition. 2) A Print catalog variant for a printer-friendly restyle of the same tree (register once, applied wherever present). 3) BreakBefore / BreakAfter hints, set in the inspector Print section and persisted as Tier-1 bools.",
		theme.UITextStyleBody))
	if !compact {
		// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
		root.AddChild(sectionLabel("ph-preview",
			"Screen only: proof pagination with cmd/print-pdf (go run ./cmd/print-pdf -o out/page.png page.glimmer.go), then embed the page images into a PDF. Oversize blocks are reported with Overflow, never clipped.",
			theme.UITextStyleCaption))
	}
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-08
	p.AddChild(root)
}

func sectionLabel(id, text string, ty theme.UITextStyleVariant) *inputs.Label {
	l := inputs.NewLabel(id, text)
	l.Wrap = true
	l.Typography = ty
	l.SetStretch(1, 0)
	return l
}
