package widgets

import (
	"slices"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/samplerows"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// What the canvas shows of a page that is being designed: sample rows, and one of the
// page and its dialogs at a time.
//
// **invariant:** none of it is in the document: only live widgets change, and every
// rebuild of them goes through Reset or installDesignerHooks, which bring it back.

// Part is the page itself, with the id "", or one of the dialogs it opens.
type Part struct{ ID, Name string }

// SetSamples shows rows in the page's Trees, Tables and Lists. An id that the page does
// not have, or rows that do not fit its columns, show nothing: the person may have
// changed the page since.
func (c *Canvas) SetSamples(rows samplerows.Rows) {
	c.samples = rows
	for _, cn := range c.nodes {
		c.fillSamples(cn)
	}
	c.relayout()
	c.Repaint()
}

func (c *Canvas) fillSamples(cn *CanvasNode) {
	rows, ok := c.samples[cn.NodeID]
	if !ok {
		return
	}
	if tree, ok := cn.Widget.(*inputs.Tree); ok {
		_ = samplerows.Show(tree, cn.NodeID, rows)
	}
}

// Parts are the page and its dialogs in document order; nil for a page without dialogs.
func (c *Canvas) Parts() []Part {
	var out []Part
	for i := range c.doc.Root.Children {
		node := &c.doc.Root.Children[i]
		if !c.isDialogNode(node.ID) {
			continue
		}
		name := strings.ReplaceAll(node.ID, "-", " ")
		if name != "" {
			name = strings.ToUpper(name[:1]) + name[1:]
		}
		for _, prop := range []string{"Title", "title"} {
			if t, ok := node.Props[prop].(string); ok && t != "" {
				name = t
				break
			}
		}
		out = append(out, Part{ID: node.ID, Name: name})
	}
	if out == nil {
		return nil
	}
	return slices.Insert(out, 0, Part{Name: "Page"})
}

// isDialogNode reports whether the node opens over the page, which is what the canvas
// has to be told to draw in place (applyDesignSurface).
func (c *Canvas) isDialogNode(id string) bool {
	cn := c.FindCanvasNode(id)
	if cn == nil {
		return false
	}
	_, ok := cn.Widget.(interface{ SetDesignMode(bool) })
	return ok
}

// ShownPart is the id of the dialog that shows, "" for the page.
func (c *Canvas) ShownPart() string { return c.shownPart }

// ShowPart shows a dialog in place of the page, or the page again for "".
func (c *Canvas) ShowPart(id string) {
	if id != "" && !c.isDialogNode(id) {
		id = ""
	}
	if c.selected != "" && c.selected != c.doc.Root.ID && c.partOf(c.selected) != id {
		c.shownPart = id
		c.setSelected("")
	}
	c.shownPart = id
	c.applyPart()
	c.relayout()
	c.Repaint()
}

func (c *Canvas) applyPart() {
	if c.shownPart != "" && !c.isDialogNode(c.shownPart) {
		c.shownPart = ""
	}
	for i := range c.doc.Root.Children {
		id := c.doc.Root.Children[i].ID
		if cn := c.FindCanvasNode(id); cn != nil {
			shown := id == c.shownPart || c.shownPart == "" && !c.isDialogNode(id)
			if cn.Base().IsVisible() != shown {
				cn.SetVisible(shown)
			}
		}
	}
}

// partOf is the part that the node with id is in.
func (c *Canvas) partOf(id string) string {
	for i := range c.doc.Root.Children {
		if top := &c.doc.Root.Children[i]; nodeHolds(top, id) {
			if c.isDialogNode(top.ID) {
				return top.ID
			}
			return ""
		}
	}
	return ""
}

func nodeHolds(n *models.NodeJSON, id string) bool {
	return n.ID == id || slices.ContainsFunc(n.Children, func(ch models.NodeJSON) bool { return nodeHolds(&ch, id) })
}

// showPartOf brings the part with a selected node into view.
func (c *Canvas) showPartOf(id string) {
	if id == "" || id == c.doc.Root.ID {
		return
	}
	if part := c.partOf(id); part != c.shownPart {
		c.shownPart = part
		c.applyPart()
		c.relayout()
	}
}

// ShowNode brings the part with the node into view.
func (c *Canvas) ShowNode(id string) {
	if id != "" && c.FindCanvasNode(id) != nil {
		c.showPartOf(id)
		c.Repaint()
	}
}

// Places are the document's nodes and where they are on the canvas, for the notes that
// are about them.
func (c *Canvas) Places() []cards.NodePlace {
	out := make([]cards.NodePlace, 0, len(c.nodes))
	for _, cn := range c.nodes {
		out = append(out, cards.NodePlace{
			ID: cn.NodeID, Rect: cn.Bounds(),
			Shown: c.partOf(cn.NodeID) == c.shownPart && c.nodeReachable(cn),
		})
	}
	return out
}

// SetLocked makes the page one to look at: nothing on it can be selected or changed, which
// it is while a model works on it.
func (c *Canvas) SetLocked(locked bool) {
	if c.locked == locked {
		return
	}
	c.locked = locked
	if locked {
		c.setSelected("")
	}
}

// Locked reports what SetLocked last said.
func (c *Canvas) Locked() bool { return c.locked }

var _ core.Widget = (*Canvas)(nil)
