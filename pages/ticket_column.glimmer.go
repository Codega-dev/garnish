// Edit this file visually:
//
//	GARNISH_OPEN=pages/ticket_column.glimmer.go go run ./cmd/garnish
package pages

import (
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (ticketColumn *TicketColumn) Build() {
	ticketColumn.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	Container1 := inputs.NewContainer("Container1")
	Container1.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	Container1.OverflowY = inputs.OverflowAuto
	Container1.SetStretch(1, 1)
	ticket_detail_empty := inputs.NewLabel("ticket-detail-empty", "Select a ticket to see its details, runs and comments here.")
	ticket_detail_empty.Typography = theme.UITextStyleCaption
	ticket_detail_empty.Wrap = true
	Container1.AddChild(ticket_detail_empty)
	ticket_detail_header := inputs.NewContainer("ticket-detail-header")
	ticket_detail_header.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_detail_header.SetVisible(false)
	ticket_detail_state := inputs.NewLabel("ticket-detail-state", "")
	ticket_detail_header.AddChild(ticket_detail_state)
	ticket_detail_waiting := inputs.NewLabel("ticket-detail-waiting", "")
	ticket_detail_waiting.SetVisible(false)
	ticket_detail_waiting.Wrap = true
	ticket_detail_header.AddChild(ticket_detail_waiting)
	Container1.AddChild(ticket_detail_header)
	ticket_detail_body := inputs.NewContainer("ticket-detail-body")
	ticket_detail_body.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_detail_body.SetVisible(false)
	ticket_detail_body.SetStretch(1, 0)
	ticket_runs := cards.NewTicketRunsPanel("ticket-runs")
	ticket_detail_body.AddChild(ticket_runs)
	ticket_kind_view := inputs.NewContainer("ticket-kind-view")
	catalog.ApplyVariant(ticket_kind_view, "Container", "Plain")
	ticket_kind_view.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_kind_view.SetStretch(1, 0)
	ticket_details := cards.NewTicketDetails()
	ticket_kind_view.AddChild(ticket_details)
	ticket_detail_body.AddChild(ticket_kind_view)
	Container1.AddChild(ticket_detail_body)
	ticket_thread := inputs.NewContainer("ticket-thread")
	ticket_thread.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_thread.SetVisible(false)
	ticket_thread.SetStretch(1, 0)
	ticket_thread_title := inputs.NewLabel("ticket-thread-title", "Comments")
	ticket_thread_title.Typography = theme.UITextStyleSubtitle
	ticket_thread.AddChild(ticket_thread_title)
	ticket_discussion := cards.NewTicketDiscussion("ticket-discussion")
	ticket_thread.AddChild(ticket_discussion)
	Container1.AddChild(ticket_thread)
	ticketColumn.AddChild(Container1)
}
