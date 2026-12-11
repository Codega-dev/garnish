package pages

import (
	"context"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/savedfilters"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tickets *Tickets) Build() {
	tickets.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	Splitter2 := inputs.NewSplitter("Splitter2", inputs.SplitterVertical)
	Splitter2.Ratio = 0.55
	Splitter2.SetStretch(1, 1)
	LeftPane := inputs.NewContainer("LeftPane")
	LeftPane.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	LeftPane.SetStretch(1, 1)
	tickets_alert := inputs.NewNotificationList("tickets-alert")
	catalog.ApplyVariant(tickets_alert, "NotificationList", "Stack")
	tickets_alert.SetVisible(false)
	tickets_alert.MaxVisible = 1
	tickets_alert.Open = false
	LeftPane.AddChild(tickets_alert)
	Tree1 := inputs.NewTree("Tree1")
	catalog.ApplyVariant(Tree1, "Tree", "Tree")
	Tree1.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Type", Sizing: inputs.ColumnContent, HideTitle: true}, inputs.TreeColumn{Title: "Name", Resizable: true, Sortable: true, FilterKind: inputs.FilterKindText, Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "Assignee", Sortable: true, CellType: "Dropdown"}, inputs.TreeColumn{Title: "Owner", Sortable: true, CellType: "Dropdown"}, inputs.TreeColumn{Title: "State", Sortable: true, CellType: "Dropdown"}, inputs.TreeColumn{Title: "Created At"}})
	Tree1.SuppressHierarchy = true
	Tree1.HideRoot = true
	Tree1.OverflowY = inputs.OverflowAuto
	Tree1.Selection = selection.Multi
	Tree1.SelectionStyle = selection.CheckboxOnHover
	Tree1.Deletable = true
	Tree1.MinimalChrome = true
	Tree1.ShowSort = true
	Tree1.ShowColumnAlign = true
	Tree1.ShowColumnType = true
	Tree1.ShowFilter = true
	Tree1.SetStretch(1, 1)
	LeftPane.AddChild(Tree1)
	Splitter2.AddChild(LeftPane)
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
	Container1.AddChild(ticket_detail_body)
	ticket_thread := inputs.NewContainer("ticket-thread")
	ticket_thread.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticket_thread.SetVisible(false)
	ticket_thread.SetStretch(1, 0)
	ticket_thread_title := inputs.NewLabel("ticket-thread-title", "Comments")
	ticket_thread_title.Typography = theme.UITextStyleSubtitle
	ticket_thread.AddChild(ticket_thread_title)
	Container1.AddChild(ticket_thread)
	Splitter2.AddChild(Container1)
	tickets.AddChild(Splitter2)

	// Wires
	Tree1.SubscribeRowClicked(func(v inputs.RowActivated) { tickets.selectTicketRow(v) })
	Tree1.SubscribeActivated(func(v inputs.RowActivated) { tickets.selectTicketRow(v) })
	Tree1.SubscribeRowClicked(func(v inputs.RowActivated) { tickets.openApprovalForRow(v) })

	// Data
	tickets.bindData()
}

