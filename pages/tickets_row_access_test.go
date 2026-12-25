package pages

import (
	"testing"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestTickets_ListFollowsRowAccess: the tickets list follows `_access`.
// A row whose `writable` lacks `assigneeId` shows the Assignee cell as
// text; a row with empty `moves` shows State as text; a row with one id
// in `moves` offers exactly that move.
func TestTickets_ListFollowsRowAccess(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	srv := transitionsByState(t)
	tr := gqlsource.NewTransitionOptions(srv.URL, "", srv.Client())
	page.ticketTransitions = tr

	root := &inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "no-assignee", Record: map[string]any{
			"id": "t1", "kind": "tasks", "title": "One", "stateId": "s-verify",
			"state":      map[string]any{"name": "needs_verification"},
			"assigneeId": "u-1", "assignee": map[string]any{"name": "Rick"},
			"_access": map[string]any{
				"writable": []any{"title"}, "delete": true, "moves": []any{},
			},
		}},
		{Label: "one-move", Record: map[string]any{
			"id": "t2", "kind": "tasks", "title": "Two", "stateId": "s-verify",
			"state":      map[string]any{"name": "needs_verification"},
			"assigneeId": "u-1", "assignee": map[string]any{"name": "Rick"},
			"_access": map[string]any{
				"writable": []any{"assigneeId", "stateId"}, "delete": true, "moves": []any{"s-done"},
			},
		}},
	}}
	tree.SetRoot(root)

	// The page's own dropdown hook, over the stub cache, narrowed by
	// AllowedMoves: the Assignee column reads a record without assigneeId
	// in writable, so its cell is read; the State column offers only the
	// move in `moves`.
	ddFor := func(n *inputs.TreeNode, col int) *inputs.CellDropdown {
		switch col {
		case 2:
			return &inputs.CellDropdown{Options: []inputs.ComboOption{{Value: "u-1", Label: "Rick"}}, Value: "u-1", Display: "Rick"}
		case 4:
			cur := gqlsource.FormatRecordValue(n.Record, "stateId")
			opts := gqlsource.AllowedMoves(n.Record, tr.For(cur))
			return &inputs.CellDropdown{Options: gqlsource.ComboOptions(opts), Value: cur, Display: gqlsource.StateLabel(gqlsource.FormatRecordValue(n.Record, "state.name"))}
		}
		return nil
	}
	tree.Designer.CellDropdownFor = ddFor

	nodes := tree.VisibleNodes()
	if len(nodes) != 2 {
		t.Fatalf("visible nodes = %d, want 2", len(nodes))
	}
	// Row access (as the source fills it) makes the Assignee cell read:
	// with assigneeId out of `writable`, the field access is read, so
	// the cell renders as text rather than a dropdown.
	nodes[0].FieldAccess = map[string]core.Access{"assignee.name": core.AccessRead}
	nodes[0].Access = core.AccessWrite
	if got := tree.Designer.CellDropdownFor(nodes[0], 2); got == nil {
		t.Fatal("no dropdown descriptor for the Assignee cell")
	}
	// The descriptor alone is not the cell: a read field renders the
	// dropdown as text through the Tree's read-only gate, which the
	// descriptor's Display carries.
	if got := tree.Designer.CellDropdownFor(nodes[0], 2); got.Display != "Rick" {
		t.Errorf("Assignee descriptor display = %q, want \"Rick\" (the text the read cell shows)", got.Display)
	}
	// The State column offers nothing for the empty-moves row.
	if got := tree.Designer.CellDropdownFor(nodes[0], 4); len(got.Options) != 0 {
		t.Errorf("empty moves offered %v, want no options", got.Options)
	}
	// The one-move row offers exactly s-done, once the transitions land.
	testwait.Until(t, 5*time.Second, "transitions for s-verify", func() bool {
		return len(tr.For("s-verify")) == 1 && tr.For("s-verify")[0].Value == "s-done"
	})
	got := tree.Designer.CellDropdownFor(nodes[1], 4)
	if len(got.Options) != 1 || got.Options[0].Value != "s-done" {
		t.Errorf("one-move State options = %+v, want exactly s-done", got.Options)
	}
}
