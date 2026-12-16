package cards

import (
	"testing"

	"example.com/garnish/app/chattickets"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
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
	// Every column other than the title link (column 1) is inert: its
	// RowAction publishes nothing.
	for _, col := range []int{0, 2, 3} {
		s.list.FireRowAction(col, rows[1])
	}
	if len(opened) != 0 {
		t.Fatalf("a non-link cell opened %v", opened)
	}
	s.list.FireRowAction(1, rows[1].Children[0])
	if len(opened) != 1 || opened[0] != "s1/tasks" {
		t.Fatalf("opened = %v, want the nested step's ticket", opened)
	}
}

func TestChatTickets_RowsFollowTheSet(t *testing.T) {
	withTheme(t)
	s := NewChatTickets("ct-follow")
	var templateErrs []string
	s.list.SubscribeTemplateError(func(msg string) { templateErrs = append(templateErrs, msg) })
	s.SetTickets(stripSet())
	// Lay the strip out expanded at 400x200 so the title cells build; no
	// template error proves the Link template's Text mapping resolves.
	s.Section().SetExpanded(true)
	s.Layout(render.Rect{W: 400, H: 200})
	if len(templateErrs) != 0 {
		t.Fatalf("template errors = %v, want none", templateErrs)
	}

	rows := stripRows(t, s)
	if len(rows) != 2 || rows[0].Label != "board-tabs" || rows[1].Label != "chat composer" {
		t.Fatalf("rows = %+v, want board-tabs and chat composer at top level", rows)
	}
	if got := s.list.CellRawValue(rows[0], 0); got != "done" {
		t.Errorf("CellRawValue(rows[0], 0) = %v, want %q", got, "done")
	}
	if got := s.list.CellRawValue(rows[1], 2); got != "Epic 401" {
		t.Errorf("CellRawValue(rows[1], 2) = %v, want %q", got, "Epic 401")
	}

	s.SetTickets(chattickets.Set{Roots: []chattickets.Ticket{
		{ID: "task", Kind: "tasks", Title: "board-tabs", State: "done", Category: chattickets.CategoryDone},
	}})
	if rows := stripRows(t, s); len(rows) != 1 || rows[0].Label != "board-tabs" {
		t.Fatalf("rows after a task-only set = %+v, want just the task", rows)
	}

	s.SetTickets(chattickets.Set{})
	if rows := stripRows(t, s); len(rows) != 0 {
		t.Fatalf("rows after an empty set = %+v, want none", rows)
	}
	if s.IsVisible() {
		t.Fatal("strip emptied is still visible, want hidden")
	}
}

func TestTicketKindLabel_EpicNumbered(t *testing.T) {
	if got := ticketKindLabel(chattickets.Ticket{Kind: "devplans", PlanNumber: 117}); got != "Epic 117" {
		t.Fatalf("ticketKindLabel = %q, want %q", got, "Epic 117")
	}
}
