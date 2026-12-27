package widgets

import (
	"testing"

	"github.com/ricochet2200/glimmer/layout"
)

// TestDroppedStepperStartsWithThreeSteps drops a Stepper on a Canvas and
// finds three child nodes of type Container under it.
func TestDroppedStepperStartsWithThreeSteps(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	cn := c.Instantiate("Stepper", c.registry.DefaultProps("Stepper"), c.doc.Root.ID, -1)
	if cn == nil {
		t.Fatal("Instantiate Stepper returned nil")
	}
	node := c.doc.FindByID(cn.NodeID)
	if node == nil {
		t.Fatal("dropped Stepper not in document")
	}
	if len(node.Children) != 3 {
		t.Fatalf("dropped Stepper has %d child nodes, want 3", len(node.Children))
	}
	for i, child := range node.Children {
		if child.Type != "Container" {
			t.Errorf("step %d type = %q, want Container", i, child.Type)
		}
	}
}
