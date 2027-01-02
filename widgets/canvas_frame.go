package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// CanvasFrame is the tab page that a Canvas is in. In a tab that is narrower than the page
// is drawn for, the page is shown smaller, not folded.
type CanvasFrame struct {
	*inputs.FitWidth
	canvas *Canvas
}

// NewCanvasFrame holds c. pageW is the width its page is drawn for, 0 for none.
func NewCanvasFrame(c *Canvas, pageW int) *CanvasFrame {
	f := &CanvasFrame{FitWidth: inputs.NewFitWidth(c.ID() + "-frame"), canvas: c}
	f.SetSelf(f)
	f.SetContentWidth(pageW)
	f.Build()
	return f
}

// CanvasIn is the canvas that page holds, for the page of a canvas tab.
func CanvasIn(page core.Widget) (*Canvas, bool) {
	f, ok := page.(*CanvasFrame)
	if !ok {
		return nil, false
	}
	return f.canvas, true
}
