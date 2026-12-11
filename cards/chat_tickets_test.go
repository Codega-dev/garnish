package cards

import (
	"testing"

	"example.com/garnish/app/chattickets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// stripSet is a plan with two steps (one done) beside a done task: four
// tickets, two done.
func stripSet() chattickets.Set {
	return chattickets.Set{Roots: []chattickets.Ticket{
		{ID: "task", Kind: "tasks", Title: "board-tabs", State: "done", Category: chattickets.CategoryDone},
		{ID: "plan", Kind: "tasks", Title: "chat composer", State: "running", Category: chattickets.CategoryInProgress, PlanNumber: 401,
			Children: []chattickets.Ticket{
				{ID: "s1", Kind: "tasks", Title: "step one", State: "done", Category: chattickets.CategoryDone},
				{ID: "s2", Kind: "tasks", Title: "step two", State: "open", Category: chattickets.CategoryOpen},
			}},
	}}
}

// stripRows is the strip's top-level rows.
func stripRows(t *testing.T, s *ChatTickets) []*inputs.TreeNode {
	t.Helper()
	root := s.list.Root()
	if root == nil {
		t.Fatal("strip tree has no root")
	}
	return root.Children
}

// rowLink is the title link cell of a row.
func rowLink(t *testing.T, n *inputs.TreeNode) *inputs.Link {
	t.Helper()
	for _, c := range n.Cells {
		if l, ok := c.(*inputs.Link); ok {
			return l
		}
	}
	t.Fatalf("row %q has no title link", n.Label)
	return nil
}

func TestChatTickets_HiddenWhileEmpty(t *testing.T) {
	withTheme(t)
	s := NewChatTickets("ct-empty")
	if s.IsVisible() {
		t.Fatal("a new strip is visible, want hidden until it holds a ticket")
	}
	s.SetTickets(stripSet())
	if !s.IsVisible() {
		t.Fatal("strip with tickets is hidden")
	}
	s.SetTickets(chattickets.Set{})
	if s.IsVisible() {
		t.Fatal("strip emptied again is still visible")
	}
}

func TestChatTickets_TitleCountsAndCollapsed(t *testing.T) {
	withTheme(t)
	s := NewChatTickets("ct-title")
	s.SetTickets(stripSet())
	if got := s.Section().Title; got != "Tickets · 4 · 2 done" {
		t.Errorf("title = %q, want every ticket and the done ones counted", got)
	}
	if s.Section().Expanded {
		t.Error("strip starts expanded, want collapsed to its one-line title")
	}
}

func TestChatTickets_RowsNestChildren(t *testing.T) {
	withTheme(t)
	s := NewChatTickets("ct-rows")
	s.SetTickets(stripSet())
	rows := stripRows(t, s)
	if len(rows) != 2 || rows[0].Label != "board-tabs" || rows[1].Label != "chat composer" {
		t.Fatalf("rows = %d, want one per root in order", len(rows))
	}
	if len(rows[0].Children) != 0 || len(rows[1].Children) != 2 ||
		rows[1].Children[0].Label != "step one" || rows[1].Children[1].Label != "step two" {
		t.Fatalf("plan row children = %+v, want its two steps nested", rows[1].Children)
	}
	if s.list.Selection != inputs.SelectionNone {
		t.Error("rows select, want only the title link to act")
	}
}

func TestChatTickets_OnlyTitleLinkOpens(t *testing.T) {
	withTheme(t)
	s := NewChatTickets("ct-open")
	s.SetTickets(stripSet())
	var opened []string
	s.SubscribeOpenRequested(func(tk chattickets.Ticket) { opened = append(opened, tk.ID+"/"+tk.Kind) })

	rows := stripRows(t, s)
	// Every other cell of a row is inert: clicking it publishes nothing.
	for _, c := range rows[1].Cells {
		if _, ok := c.(*inputs.Link); ok {
			continue
		}
		if b, ok := c.(interface{ Base() *core.BaseWidget }); ok && b.Base().OnClick != nil {
			b.Base().OnClick(&core.MouseEvent{})
		}
	}
	if len(opened) != 0 {
		t.Fatalf("a non-link cell opened %v", opened)
	}
	rowLink(t, rows[1].Children[0]).OnClick(&core.MouseEvent{})
	if len(opened) != 1 || opened[0] != "s1/tasks" {
		t.Fatalf("opened = %v, want the nested step's ticket", opened)
	}
}
