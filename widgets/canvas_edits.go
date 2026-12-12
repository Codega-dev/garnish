package widgets

import (
	"fmt"

	"example.com/garnish/app/canvasedit"
	"github.com/ricochet2200/glimmer/render"
)

func (c *Canvas) NodeAt(pos render.Point) (nodeID string, ok bool) {
	for i := len(c.nodes) - 1; i >= 0; i-- {
		if !c.hittableForDrop(c.nodes[i], pos) {
			continue
		}
		id := c.nearestSelectable(c.nodes[i].NodeID)
		if id == "" {
			continue
		}
		if id == c.doc.Root.ID && !c.nodes[i].Bounds().ContainsPoint(pos) {
			continue
		}
		return id, true
	}
	return "", false
}

func (c *Canvas) ApplyEdits(edits []canvasedit.Edit, label string) (canvasedit.Applied, error) {
	if len(edits) == 0 {
		return canvasedit.Applied{}, fmt.Errorf("edit list is empty")
	}
	if err := canvasedit.Check(c.registry, c.doc, edits); err != nil {
		return canvasedit.Applied{}, err
	}
	pre := c.doc.Clone()
	applied, err := canvasedit.Apply(c.registry, c.doc, edits, canvasedit.ApplyOptions{
		IsDropTarget: c.isDropTarget,
		NextID:       c.nextID,
	})
	if err != nil {
		c.doc = pre
		return applied, err
	}
	c.Reset(c.doc)
	for i := len(applied.Nodes) - 1; i >= 0; i-- {
		if c.doc.FindByID(applied.Nodes[i]) != nil {
			c.setSelected(applied.Nodes[i])
			break
		}
	}
	c.RecordSnapshot(pre, label)
	c.FireMutate()
	return applied, nil
}
