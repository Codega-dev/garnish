package widgets

import (
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// CanvasFrame is the tab page that a Canvas is in. In a tab that is narrower than the page
// is drawn for, the page is shown smaller, not folded.
type CanvasFrame struct {
	*inputs.FitWidth
	registry *catalog.Registry
	doc      *models.Document
	onSelect func(string)
	onMutate func()
}

// NewCanvasFrame makes the page with its canvas, see NewCanvas. SetContentWidth gives it
// the width that the page is drawn for.
func NewCanvasFrame(reg *catalog.Registry, doc *models.Document, onSelect func(string), onMutate func()) *CanvasFrame {
	f := &CanvasFrame{
		FitWidth: inputs.NewFitWidth("canvas-frame"),
		registry: reg, doc: doc, onSelect: onSelect, onMutate: onMutate,
	}
	f.SetSelf(f)
	f.Build()
	return f
}

// CanvasIn is the canvas that page holds, for the page of a canvas tab.
func CanvasIn(page core.Widget) (*Canvas, bool) {
	f, ok := page.(*CanvasFrame)
	if !ok {
		return nil, false
	}
	c, ok := f.Content().(*Canvas)
	return c, ok
}