// openApprovalForRow opens the approval card when the picked queue row is
// an access request: the same card the approvals page shows, so the
// tickets kind filter reaches the approve/deny path. Any other kind is
// untouched (the detail column already shows it).
func (page *Tickets) openApprovalForRow(ev inputs.RowActivated) {
	if ev.Node == nil || ev.Node.Record == nil {
		return
	}
	kind, _ := ev.Node.Record["kind"].(string)
	if kind != "accessrequests" {
		return
	}
	id, _ := ev.Node.Record["id"].(string)
	if id == "" {
		return
	}
	card := cards.NewAccessRequestCard()
	card.SetRecordID(id)
	dlg := dialogs.NewDialog("ticket-access-request")
	dlg.Title = "Access request"
	dlg.SetParent(page)
	dlg.SetContent(card)
	b := page.Bounds()
	dlg.Show(b.W, b.H)
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
//
// The tree shows only the human's queue: stateId _in the workflow states
// whose category is open. Done terminals (implemented, dismissed, ...) and
// AI-turn states never list — a ticket with no human edge to fire is not
// actionable here — while initial states (detected bugs, proposed
// requirements, the Tests kind's tracked state) do: triage itself is human
// work. The ids come from the server's workflowStates — per-environment
// data, never literals — so while the lookup is in flight the operand
// reads nil and the clause drops under DropClause, showing everything
// rather than filtering on a guess.
var TicketsTree1Dataset = models.Dataset{
	Name:   "tree1",
	Target: "Tree1",
	Op:     ops.TableQuery{Field: "tickets"},
	Filter: map[string]models.Ref{
		"stateId": models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, OnEmpty: models.EmptyDropClause, Derived: []models.StatePredicate{{Field: "category", Value: "open"}}},
	},
	Columns: []models.ColumnBinding{{Field: "kind"}, {Field: "title"}, {Field: "assignee.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email", FKField: "assigneeId"}, Dropdown: "options"}, {Field: "ownerUser.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email", FKField: "ownerUserId"}, Dropdown: "options"}, {Field: "state.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "workflowStates", LabelField: "name", FKField: "stateId"}, Dropdown: "transitions"}, {Field: "createdAt"}},
}

