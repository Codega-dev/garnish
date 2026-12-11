package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Type column shows a user-facing kind label while the row Record keeps
// the raw storage slug routing keys off: a template ticket reads "Ticket",
// never "templatetickets"; typed Task/Dev/Chat rows read "Task"/"Dev"/"Chat".
func TestTickets_TypeColumnShowsKindLabels(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "t", Record: map[string]any{"id": "t-1", "kind": "templatetickets", "title": "T1"}},
		{Label: "b", Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}},
		{Label: "r", Record: map[string]any{"id": "r-1", "kind": "requirements", "title": "R1"}},
		{Label: "k", Record: map[string]any{"id": "k-1", "kind": "tasks", "title": "K1"}},
		{Label: "d", Record: map[string]any{"id": "d-1", "kind": "devs", "title": "D1"}},
		{Label: "c", Record: map[string]any{"id": "c-1", "kind": "chats", "title": "C1"}},
	}})
	page.relabelKindCells()

	want := map[string]string{
		"t-1": "Ticket", "b-1": "Bug", "r-1": "Requirement",
		"k-1": "Task", "d-1": "Dev", "c-1": "Chat",
	}
	for _, n := range tree.Root().Children {
		id, _ := n.Record["id"].(string)
		if len(n.Texts) == 0 || n.Texts[0] != want[id] {
			t.Errorf("row %s Type text = %q, want %q", id, n.Texts, want[id])
		}
		if kind, _ := n.Record["kind"].(string); kind == want[id] {
			t.Errorf("row %s Record kind was rewritten to %q, want the raw slug kept", id, kind)
		}
	}

	// The rendered cell reads the same label off the record.
	cell := tree.Designer.CellFromType(tree.Root().Children[0], 0, "KindLabel")
	lbl, _ := cell.(*inputs.Label)
	if lbl == nil {
		t.Fatal("Type column renders no label cell")
	}
	// The KindLabel cell is the fallback for a kind with no value icon: it
	// shows the word.
	if lbl.Text != "Ticket" {
		t.Errorf("Type cell = %q, want Ticket", lbl.Text)
	}

	// The Type column declares no Editor, so it is read-only and the label
	// text can never be committed back as the kind slug.
	if got := tree.Columns()[kindColumn(tree)].Editor.Kind; got != inputs.EditNone {
		t.Errorf("Type column Editor = %v, want EditNone", got)
	}
}

// The Type filter offers the user's word but filters on the stored kind:
// the query compares "tasks", so an option valued "Task" would match no row
// (the Tickets-page "no tasks" report).
func TestTickets_TypeFilterOptionsKeepStoredKind(t *testing.T) {
	got := kindFilterOptions([]inputs.ComboOption{
		{Value: "tasks", Label: "tasks"},
		{Value: "templatetickets", Label: "templatetickets"},
		{Label: "bugs"},
	})
	want := []inputs.ComboOption{
		{Value: "tasks", Label: "Task"},
		{Value: "templatetickets", Label: "Ticket"},
		{Value: "bugs", Label: "Bug"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d options, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("option %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// The Type column leads the queue with no header word and declares each
// known kind as a value icon: matched on the stored slug, drawn in the
// primary colour, with the word as its hover text. The column keeps its
// title so the filter bar still offers it.
func TestTickets_TypeColumnIsHeaderlessPrimaryIcons(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	col := tree.Columns()[0]
	if col.Title != "Type" || !col.HideTitle {
		t.Fatalf("first column = %q HideTitle=%v, want a headerless Type column", col.Title, col.HideTitle)
	}
	icons := map[string]inputs.ValueIcon{}
	for _, vi := range col.ValueIcons {
		icons[vi.Value] = vi
	}
	for slug, want := range map[string]inputs.ValueIcon{
		"templatetickets": {Icon: "confirmation_number", Label: "Ticket"},
		"bugs":            {Icon: "bug_report", Label: "Bug"},
		"requirements":    {Icon: "fact_check", Label: "Requirement"},
		"tasks":           {Icon: "task", Label: "Task"},
	} {
		vi, ok := icons[slug]
		if !ok || vi.Icon != want.Icon || vi.Label != want.Label {
			t.Errorf("Type icon for %q = %+v, want icon %q label %q", slug, vi, want.Icon, want.Label)
			continue
		}
		if vi.Color.Token != "Primary" {
			t.Errorf("Type icon for %q colour = %+v, want the Primary token", slug, vi.Color)
		}
	}
	found := false
	for _, fc := range tree.FilterableColumns() {
		if fc.Index == 0 && fc.Title == "Type" {
			found = true
		}
	}
	if !found {
		t.Error("the headerless Type column dropped out of the filter bar")
	}
}
