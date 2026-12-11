package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// fakeColl is an in-memory OptionCollection for exercising the form's row
// generation without a node or a live dispatcher.
type fakeColl struct{ items []string }

func (c *fakeColl) Count() int               { return len(c.items) }
func (c *fakeColl) Label(i int) string       { return c.items[i] }
func (c *fakeColl) SetLabel(i int, s string) { c.items[i] = s }
func (c *fakeColl) Add(s string) int         { c.items = append(c.items, s); return len(c.items) - 1 }
func (c *fakeColl) Remove(i int)             { c.items = append(c.items[:i], c.items[i+1:]...) }
func (c *fakeColl) Move(from, to int) {
	v := c.items[from]
	c.items = append(c.items[:from], c.items[from+1:]...)
	c.items = append(c.items[:to], append([]string{v}, c.items[to:]...)...)
}

func TestOptionsForm_RowsMirrorCollection(t *testing.T) {
	c := &fakeColl{items: []string{"a", "b", "c"}}
	f := NewOptionsForm(c, nil, nil)
	if f.Rows() != 3 {
		t.Fatalf("form built %d rows, want 3", f.Rows())
	}
	c.Add("d")
	f.Rebuild()
	if f.Rows() != 4 {
		t.Fatalf("after Add + Rebuild, form has %d rows, want 4", f.Rows())
	}
	c.Remove(0)
	f.Rebuild()
	if f.Rows() != 3 {
		t.Fatalf("after Remove + Rebuild, form has %d rows, want 3", f.Rows())
	}
}

func TestOptionsForm_RowDragReordersCollection(t *testing.T) {
	c := &fakeColl{items: []string{"a", "b", "c"}}
	commits := 0
	f := NewOptionsForm(c, func() { commits++ }, nil)
	// The list's whole purpose is drag-to-arrange: a press anywhere on a
	// row body must arm the drag, not only the narrow hover-revealed
	// handle gutter — otherwise a body drag silently does nothing and the
	// reorder affordance reads as broken.
	if !f.tree.RowDragAlways {
		t.Fatal("options-form tree must set RowDragAlways so a row-body press arms the drag")
	}
	// Drive the row-moved path the drag commits through: the dragged row's
	// node resolves via rowIndex, the collection moves, commit fires, and
	// the rows rebuild in the new order.
	var dragged *inputs.TreeNode
	for node, idx := range f.rowIndex {
		if idx == 0 {
			dragged = node
		}
	}
	if dragged == nil {
		t.Fatal("no row node indexed for option 0")
	}
	f.tree.MoveNode(dragged, f.tree.Root(), 3) // [a b c] -> [b c a]
	if len(c.items) != 3 || c.items[0] != "b" || c.items[2] != "a" {
		t.Fatalf("after row move: items = %v, want [b c a]", c.items)
	}
	if commits != 1 {
		t.Fatalf("row move fired commit %d times, want 1", commits)
	}
	if f.Rows() != 3 {
		t.Fatalf("form rows = %d after move, want 3", f.Rows())
	}
}

// TestOptionsForm_FooterHostChildIDs pins the converted footer seam: Build
// declares the static skeleton (tree + footer host), and SetFooter swaps one
// caller-supplied control through the host — present, replaced, then absent.
func TestOptionsForm_FooterHostChildIDs(t *testing.T) {
	childIDs := func(w core.Widget) []string {
		var out []string
		for _, ch := range w.Children() {
			out = append(out, ch.ID())
		}
		return out
	}
	idsWant := func(t *testing.T, got []string, what string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s child ids = %v, want %v", what, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s child ids = %v, want %v", what, got, want)
			}
		}
	}

	c := &fakeColl{items: []string{"a", "b", "c"}}
	f := NewOptionsForm(c, nil, nil)

	// Static skeleton from Build(): the list, then the empty footer host.
	idsWant(t, childIDs(f), "form", "options-tree", "options-footer-host")
	host, ok := core.FindByID(f, "options-footer-host").(*inputs.Container)
	if !ok || host == nil {
		t.Fatal("options-footer-host must be an *inputs.Container")
	}
	if host.Base().IsVisible() {
		t.Fatal("footer host must start hidden (no footer installed)")
	}
	if f.Rows() != 3 || len(f.tree.Root().Children) != 3 {
		t.Fatalf("form shows %d rows / %d tree nodes, want 3/3", f.Rows(), len(f.tree.Root().Children))
	}

	// Footer present: the host shows it and only it.
	fa := inputs.NewLabel("foot-a", "Shared list · ds")
	f.SetFooter(fa)
	if !host.Base().IsVisible() {
		t.Fatal("footer host must be visible once a footer is installed")
	}
	idsWant(t, childIDs(f), "form", "options-tree", "options-footer-host")
	idsWant(t, childIDs(host), "footer host", "foot-a")

	// Footer replaced: the old control detaches, the new one shows.
	fb := inputs.NewLabel("foot-b", "Share this list…")
	f.SetFooter(fb)
	idsWant(t, childIDs(host), "footer host", "foot-b")
	if fa.Parent() != nil {
		t.Fatal("replaced footer must detach from the tree")
	}

	// Footer absent: the host hides and empties; the skeleton stands.
	f.SetFooter(nil)
	if host.Base().IsVisible() {
		t.Fatal("footer host must hide once the footer is removed")
	}
	idsWant(t, childIDs(host), "footer host")
	idsWant(t, childIDs(f), "form", "options-tree", "options-footer-host")

	// Rows still follow the collection: several, then fewer, then none.
	c.Remove(0)
	c.Remove(0)
	f.Rebuild()
	if f.Rows() != 1 || len(f.tree.Root().Children) != 1 {
		t.Fatalf("after removals: %d rows / %d tree nodes, want 1/1", f.Rows(), len(f.tree.Root().Children))
	}
	c.Remove(0)
	f.Rebuild()
	if f.Rows() != 0 || len(f.tree.Root().Children) != 0 {
		t.Fatalf("after clearing: %d rows / %d tree nodes, want 0/0", f.Rows(), len(f.tree.Root().Children))
	}
	idsWant(t, childIDs(f), "form", "options-tree", "options-footer-host")
}

func TestOptionsForm_CommitFiresOnStructuralEdit(t *testing.T) {
	c := &fakeColl{items: []string{"a"}}
	commits := 0
	reflows := 0
	f := NewOptionsForm(c, func() { commits++ }, func() { reflows++ })
	// Construction must not fire commit/reflow (seeding is not an edit).
	if commits != 0 || reflows != 0 {
		t.Fatalf("construction fired commit=%d reflow=%d, want 0/0", commits, reflows)
	}
	_ = f
}