// Hand-owned divergence from what the wizard would emit — keep it on
// regen: omni's Users.name is unset on service accounts, so without an
// email fallback the Assignee/Owner pickers list raw ids.

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (page *Tickets) bindData() {
	cfg := appsettings.Load()
	ctx := context.Background()

	Tree1, _ := core.FindByID(page, "Tree1").(*inputs.Tree)

	// Tree1 ← TicketsTree1Dataset
	// Union scope (no kinds): the queue spans every ticket kind plus
	// template-owned states, and state ids are globally unique, so one
	// unfiltered fetch covers them all. (A single-kind cache scoped to the
	// dataset's own "tickets" table would see none of the typed-kind
	// states.) This is a hand-owned divergence from what the wizard would
	// emit — keep it on regen.
	Tree1StateIDs := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)
	page.stateIDs = Tree1StateIDs
	tree1Src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), TicketsTree1Dataset, gqlsource.FieldsFromColumns(Tree1.Columns(), TicketsTree1Dataset.Fields()))
	tree1Src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	tree1Src.SetAuthFailFn(authstate.Fail)
	Tree1.SetSource(tree1Src)
	if !Tree1.Designer.InDesigner {
		Tree1.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Tickets/Tree1"))
	}
	// The stateId operand is the fixed open-category inclusion
	// (stateInclusionRead, tickets_filters.go): the dataset's Derived ref
	// resolved against the live workflowStates lookup. Hand-owned
	// divergence from what the wizard would emit — keep it on regen.
	tree1Binding := databinding.Bind(databinding.Config{Source: tree1Src, Filters: []databinding.FilterBinding{
		{Key: "stateId", Read: func() any {
			return stateInclusionRead(Tree1StateIDs)
		}, Op: "_in", OnEmpty: databinding.DropClause},
	}})
	Tree1.SubscribeReload(tree1Binding.Refresh)
	Tree1.SubscribeUpdate(tree1Binding.Poll)
	tree1ColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{
		0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "tickets", Field: "kind"},
		1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "tickets", Field: "title"},
		2: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsRelation, Table: "users", Field: "name", Fallback: "email", FKTable: "tickets", FKField: "assigneeId"},
		3: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsRelation, Table: "users", Field: "name", Fallback: "email", FKTable: "tickets", FKField: "ownerUserId"},
		4: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsRelation, Table: "workflowStates", Field: "name", FKTable: "tickets", FKField: "stateId"},
		5: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "tickets", Field: "createdAt"},
	})
	tree1Src.SetRelationLabels(tree1ColumnOptions)
	Tree1.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if tree1ColumnOptions.Overflow(col) {
			return nil
		}
		opts := tree1ColumnOptions.FilterOptions(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go tree1ColumnOptions.PrefetchWhen(context.Background(), tree1Src.Activated())
	tree1Transitions := gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)
	// Shared with the detail column (tickets_detail.go), which reads the same
	// cache for the waiting line. Hand-owned divergence from what the wizard
	// would emit — keep it on regen.
	page.ticketTransitions = tree1Transitions
	Tree1.Designer.CellDropdownFor = func(n *inputs.TreeNode, col int) *inputs.CellDropdown {
		switch col {
		case 2:
			return &inputs.CellDropdown{Options: gqlsource.ComboOptions(tree1ColumnOptions.For(2)), Value: gqlsource.FormatRecordValue(n.Record, "assigneeId"), Display: gqlsource.FormatRecordValue(n.Record, "assignee.name")}
		case 3:
			return &inputs.CellDropdown{Options: gqlsource.ComboOptions(tree1ColumnOptions.For(3)), Value: gqlsource.FormatRecordValue(n.Record, "ownerUserId"), Display: gqlsource.FormatRecordValue(n.Record, "ownerUser.name")}
		case 4:
			cur := gqlsource.FormatRecordValue(n.Record, "stateId")
			opts := tree1Transitions.For(cur)
			return &inputs.CellDropdown{Options: gqlsource.ComboOptions(opts), Value: cur, Display: gqlsource.StateLabel(gqlsource.FormatRecordValue(n.Record, "state.name")), Disabled: opts == nil, BulkPrompt: "Choose a move…", BulkNone: "No common move"}
		}
		return nil
	}
	tree1DropReady := map[int]bool{}
	Tree1.SubscribeUpdate(func() {
		if tree1Transitions.Drain() {
			Tree1.InvalidateColumnCells(4)
		}
		for _, col := range []int{2, 3} {
			if !tree1DropReady[col] && len(tree1ColumnOptions.For(col)) > 0 {
				tree1DropReady[col] = true
				Tree1.InvalidateColumnCells(col)
			}
		}
	})
	Tree1.SubscribeUpdate(func() {
		if Tree1StateIDs.Drain() {
			tree1Binding.Refresh()
		}
	})
	Tree1WriteFields := map[string]string{"kind": "kind", "title": "title", "assignee.name": "assigneeId", "ownerUser.name": "ownerUserId", "state.name": "stateId", "createdAt": "createdAt"}
	Tree1LabelPaths := map[string]string{"assignee.name": "assignee.name", "ownerUser.name": "ownerUser.name", "state.name": "state.name"}
	Tree1FieldCols := map[string]int{"assignee.name": 2, "ownerUser.name": 3, "state.name": 4}
	Tree1Mutator := gqlsource.Mutator{
		UpdateByField: func(n *inputs.TreeNode, field, text string) {
			f := Tree1WriteFields[field]
			if f == "" {
				return
			}
			id := string(Tree1.RowKeyOf(n))
			title := gqlsource.FormatRecordValue(n.Record, "title")
			gqlsource.SetRecordValue(n.Record, f, text)
			if lp := Tree1LabelPaths[field]; lp != "" {
				gqlsource.SetRecordValue(n.Record, lp, gqlsource.OptionLabel(tree1ColumnOptions.For(Tree1FieldCols[field]), text))
			}
			go func() {
				if err := tree1Src.Update(context.Background(), id, map[string]any{f: text}); err != nil {
					Tree1.Reload()
					page.reportTicketWriteError(title, err)
				}
			}()
		},
	}
	Tree1Mutator.Update = func(n *inputs.TreeNode, col int, text string) {
		if fs := TicketsTree1Dataset.Fields(); col >= 0 && col < len(fs) {
			Tree1Mutator.UpdateField(n, fs[col], text)
		}
	}
	Tree1.Mutator = Tree1Mutator
	Tree1.OnAppear = func() { tree1Src.Activate() }
	go tree1Src.Watch(ctx)
}
