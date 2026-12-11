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

	set  chattickets.Set
	open core.Publisher[chattickets.Ticket]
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

// row builds one ticket's list row, its children nested beneath it.
func (s *ChatTickets) row(t chattickets.Ticket) *inputs.TreeNode {
	id := s.ID() + ".row." + t.ID
	glyph := inputs.NewBadge(id + ".state")
	applyTicketGlyph(glyph, t)
	title := inputs.NewLink(id+".title", ticketTitle(t))
	ticket := t
	title.SubscribeClicked(func() { s.open.Publish(ticket) })
	kind := inputs.NewChip(id+".kind", ticketKindLabel(t))
	kind.ChipSize = inputs.ChipSizeSmall
	status := inputs.NewChip(id+".status", ticketStateLabel(t))
	status.ChipSize = inputs.ChipSizeSmall
	status.ChipVariant = inputs.ChipOutlined
	node := &inputs.TreeNode{
		Label:    ticketTitle(t),
		Expanded: true,
		Cells:    []core.Widget{glyph, title, kind, status},
	}
	for _, c := range t.Children {
		node.Children = append(node.Children, s.row(c))
	}
	return node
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

// ticketKindLabel reads "Plan 117" for a numbered plan, else the kind's
// singular title ("Task", "Bug", "Dev"). Empty before load.
func ticketKindLabel(t chattickets.Ticket) string {
	if t.PlanNumber > 0 {
		return "Plan " + strconv.Itoa(t.PlanNumber)
	}
	if t.Kind == "" {
		return ""
	}
	return tickets.KindLabel(t.Kind)
}

// ticketStateLabel is the workflow state name; empty before load.
func ticketStateLabel(t chattickets.Ticket) string { return t.State }

// applyTicketGlyph sets the state glyph by category. The shape changes with
// the colour, so the state reads without colour: a check for done, the sync
// arrows while in progress, a dot while open, a dash once dropped. Nothing
// animates, so an idle window stays idle.
func applyTicketGlyph(b *inputs.Badge, t chattickets.Ticket) {
	b.Variant = inputs.BadgeDot
	switch t.Category {
	case chattickets.CategoryDone:
		b.Icon = theme.IconCheckCircle
		b.Fill = theme.TokenColor(theme.ColorSuccess)
	case chattickets.CategoryInProgress:
		b.Icon = theme.IconSync
		b.Fill = theme.TokenColor(theme.ColorInfo)
	case chattickets.CategoryDropped:
		b.Icon = theme.IconRemove
		b.Fill = theme.TokenColor(theme.ColorOnSurfaceVariant)
	default: // open, or not loaded yet
		b.Icon = ""
		b.Fill = theme.TokenColor(theme.ColorOutline)
	}
	b.Repaint()
}
