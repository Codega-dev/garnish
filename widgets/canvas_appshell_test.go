package widgets

import (
	"testing"

	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

func appShellGroup(sh *inputs.AppShell) *inputs.ButtonGroup {
	for _, ch := range sh.Children() {
		if bg, ok := ch.(*inputs.ButtonGroup); ok {
			return bg
		}
	}
	return nil
}

func TestCanvas_AppShellSeededPageAndChildRouting(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))

	cn := c.Instantiate("AppShell", c.registry.DefaultProps("AppShell"), c.doc.Root.ID, -1)
	if cn == nil {
		t.Fatal("Instantiate AppShell returned nil")
	}
	sh, ok := c.FindCanvasNode(cn.NodeID).Widget.(*inputs.AppShell)
	if !ok {
		t.Fatalf("canvas node widget is %T, want *inputs.AppShell", c.FindCanvasNode(cn.NodeID).Widget)
	}

	// A freshly dropped AppShell has one seeded page Container.
	if sh.PageCount() != 1 {
		t.Fatalf("PageCount = %d, want 1", sh.PageCount())
	}
	page0, ok := sh.PageAt(0).(*CanvasNode)
	if !ok || page0 == nil {
		t.Fatalf("PageAt(0) = %T, want *CanvasNode", sh.PageAt(0))
	}
	node := c.doc.FindByID(cn.NodeID)
	if node == nil || len(node.Children) != 1 {
		t.Fatalf("doc children = %d, want 1", len(node.Children))
	}
	if sh.PageAt(0) != c.FindCanvasNode(node.Children[0].ID) {
		t.Fatalf("PageAt(0) does not match node child")
	}
	bg := appShellGroup(sh)
	if bg == nil {
		t.Fatal("AppShell has no ButtonGroup")
	}
	if got := bg.Button(0).Text; got != nodeops.AppShellPageTitle(0) {
		t.Errorf("page 0 title = %q, want %q", got, nodeops.AppShellPageTitle(0))
	}

	// Add a child node: becomes a new page.
	child1 := c.Instantiate("Container", c.registry.DefaultProps("Container"), cn.NodeID, -1)
	if child1 == nil {
		t.Fatal("Instantiate child1 returned nil")
	}
	sh = c.FindCanvasNode(cn.NodeID).Widget.(*inputs.AppShell)
	if sh.PageCount() != 2 {
		t.Fatalf("after add PageCount = %d, want 2", sh.PageCount())
	}
	node = c.doc.FindByID(cn.NodeID)
	if len(node.Children) != 2 {
		t.Fatalf("after add doc children = %d, want 2", len(node.Children))
	}
	if sh.PageAt(1) != c.FindCanvasNode(child1.NodeID) {
		t.Fatalf("PageAt(1) does not match added child")
	}
	bg = appShellGroup(sh)
	if got := bg.Button(1).Text; got != nodeops.AppShellPageTitle(1) {
		t.Errorf("page 1 title = %q, want %q", got, nodeops.AppShellPageTitle(1))
	}

	// Add another.
	child2 := c.Instantiate("Container", c.registry.DefaultProps("Container"), cn.NodeID, -1)
	if child2 == nil {
		t.Fatal("Instantiate child2 returned nil")
	}
	sh = c.FindCanvasNode(cn.NodeID).Widget.(*inputs.AppShell)
	if sh.PageCount() != 3 {
		t.Fatalf("after second add PageCount = %d, want 3", sh.PageCount())
	}

	// Reorder child nodes in the document and refresh.
	node = c.doc.FindByID(cn.NodeID)
	node.Children[1], node.Children[2] = node.Children[2], node.Children[1]
	c.refreshNodeWidget(cn.NodeID)
	sh = c.FindCanvasNode(cn.NodeID).Widget.(*inputs.AppShell)
	if sh.PageCount() != 3 {
		t.Fatalf("after reorder PageCount = %d, want 3", sh.PageCount())
	}
	node = c.doc.FindByID(cn.NodeID)
	for i := range node.Children {
		if sh.PageAt(i) != c.FindCanvasNode(node.Children[i].ID) {
			t.Errorf("after reorder PageAt(%d) does not match node child %s", i, node.Children[i].ID)
		}
		bg = appShellGroup(sh)
		if got := bg.Button(i).Text; got != nodeops.AppShellPageTitle(i) {
			t.Errorf("after reorder page %d title = %q, want %q", i, got, nodeops.AppShellPageTitle(i))
		}
	}

	// Delete a child node.
	c.Delete(node.Children[1].ID)
	sh = c.FindCanvasNode(cn.NodeID).Widget.(*inputs.AppShell)
	node = c.doc.FindByID(cn.NodeID)
	if sh.PageCount() != len(node.Children) {
		t.Fatalf("after delete PageCount = %d, want %d", sh.PageCount(), len(node.Children))
	}
	for i := range node.Children {
		if sh.PageAt(i) != c.FindCanvasNode(node.Children[i].ID) {
			t.Errorf("after delete PageAt(%d) does not match node child", i)
		}
	}

	// Rebuild from JSON agrees.
	c2 := newTestCanvas(t)
	c2.Base().SetLayout(layout.NewVerticalLayout(0))
	c2.Reset(c.doc.Clone())
	cn2 := c2.FindCanvasNode(cn.NodeID)
	if cn2 == nil {
		t.Fatal("rebuilt canvas missing AppShell")
	}
	sh2 := cn2.Widget.(*inputs.AppShell)
	if sh2.PageCount() != sh.PageCount() {
		t.Fatalf("rebuilt PageCount = %d, want %d", sh2.PageCount(), sh.PageCount())
	}
	node2 := c2.doc.FindByID(cn.NodeID)
	for i := range node2.Children {
		if sh2.PageAt(i) == nil || c2.FindCanvasNode(node2.Children[i].ID) == nil {
			t.Fatalf("rebuilt PageAt(%d) missing", i)
		}
		if sh2.PageAt(i) != c2.FindCanvasNode(node2.Children[i].ID) {
			t.Errorf("rebuilt PageAt(%d) mismatch", i)
		}
		bg2 := appShellGroup(sh2)
		if got := bg2.Button(i).Text; got != nodeops.AppShellPageTitle(i) {
			t.Errorf("rebuilt page %d title = %q, want %q", i, got, nodeops.AppShellPageTitle(i))
		}
	}
	_ = render.Point{}
}
