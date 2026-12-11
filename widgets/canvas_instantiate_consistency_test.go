package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// liveChildIDs returns the node IDs of parentID's children in the live widget
// tree, in order — what the user sees and what a re-layout uses.
func liveChildIDs(c *Canvas, parentID string) []string {
	cn := c.FindCanvasNode(parentID)
	if cn == nil {
		return nil
	}
	var out []string
	for _, ch := range cn.Widget.Base().Children() {
		if childCN, ok := ch.(*CanvasNode); ok {
			out = append(out, childCN.NodeID)
		}
	}
	return out
}

// docChildIDs returns parentID's child node IDs in document order — what gets
// saved.
func docChildIDs(c *Canvas, parentID string) []string {
	n := c.doc.FindByID(parentID)
	if n == nil {
		return nil
	}
	out := make([]string, len(n.Children))
	for i := range n.Children {
		out[i] = n.Children[i].ID
	}
	return out
}

// TestInstantiate_LiveMatchesDoc guards that a drop's live insertion order
// matches the document's — if they diverge, the canvas looks right in-session
// but the saved file (read from the doc) reorders on reload.
func TestInstantiate_LiveMatchesDoc(t *testing.T) {
	// Container insert-at-index and Drawer append-into-Base both expose their
	// children via Base().Children(), so live order is observable. (Accordion
	// keeps children in internal slots, not comparable this way.)
	containers := []string{"Container", "Drawer"}
	for _, parentType := range containers {
		t.Run(parentType, func(t *testing.T) {
			c := newTestCanvas(t)
			c.Base().SetLayout(layout.NewVerticalLayout(0))
			c.doc.Root.Children = []models.NodeJSON{{
				Type:  parentType,
				ID:    "box",
				Props: map[string]interface{}{"layout": "Vertical"},
				Children: []models.NodeJSON{
					{Type: "Button", ID: "a"},
					{Type: "Button", ID: "b"},
				},
			}}
			c.Reset(c.doc)
			c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})

			// Insert between a and b (index 1).
			if cn := c.Instantiate("TextInput", nil, "box", 1); cn == nil {
				t.Fatal("Instantiate returned nil")
			}

			doc := docChildIDs(c, "box")
			live := liveChildIDs(c, "box")
			if len(doc) != 3 {
				t.Fatalf("doc children = %v, want 3", doc)
			}
			// The doc says [a, new, b]. The live tree must agree, or the saved
			// order won't match what was on screen.
			if !equalIDs(doc, live) {
				t.Errorf("%s: live order %v != doc order %v — divergence corrupts the save", parentType, live, doc)
			}
		})
	}
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var _ = core.Widget(nil)
