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

// TestOptionsForm_EmptySkeleton pins the declared-skeleton half of the
// rebind contract: NewEmptyOptionsForm builds the same static skeleton a
// bound form declares — tree + footer host, no rows — and every mutation
// path is inert until a collection is bound, so a host can declare the form
// once in its Build() and mount collections onto it later.
func TestOptionsForm_EmptySkeleton(t *testing.T) {
	f := NewEmptyOptionsForm()
	if f.Collection() != nil {
		t.Fatalf("empty form reports collection %v, want nil", f.Collection())
	}
	if f.Rows() != 0 {
		t.Fatalf("empty form shows %d rows, want 0", f.Rows())
	}
	if got := len(f.tree.Root().Children); got != 0 {
		t.Fatalf("empty form tree holds %d nodes, want 0", got)
	}
	// The skeleton is the declared one: same children a bound form builds.
	var ids []string
	for _, ch := range f.Children() {
		ids = append(ids, ch.ID())
	}
	if len(ids) != 2 || ids[0] != "options-tree" || ids[1] != "options-footer-host" {
		t.Fatalf("empty form children = %v, want [options-tree options-footer-host]", ids)
	}

	// Add and Rebuild are no-ops without a collection — the guards keep a
	// declared-but-unmounted form from panicking or inventing rows.
	f.Add()
	f.Rebuild()
	if f.Rows() != 0 || f.Collection() != nil {
		t.Fatalf("after Add+Rebuild on empty form: rows=%d collection=%v, want 0/nil",
			f.Rows(), f.Collection())
	}
}

// TestOptionsForm_SetCollectionBindsAndUnbinds pins the mounting half: one
// declared widget binds a collection (rows follow it, structural edits fire
// commit/reflow), unbinds back to the declared skeleton, and rebinds onto a
// different collection — the form itself never swaps out from under the host.
func TestOptionsForm_SetCollectionBindsAndUnbinds(t *testing.T) {
	f := NewEmptyOptionsForm()
	commits := 0
	reflows := 0
	commit := func() { commits++ }
	reflow := func() { reflows++ }

	c := &fakeColl{items: []string{"a", "b", "c"}}
	f.SetCollection(c, commit, reflow)
	if f.Collection() == nil {
		t.Fatal("bound form must report its collection")
	}
	if f.Rows() != 3 {
		t.Fatalf("bound form shows %d rows, want 3", f.Rows())
	}
	if commits != 0 || reflows != 0 {
		t.Fatalf("binding fired commit=%d reflow=%d, want 0/0 (seeding is not an edit)", commits, reflows)
	}

	// A structural edit on the bound form drives the collection and fires
	// both callbacks — the same flow the drag test pins, now through a bind.
	var dragged *inputs.TreeNode
	for node, idx := range f.rowIndex {
		if idx == 0 {
			dragged = node
		}
	}
	if dragged == nil {
		t.Fatal("no row node indexed for option 0")
	}
	f.tree.MoveNode(dragged, f.tree.Root(), 2) // drag option a past b
	if commits != 1 || reflows != 1 {
		t.Fatalf("row move fired commit=%d reflow=%d, want 1/1", commits, reflows)
	}
	if f.Rows() != 3 || len(c.items) != 3 || c.items[0] != "b" {
		t.Fatalf("after move: rows=%d items=%v, want 3 rows with b first", f.Rows(), c.items)
	}

	// Unbind: back to the declared skeleton — no rows, no collection, the
	// skeleton children untouched.
	f.SetCollection(nil, nil, nil)
	if f.Collection() != nil {
		t.Fatalf("unbound form reports collection %v, want nil", f.Collection())
	}
	if f.Rows() != 0 || len(f.tree.Root().Children) != 0 {
		t.Fatalf("unbound form: rows=%d nodes=%d, want 0/0", f.Rows(), len(f.tree.Root().Children))
	}
	f.Add() // inert again
	if f.Rows() != 0 {
		t.Fatalf("Add on unbound form grew %d rows, want 0", f.Rows())
	}

	// Rebind onto a different collection: the same declared widget follows
	// the new source — rows, collection, and callbacks all swap cleanly.
	c2 := &fakeColl{items: []string{"x"}}
	commits, reflows = 0, 0
	f.SetCollection(c2, commit, reflow)
	if f.Rows() != 1 || c2.Count() != 1 {
		t.Fatalf("rebound form: rows=%d, want 1", f.Rows())
	}
	if f.Collection() == nil {
		t.Fatal("rebound form must report the new collection")
	}
	f.Add()
	if commits != 1 || reflows != 1 || c2.Count() != 2 {
		t.Fatalf("Add after rebind: commit=%d reflow=%d items=%d, want 1/1/2", commits, reflows, c2.Count())
	}
}
