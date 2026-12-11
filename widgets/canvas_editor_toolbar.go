package widgets

import (
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/render"
)

// This file hosts the canvas-side rich-text authoring surface: the
// in-place edit session on an Editor node plus the floating formatting
// toolbar. The toolbar WIDGET itself lives in glimmer
// (editors.NewEditorToolbar) and is shared with every other host
// (files, wiki); what lives here is only the designer mounting —
// selection-driven lifetime and canvas-space positioning, following the
// contextMenu overlay precedent. Nothing here persists: the session
// commits into node.Props["Source"], which round-trips through
// sourcetrip's SetSource hooks, and the toolbar is never part of the
// document or the emit.

// showEditorToolbar builds (or rebinds) the shared formatting toolbar for
// the selected node's live editor. The toolbar reads the editor's
// flavor Commands, so Markdown/RichText get marks, headings, and lists
// while Plain gets only the Undo/Redo baseline — the same bar files and
// wiki show. Rebinding to the same widget is a no-op beyond
// repositioning, so selection churn is cheap.
func (c *Canvas) showEditorToolbar(nodeID string, ed *editors.Editor) {
	if ed == nil || !ed.Editable() {
		c.hideEditorToolbar()
		return
	}
	if c.editorToolbar != nil && c.editorToolbarNode == nodeID && c.editorToolbar.Editor == ed {
		c.positionEditorToolbar()
		return
	}
	c.hideEditorToolbar()
	tb := editors.NewEditorToolbar(ed)
	tb.SetParent(c)
	c.editorToolbar = tb
	c.editorToolbarNode = nodeID
	c.positionEditorToolbar()
}

// hideEditorToolbar detaches the formatting toolbar, if any. The toolbar
// is design-time chrome — it is not a document child and never emits.
func (c *Canvas) hideEditorToolbar() {
	c.editorToolbar = nil
	c.editorToolbarNode = ""
}

// syncEditorToolbar points the toolbar at the current selection: an
// editable Editor node shows the bar bound to its live widget, anything
// else hides it. Lifetime follows selection (not focus) deliberately —
// clicking a toolbar button moves keyboard focus off the editor, and a
// focus-bound bar would vanish mid-click before Apply runs.
func (c *Canvas) syncEditorToolbar() {
	if c.selected == "" {
		c.hideEditorToolbar()
		return
	}
	cn := c.FindCanvasNode(c.selected)
	if cn == nil {
		c.hideEditorToolbar()
		return
	}
	ed, ok := cn.Widget.(*editors.Editor)
	if !ok || !ed.Editable() {
		c.hideEditorToolbar()
		return
	}
	c.showEditorToolbar(c.selected, ed)
}

// positionEditorToolbar docks the bar flush to its node — same X and
// width, touching the top edge — so it reads as part of the widget,
// the way the files and wiki panes stack toolbar over editor. Flush
// (no gap) is what sells "part of the widget" versus "thing floating
// nearby". The bar stays out of the layout flow: the canvas node keeps
// measuring exactly what the emitted page will. When the node sits at
// the canvas top with no room above, the bar docks below it instead.
// Coordinates are the same canvas space the selection ring reads
// (cn.Bounds), so nested scrolling tracks identically.
func (c *Canvas) positionEditorToolbar() {
	tb := c.editorToolbar
	if tb == nil {
		return
	}
	cn := c.FindCanvasNode(c.editorToolbarNode)
	if cn == nil {
		c.hideEditorToolbar()
		return
	}
	nb := cn.Bounds()
	nat := tb.Measure(render.Constraints{})
	cb := c.Bounds()
	w := nb.W
	if nb.X+w > cb.X+cb.W {
		w = cb.X + cb.W - nb.X
	}
	y := nb.Y - nat.H
	if y < cb.Y {
		y = nb.Y + nb.H
	}
	tb.Layout(render.Rect{X: nb.X, Y: y, W: w, H: nat.H})
}

// beginEditorEdit opens an in-place edit session on the node's live
// editor: select the node, capture the undo baseline, take the editor
// live so gestures reach it first per the dispatcher contract, focus it
// for typing, and raise the toolbar. The baseline is captured here (not
// at commit) so one session reverts with one undo step. Going live also
// disarms the canvas move press: a text drag from here selects text
// (the editor owns it); widget moves resume after commit.
func (c *Canvas) beginEditorEdit(nodeID string, ed *editors.Editor) {
	if c.selected != nodeID {
		c.setSelected(nodeID)
	}
	if c.editorEditNode != nodeID {
		c.editorEditNode = nodeID
		c.editorEditBaseline = c.doc.Clone()
		c.editorEditRefreshPending = false
	}
	setEditorSubtreeInert(ed, false)
	c.movePressID = ""
	c.syncEditorToolbar()
	dispatch.SetFocus(ed)
}

// commitEditorEdit ends the session, writing the live document back into
// node.Props["Source"] when it changed, and returns the editor to inert
// so clicks select and drags move the node again. Unchanged sessions
// commit nothing (no snapshot spam from a focus tour). A canvas rebuild
// deferred mid-session (see refreshNodeWidget) replays now that the
// caret is gone.
func (c *Canvas) commitEditorEdit(nodeID string, ed *editors.Editor) {
	if c.editorEditNode != nodeID {
		return
	}
	c.editorEditNode = ""
	setEditorSubtreeInert(ed, true)
	baseline := c.editorEditBaseline
	c.editorEditBaseline = nil
	node := c.doc.FindByID(nodeID)
	if node == nil || baseline == nil {
		c.editorEditRefreshPending = false
		return
	}
	src := ed.Source()
	if cur, _ := node.Props["Source"].(string); cur != src {
		if node.Props == nil {
			node.Props = map[string]interface{}{}
		}
		if src == "" {
			delete(node.Props, "Source")
		} else {
			node.Props["Source"] = src
		}
		c.relayout()
		c.RecordSnapshot(baseline)
		c.FireMutate()
	}
	if c.editorEditRefreshPending {
		c.editorEditRefreshPending = false
		c.refreshNodeWidget(nodeID)
	}
	c.Repaint()
}
