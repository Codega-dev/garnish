package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

func newTestCanvas(t *testing.T) *Canvas {
	t.Helper()
	return NewCanvas(catalog.New(), models.New(), func(string) {}, func() {})
}

func underlyingTreeForTest(w interface{}) *inputs.Tree {
	if t, ok := w.(*inputs.Tree); ok {
		return t
	}
	return nil
}

// clickNode drives a full left click on the canvas node id: the press arms the
// selection, the release commits it. Selection is a press/release pairing (a
// press that becomes a drag must not advance the ancestor walk), so a test that
// means "the user clicked this" has to play both halves — calling setSelected
// directly exercises the programmatic path instead.
func clickNode(c *Canvas, id string) {
	c.armClickSelection(id)
	c.commitClickSelection()
}
