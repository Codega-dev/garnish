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
	ticket_detail_title := inputs.NewLabel("ticket-detail-title", "")
	ticket_detail_title.SetSelectable(true)
	ticket_detail_title.Typography = theme.UITextStyleTitle
	ticket_detail_title.Wrap = true
	ticket_detail_title.SetStretch(1, 0)
	ticket_detail_header.AddChild(ticket_detail_title)
	ticket_detail_fields := inputs.NewContainer("ticket-detail-fields")
	ticket_detail_fields.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_detail_state_field := inputs.NewContainer("ticket-detail-state-field")
	ticket_detail_state_field.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_detail_state_field.SetStretch(1, 0)
	ticket_detail_state_label := inputs.NewLabel("ticket-detail-state-label", "State")
	ticket_detail_state_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	ticket_detail_state_label.Typography = theme.UITextStyleLabel
	ticket_detail_state_field.AddChild(ticket_detail_state_label)
	ticket_detail_state := inputs.NewComboBox("ticket-detail-state", []string{})
	ticket_detail_state.SetStretch(1, 0)
	ticket_detail_state_field.AddChild(ticket_detail_state)
	ticket_detail_fields.AddChild(ticket_detail_state_field)
	ticket_detail_assignee_field := inputs.NewContainer("ticket-detail-assignee-field")
	ticket_detail_assignee_field.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_detail_assignee_field.SetStretch(1, 0)
	ticket_detail_assignee_label := inputs.NewLabel("ticket-detail-assignee-label", "Assignee")
	ticket_detail_assignee_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	ticket_detail_assignee_label.Typography = theme.UITextStyleLabel
	ticket_detail_assignee_field.AddChild(ticket_detail_assignee_label)
	ticket_detail_assignee := inputs.NewComboBox("ticket-detail-assignee", []string{})
	ticket_detail_assignee.SetStretch(1, 0)
	ticket_detail_assignee_field.AddChild(ticket_detail_assignee)
	ticket_detail_fields.AddChild(ticket_detail_assignee_field)
	ticket_detail_owner_field := inputs.NewContainer("ticket-detail-owner-field")
	ticket_detail_owner_field.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_detail_owner_field.SetStretch(1, 0)
	ticket_detail_owner_label := inputs.NewLabel("ticket-detail-owner-label", "Owner")
	ticket_detail_owner_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	ticket_detail_owner_label.Typography = theme.UITextStyleLabel
	ticket_detail_owner_field.AddChild(ticket_detail_owner_label)
	ticket_detail_owner := inputs.NewComboBox("ticket-detail-owner", []string{})
	ticket_detail_owner.SetStretch(1, 0)
	ticket_detail_owner_field.AddChild(ticket_detail_owner)
	ticket_detail_fields.AddChild(ticket_detail_owner_field)
	ticket_detail_header.AddChild(ticket_detail_fields)
	ticket_detail_description := inputs.NewLabel("ticket-detail-description", "")
	ticket_detail_description.SetVisible(false)
	ticket_detail_description.Typography = theme.UITextStyleCaption
	ticket_detail_description.Wrap = true
	ticket_detail_header.AddChild(ticket_detail_description)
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
	ticket_details.SetHeadShown(false)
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
