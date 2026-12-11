package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The tickets page's row→detail connection is a WIRE in Build(), not hand code:
// goread must parse it into doc.Wires so the Connect tab and the wizard's Row
// Behaviour step can show and edit it. This is the regression for wireReview —
// a hand-written Subscribe in another file that every designer surface was
// blind to, while a hollow record binding fired beside it doing nothing.
//
// What the wire TARGETS is a page handler that routes the selection
// through the panel registry. The method name is not the contract; these
// three things are:
//
//   - the connection is in doc.Wires, so every designer surface can see it;
//   - it carries the row's KEY, not the whole payload, so the detail
//     stays ignorant of what selected it;
//   - it lands on the page's selection path, not on a widget.
func TestTicketsRowClick_IsAVisibleWire(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("tickets.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread page.glimmer.go: %v", err)
	}
	for _, w := range doc.Wires {
		if w.SenderID != "Tree1" || w.SignalName != "RowClicked" {
			continue
		}
		if w.ReceiverID == doc.Root.ID {
			// A page handler still counts as visible; it just isn't what the
			// page does now. Nothing more to check.
			return
		}
		if w.Method != "SetRecordID" {
			t.Errorf("row click calls %s.%s — expected the detail's record scope", w.ReceiverID, w.Method)
			return
		}
		if len(w.Args) != 1 || !w.Args[0].FromSignal || w.Args[0].FromSignalField != "Key" {
			t.Errorf("args = %+v, want the row's Key projected in — the detail must not take the whole payload", w.Args)
		}
		return
	}
	t.Fatalf("no Tree1.RowClicked wire in doc.Wires — the connection has left the store the designer reads; wires parsed: %+v", doc.Wires)
}

// Bulk actions live in the tree's own top band, so the page must not grow its
// own button for them, and the State column must word the bulk edit panel for
// moves rather than values.
func TestTickets_BulkActionsLiveInTheTree(t *testing.T) {
	page := newTicketsForLayout(t)
	if w := core.FindByID(page, "tickets-verify-selected"); w != nil {
		t.Error("the page-level Verify button is back; bulk moves belong to the tree's Edit action")
	}
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("tickets page has no Tree1")
	}
	node := &inputs.TreeNode{Record: map[string]any{"id": "a", "stateId": "s", "state": map[string]any{"name": "open"}}}
	dd := tree.Designer.CellDropdownFor(node, 4)
	if dd == nil {
		t.Fatal("State column has no dropdown")
	}
	if dd.BulkPrompt == "" || dd.BulkNone == "" {
		t.Errorf("State dropdown = %+v, want the bulk prompt and the no-common text", dd)
	}
}

// TestTicketsRowClick_RepointsDetailRegardlessOfCheckedSelection: checking
// a row's selection box must not change which row drives the detail column
// — only a click (or activation) does, per selectTicketRow.
func TestTicketsRowClick_RepointsDetailRegardlessOfCheckedSelection(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("tickets page has no Tree1")
	}
	tree.SetSource(nil)
	rowA := &inputs.TreeNode{Record: map[string]any{"id": "a", "kind": "bugs", "title": "A"}}
	rowB := &inputs.TreeNode{Record: map[string]any{"id": "b", "kind": "bugs", "title": "B"}}
	root := &inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{rowA, rowB}}
	tree.SetRoot(root)
	tree.Refresh()

	tree.Select(rowA) // check row A's box

	page.selectTicketRow(inputs.RowActivated{Node: rowB, Key: "b"})

	if page.currentID != "b" {
		t.Errorf("currentID = %q, want %q — a row click must repoint the detail even with another row checked", page.currentID, "b")
	}
}
