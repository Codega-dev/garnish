// Edit this file visually:
//
//	GARNISH_OPEN=pages/ticket_column.glimmer.go go run ./cmd/garnish
package pages

import (
	"context"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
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

	// Data
	ticketColumn.bindRecords()
}

// Record bindings — authored in the designer's Configure data wizard. Each binds a
// container (its Target) to one row; bindRecords wires its fields.
var TicketDetailHeaderRecord = models.RecordBinding{
	Target: "ticket-detail-header",
	Op:     ops.TableQuery{Field: "tickets"},
	Fields: []models.RecordFieldBinding{
		{Target: "ticket-detail-title", Column: "title", Field: "Text"},
		{Target: "ticket-detail-state", Column: "stateId", Display: "state.name", Options: &models.ColumnFilterSource{Kind: "relation", Table: "workflowStates", LabelField: "name", FKField: "stateId"}},
		{Target: "ticket-detail-assignee", Column: "assigneeId", Display: "assignee.name", Options: &models.ColumnFilterSource{Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email", FKField: "assigneeId"}},
		{Target: "ticket-detail-owner", Column: "ownerUserId", Display: "ownerUser.name", Options: &models.ColumnFilterSource{Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email", FKField: "ownerUserId"}},
		{Target: "ticket-detail-description", Column: "state.description", Field: "Text"},
	},
}

// bindRecords wires this page's record-scope containers to their rows —
// generated from the Configure data wizard; re-generated on every save.
func (ticketColumn *TicketColumn) bindRecords() {
	cfg := appsettings.Load()

	ticket_detail_assignee, _ := core.FindByID(ticketColumn, "ticket-detail-assignee").(*inputs.ComboBox)
	ticket_detail_description, _ := core.FindByID(ticketColumn, "ticket-detail-description").(*inputs.Label)
	ticket_detail_header, _ := core.FindByID(ticketColumn, "ticket-detail-header").(*inputs.Container)
	ticket_detail_owner, _ := core.FindByID(ticketColumn, "ticket-detail-owner").(*inputs.ComboBox)
	ticket_detail_state, _ := core.FindByID(ticketColumn, "ticket-detail-state").(*inputs.ComboBox)
	ticket_detail_title, _ := core.FindByID(ticketColumn, "ticket-detail-title").(*inputs.Label)

	// ticket-detail-header ← TicketDetailHeaderRecord
	ticket_detail_headerRec := gqlsource.NewRecord(gqlsource.RecordConfig{Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(), Query: "tickets", Fields: []string{"title", "stateId", "state.name", "assigneeId", "assignee.name", "ownerUserId", "ownerUser.name", "state.description"}})
	ticket_detail_headerRec.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	ticket_detail_header.OnUpdate = ticket_detail_headerRec.Poll
	ticket_detail_headerTrans := gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)
	ticket_detail_headerRec.WatchTransitions(ticket_detail_headerTrans)
	ticket_detail_headerRec.LoadOptions(gqlsource.ValueQuery{Table: "users", LabelField: "name", Fallback: "email"}, func(o []gqlsource.Option) { ticket_detail_assignee.SetOptionPairs(gqlsource.ComboOptions(o)) })
	ticket_detail_headerRec.LoadOptions(gqlsource.ValueQuery{Table: "users", LabelField: "name", Fallback: "email"}, func(o []gqlsource.Option) { ticket_detail_owner.SetOptionPairs(gqlsource.ComboOptions(o)) })
	databinding.AttachRecord(ticket_detail_header, databinding.BindRecord(databinding.RecordConfig{
		Source: ticket_detail_headerRec,
		Apply: func(row map[string]any) {
			databinding.SetWidgetField(ticket_detail_title, "Label", "Text", databinding.AsString(gqlsource.RecordValue(row, "title")))
			ticket_detail_stateCur := databinding.AsString(gqlsource.RecordValue(row, "stateId"))
			ticket_detail_state.SetOptionPairs(gqlsource.ComboOptions(gqlsource.AllowedMoves(row, ticket_detail_headerTrans.For(ticket_detail_stateCur))))
			ticket_detail_state.RenderValue = gqlsource.ConstLabel(gqlsource.StateLabel(gqlsource.FormatRecordValue(row, "state.name")))
			ticket_detail_state.SetValue(ticket_detail_stateCur)
			ticket_detail_assignee.SetValue(databinding.AsString(gqlsource.RecordValue(row, "assigneeId")))
			ticket_detail_owner.SetValue(databinding.AsString(gqlsource.RecordValue(row, "ownerUserId")))
			databinding.SetWidgetField(ticket_detail_description, "Label", "Text", databinding.AsString(gqlsource.RecordValue(row, "state.description")))
		},
		Write: func(ctx context.Context, id string, fields map[string]any) error {
			return ticket_detail_headerRec.Update(ctx, id, fields)
		},
		Fields: []databinding.RecordFieldWrite{
			{WriteField: "stateId", Read: func() any { return ticket_detail_state.Value() }, Subscribe: func(notify func()) func() {
				return ticket_detail_state.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })
			}},
			{WriteField: "assigneeId", Read: func() any { return ticket_detail_assignee.Value() }, Subscribe: func(notify func()) func() {
				return ticket_detail_assignee.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })
			}},
			{WriteField: "ownerUserId", Read: func() any { return ticket_detail_owner.Value() }, Subscribe: func(notify func()) func() {
				return ticket_detail_owner.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })
			}},
		},
		Access: func(row map[string]any) {
			ticket_detail_title.SetAccess(databinding.RecordFieldAccess(row, "title", false))
			ticket_detail_state.SetAccess(databinding.RecordFieldAccess(row, "stateId", true))
			ticket_detail_assignee.SetAccess(databinding.RecordFieldAccess(row, "assigneeId", false))
			ticket_detail_owner.SetAccess(databinding.RecordFieldAccess(row, "ownerUserId", false))
			ticket_detail_description.SetAccess(core.AccessRead)
		},
	}))
}

// garnish:generated record-setter
// SetTicketDetailHeaderRecordID points the "ticket-detail-header" record scope at one row id — the seam a host uses
// when the id comes from outside this page (a list selection, a route, a
// caller). Empty clears the scope. Safe before the data section is wired.
func (ticketColumn *TicketColumn) SetTicketDetailHeaderRecordID(id string) {
	databinding.SetRecordID(core.FindByID(ticketColumn, "ticket-detail-header"), id)
}

// garnish:generated record-setter
// SetTicketDetailHeaderRecord drives the "ticket-detail-header" record scope from a row the caller already has,
// with no query of its own — what a bound container calls on each item it
// stamps. A nil row blanks the fields. Safe before the data section is wired.
func (ticketColumn *TicketColumn) SetTicketDetailHeaderRecord(row map[string]any) {
	databinding.SetRecordRow(core.FindByID(ticketColumn, "ticket-detail-header"), row)
}
