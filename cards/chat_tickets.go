package cards

import (
	"fmt"
	"strconv"

	"example.com/garnish/app/chattickets"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// ChatTickets is the list of tickets a chat created, docked in the chat's
// drawer (glimmer Chat's composer accessory, above the composer box) by
// TicketChatPanel, which feeds it from the transcript: the ids on every
// row's Meta["filed"], loaded with their children by chattickets.Load. Its
// header reads "Tickets · 8 · 3 done" and counts every ticket, plan steps
// included; it starts collapsed so the drawer costs one line, and expands
// to a list where each row is a state glyph, the title as a link, a kind
// chip and the state. Plan steps nest under their plan. Only a title link
// opens a ticket: rows do not select, so a click beside the link does
// nothing. The root is Plain — the drawer is the surface it sits on.
//
// **invariant:** the strip is visible exactly when its last SetTickets held
// at least one ticket — a chat that filed nothing shows no strip at all.
type ChatTickets struct {
	*inputs.Container

	section *inputs.Accordion
	list    *inputs.Tree

	set    chattickets.Set
	open   core.Publisher[chattickets.Ticket]
	byNode map[*inputs.TreeNode]chattickets.Ticket
}

// chatTicketGlyphColumnMult sizes the state-glyph column in Space units.
const chatTicketGlyphColumnMult = 6

// NewChatTickets builds an empty, hidden strip.
func NewChatTickets(id string) *ChatTickets {
	s := &ChatTickets{Container: inputs.NewContainer(id)}
	s.SetSelf(s)
	s.Build()
	s.section, _ = core.FindByID(s, id+".section").(*inputs.Accordion)
	s.list, _ = core.FindByID(s, id+".list").(*inputs.Tree)
	// Behaviour the designer file cannot carry: a one-line header, rows
	// that never select (only the title link acts), and the glyph column
	// sized to the glyph.
	s.section.SetCompact(true)
	s.list.Selection = inputs.SelectionNone
	// Column 1 is the title link: its CellTemplate publishes a RowAction
	// for that column, and only that column opens the row's ticket.
	s.list.SubscribeRowAction(func(ev inputs.RowActionEvent) {
		if ev.Col != 1 {
			return
		}
		if t, ok := s.byNode[ev.Row.Node]; ok {
			s.open.Publish(t)
		}
	})
	s.SetTickets(chattickets.Set{})
	return s
}

// SubscribeOpenRequested fires when a row's title link is activated, with
// the ticket to open.
func (s *ChatTickets) SubscribeOpenRequested(fn func(chattickets.Ticket)) func() {
	return s.open.Subscribe(fn)
}

// Tickets returns the set the strip shows.
func (s *ChatTickets) Tickets() chattickets.Set { return s.set }

// Section is the strip's accordion — tests and hosts read its title and
// expansion through it.
func (s *ChatTickets) Section() *inputs.Accordion { return s.section }

// SetTickets shows set: the header counts, the rows, and the strip's
// visibility.
func (s *ChatTickets) SetTickets(set chattickets.Set) {
	s.set = set
	s.SetVisible(set.Count() > 0)
	s.section.SetTitle(ChatTicketsTitle(set))
	s.byNode = map[*inputs.TreeNode]chattickets.Ticket{}
	var rows []*inputs.TreeNode
	for _, t := range set.Roots {
		rows = append(rows, s.row(t))
	}
	s.list.SetRoot(&inputs.TreeNode{Expanded: true, Children: rows})
	s.sizeGlyphColumn(set)
	s.Repaint()
}

// sizeGlyphColumn widens the state column to hold the glyph at the deepest
// level: column 0 carries the caret and the per-depth indent, so a fixed
// glyph-sized column would leave a nested row's glyph no room.
func (s *ChatTickets) sizeGlyphColumn(set chattickets.Set) {
	cols := s.list.Columns()
	if len(cols) == 0 {
		return
	}
	deepest := 0
	var walk func(ts []chattickets.Ticket, depth int)
	walk = func(ts []chattickets.Ticket, depth int) {
		for _, t := range ts {
			deepest = max(deepest, depth)
			walk(t.Children, depth+1)
		}
	}
	walk(set.Roots, 0)
	cols[0].Width = s.list.Col0LeadPx(deepest) + theme.Active().Tokens.Space(chatTicketGlyphColumnMult)
	s.list.SetColumns(cols)
}

// ChatTicketsTitle is the strip header: "Tickets · 8 · 3 done".
func ChatTicketsTitle(set chattickets.Set) string {
	return fmt.Sprintf("Tickets · %d · %d done", set.Count(), set.Done())
}

// row builds one ticket's list row, its children nested beneath it. The
// row carries the ticket's fields as a Record; the Tree's declared columns
// (state ValueIcons, title Link template, kind/state chips) render them.
func (s *ChatTickets) row(t chattickets.Ticket) *inputs.TreeNode {
	node := &inputs.TreeNode{
		Label:    ticketTitle(t),
		Expanded: true,
		Record: map[string]any{
			"category": ticketCategory(t),
			"title":    ticketTitle(t),
			"kind":     ticketKindLabel(t),
			"state":    ticketStateLabel(t),
		},
	}
	s.byNode[node] = t
	for _, c := range t.Children {
		node.Children = append(node.Children, s.row(c))
	}
	return node
}

// ticketCategory is the state column's field value: the ticket's category,
// or "open" when empty (not loaded yet reads as open).
func ticketCategory(t chattickets.Ticket) string {
	if t.Category == "" {
		return "open"
	}
	return string(t.Category)
}

// ticketTitle is the link text: the title, or the short id before load.
func ticketTitle(t chattickets.Ticket) string {
	if t.Title != "" {
		return t.Title
	}
	return shortTicketID(t.ID)
}

// shortTicketID is the first eight hex of a uuid, the way tickets are
// quoted in conversation.
func shortTicketID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// ticketKindLabel reads "Epic 117" for a numbered epic, else the kind's
// singular title ("Task", "Bug", "Dev"). Empty before load.
func ticketKindLabel(t chattickets.Ticket) string {
	if t.PlanNumber > 0 {
		return "Epic " + strconv.Itoa(t.PlanNumber)
	}
	if t.Kind == "" {
		return ""
	}
	return tickets.KindLabel(t.Kind)
}

// ticketStateLabel is the workflow state name; empty before load.
func ticketStateLabel(t chattickets.Ticket) string { return t.State }
