package widgets

import (
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// The canvas hosts its document root inside an inputs.DrawOverlay, so a
// drawn mark is placed relative to the document root and stays on the
// same place of the document when the canvas scrolls or resizes. The
// overlay is a single child of the canvas; the root CanvasNode is its
// content. In the ReadOnly variant the overlay takes no input and the
// canvas edits exactly as before; in the Overlay variant with
// ToolSelect, presses that are not on a mark pass through to the
// document, and a drawing tool takes the pointer for a stroke.

// rootOverlayHost presents the document root to the overlay at the
// overlay's own size: DrawOverlay fits its content by natural aspect,
// so the host reports the overlay's laid-out bounds as its natural
// size and the content rectangle is the overlay's bounds — the root
// fills the canvas exactly as it did as a direct child.
type rootOverlayHost struct {
	*core.BaseWidget
	root *CanvasNode
}

func (h *rootOverlayHost) Measure(c render.Constraints) render.Size {
	if p := h.Parent(); p != nil {
		if b := p.Bounds(); b.W > 0 && b.H > 0 {
			return render.Size{W: b.W, H: b.H}
		}
	}
	if h.root != nil {
		return h.root.Measure(c)
	}
	return render.Size{W: 16, H: 16}
}

func (h *rootOverlayHost) Layout(r render.Rect) {
	if h.BaseWidget.LayoutEngine() != nil {
		h.BaseWidget.Layout(r)
		return
	}
	h.SetBounds(r)
	if h.root != nil {
		h.root.Layout(r)
	}
}

func (h *rootOverlayHost) Draw(s canvas.Surface) {
	if h.root != nil {
		h.root.Draw(s)
	}
}

func (h *rootOverlayHost) Children() []core.Widget {
	if h.root == nil {
		return h.BaseWidget.Children()
	}
	return []core.Widget{h.root}
}

func (h *rootOverlayHost) LayoutInputs() []core.Widget {
	if h.root == nil {
		return h.BaseWidget.LayoutInputs()
	}
	return []core.Widget{h.root}
}

func (c *Canvas) isDirectChild(w core.Widget) bool {
	for _, ch := range c.BaseWidget.Children() {
		if ch == w {
			return true
		}
	}
	return false
}

// rootCanvasNode returns the CanvasNode for the document root, or nil.
func (c *Canvas) rootCanvasNode() *CanvasNode {
	for _, n := range c.nodes {
		if n.ParentNodeID == "" {
			return n
		}
	}
	return nil
}

// ensureOverlay makes the overlay the canvas's child and the document
// root its content. It runs after every (re)materialisation of the
// tree, so a Reset rebuilds the same overlay around the fresh root.
func (c *Canvas) ensureOverlay() {
	if c.overlay == nil {
		c.overlay = inputs.NewDrawOverlay("canvas-overlay")
		c.overlay.SetVariant(inputs.DrawOverlayReadOnly)
		c.host = &rootOverlayHost{BaseWidget: core.NewBaseWidget("canvas-root-host")}
		c.host.SetSelf(c.host)
		c.host.SetLayout(layout.NewVerticalLayout(0))
	}
	root := c.rootCanvasNode()
	if root == nil {
		return
	}
	if c.isDirectChild(root) {
		c.BaseWidget.DetachChild(root)
	}
	if !c.isDirectChild(c.overlay) {
		c.BaseWidget.AddChild(c.overlay)
	}
	if c.host.root != root {
		if c.host.root != nil {
			c.host.RemoveChild(c.host.root)
		}
		c.host.root = root
		c.host.AddChild(root)
	}
	if c.overlay.Content() != core.Widget(c.host) {
		c.overlay.SetContent(c.host)
	}
}

// detachOverlay takes the overlay out of the canvas and drops its
// content without unmounting either, so Reset can rebuild the tree
// under the same overlay.
func (c *Canvas) detachOverlay() {
	if c.overlay == nil {
		return
	}
	if c.overlay.Content() != nil {
		c.overlay.SetContent(nil)
	}
	if c.isDirectChild(c.overlay) {
		c.BaseWidget.DetachChild(c.overlay)
	}
	if c.host != nil && c.host.root != nil {
		c.host.RemoveChild(c.host.root)
		c.host.root = nil
	}
}

// Overlay returns the canvas's draw overlay, or nil before the first
// materialisation.
func (c *Canvas) Overlay() *inputs.DrawOverlay { return c.overlay }

// overlayDrawing reports whether the overlay takes the pointer for a
// drawing tool (Pen, Arrow or Box). Canvas nodes consult it on press:
// while drawing, the press must reach the overlay, not select or start
// a move drag.
func (c *Canvas) overlayDrawing() bool {
	if c.overlay == nil || c.overlay.Variant == inputs.DrawOverlayReadOnly {
		return false
	}
	switch c.overlay.Tool() {
	case inputs.ToolPen, inputs.ToolArrow, inputs.ToolBox:
		return true
	}
	return false
}

// SetOverlayVariant switches the overlay between taking input and
// painting only. A nil overlay is a no-op.
func (c *Canvas) SetOverlayVariant(v inputs.DrawOverlayVariant) {
	if c.overlay != nil {
		c.overlay.SetVariant(v)
	}
}

// SetOverlayTool sets the overlay's active pointer tool.
func (c *Canvas) SetOverlayTool(t inputs.OverlayTool) {
	if c.overlay != nil {
		c.overlay.SetTool(t)
	}
}

// RootContent returns the document root's live widget, or nil.
func (c *Canvas) RootContent() core.Widget {
	if cn := c.rootCanvasNode(); cn != nil {
		return cn.Widget
	}
	return nil
}
