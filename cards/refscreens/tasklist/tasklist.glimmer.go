package tasklist

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tasklist *Tasklist) Build() {
	tasklist.SetLayout(layout.NewHorizontalLayout(0))
	tasklist_sidebar := inputs.NewContainer("tasklist-sidebar")
	catalog.ApplyVariant(tasklist_sidebar, "Container", "Outlined")
	tasklist_sidebar.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	tasklist_sidebar.SetFixedSize(248, 0)
	tasklist_sidebar_head := inputs.NewContainer("tasklist-sidebar-head")
	catalog.ApplyVariant(tasklist_sidebar_head, "Container", "Plain")
	tasklist_sidebar_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_sidebar_head.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_workspace := inputs.NewLabel("tasklist-workspace", "Northwind team")
	tasklist_workspace.Typography = theme.UITextStyleSubtitle
	tasklist_sidebar_head.AddChild(tasklist_workspace)
	tasklist_sidebar_head_spacer := inputs.NewSpacer("tasklist-sidebar-head-spacer")
	tasklist_sidebar_head.AddChild(tasklist_sidebar_head_spacer)
	tasklist_sidebar_collapse := inputs.NewButton("tasklist-sidebar-collapse", "")
	catalog.ApplyVariant(tasklist_sidebar_collapse, "Button", "Icon")
	tasklist_sidebar_collapse.SetIconName("chevron_left")
	tasklist_sidebar_collapse.SetTooltip("Collapse sidebar")
	tasklist_sidebar_head.AddChild(tasklist_sidebar_collapse)
	tasklist_sidebar.AddChild(tasklist_sidebar_head)
	tasklist_sidebar_search := inputs.NewTextInput("tasklist-sidebar-search")
	tasklist_sidebar_search.SetLeadingIcon("search")
	tasklist_sidebar_search.SetPlaceholder("Search")
	tasklist_sidebar.AddChild(tasklist_sidebar_search)
	tasklist_nav := inputs.NewTree("tasklist-nav")
	catalog.ApplyVariant(tasklist_nav, "Tree", "Tree")
	tasklist_nav.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, Field: "name"}, inputs.TreeColumn{Sizing: inputs.ColumnFixed, Width: 24, HideTitle: true, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "violet", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Primary"}}, inputs.ValueIcon{Value: "teal", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Info"}}, inputs.ValueIcon{Value: "amber", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "red", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Error"}}, inputs.ValueIcon{Value: "green", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "pink", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "InversePrimary"}}, inputs.ValueIcon{Value: "grey", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Outline"}}}}, inputs.TreeColumn{Sizing: inputs.ColumnFixed, Width: 40, Field: "count", Align: inputs.ColumnAlignRight}})
	tasklist_nav.SuppressHeader = true
	tasklist_nav.OverflowY = inputs.OverflowAuto
	tasklist_nav.MinimalChrome = true
	tasklist_nav.SetStretch(1, 1)
	tasklist_sidebar.AddChild(tasklist_nav)
	tasklist.AddChild(tasklist_sidebar)
	tasklist_main := inputs.NewContainer("tasklist-main")
	catalog.ApplyVariant(tasklist_main, "Container", "Plain")
	tasklist_main.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	tasklist_main.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(3)}})
	tasklist_main.SetStretch(1, 1)
	tasklist_header := inputs.NewContainer("tasklist-header")
	catalog.ApplyVariant(tasklist_header, "Container", "Plain")
	tasklist_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_header.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_sidebar_open := inputs.NewButton("tasklist-sidebar-open", "")
	catalog.ApplyVariant(tasklist_sidebar_open, "Button", "Icon")
	tasklist_sidebar_open.SetVisible(false)
	tasklist_sidebar_open.SetIconName("menu")
	tasklist_sidebar_open.SetTooltip("Show sidebar")
	tasklist_header.AddChild(tasklist_sidebar_open)
	tasklist_crumbs := inputs.NewLabel("tasklist-crumbs", "Product / Q4 Launch /")
	tasklist_crumbs.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	tasklist_crumbs.Typography = theme.UITextStyleCaption
	tasklist_header.AddChild(tasklist_crumbs)
	tasklist_title := inputs.NewLabel("tasklist-title", "Sprint 24")
	tasklist_title.Typography = theme.UITextStyleTitle
	tasklist_header.AddChild(tasklist_title)
	tasklist_star := inputs.NewButton("tasklist-star", "Favorite")
	catalog.ApplyVariant(tasklist_star, "Button", "Text")
	tasklist_star.SetIconName("star")
	tasklist_star.Checkable = true
	tasklist_header.AddChild(tasklist_star)
	tasklist_main.AddChild(tasklist_header)
	tasklist_toolbar := inputs.NewContainer("tasklist-toolbar")
	catalog.ApplyVariant(tasklist_toolbar, "Container", "Plain")
	tasklist_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_toolbar.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_search := inputs.NewTextInput("tasklist-search")
	tasklist_search.SetLeadingIcon("search")
	tasklist_search.SetPlaceholder("Search tasks")
	tasklist_search.SetFixedSize(240, 0)
	tasklist_toolbar.AddChild(tasklist_search)
	tasklist_subtasks := inputs.NewButton("tasklist-subtasks", "Subtasks")
	catalog.ApplyVariant(tasklist_subtasks, "Button", "Text")
	tasklist_subtasks.SetIconName("format_list_bulleted")
	tasklist_subtasks.Checkable = true
	tasklist_subtasks.SetChecked(true)
	tasklist_toolbar.AddChild(tasklist_subtasks)
	tasklist_me := inputs.NewButton("tasklist-me", "Me")
	catalog.ApplyVariant(tasklist_me, "Button", "Text")
	tasklist_me.SetIconName("person")
	tasklist_me.Checkable = true
	tasklist_toolbar.AddChild(tasklist_me)
	tasklist_toolbar_spacer := inputs.NewSpacer("tasklist-toolbar-spacer")
	tasklist_toolbar.AddChild(tasklist_toolbar_spacer)
	tasklist_team_0 := inputs.NewAvatar("tasklist-team-0", "")
	catalog.ApplyVariant(tasklist_team_0, "Avatar", "Circular")
	tasklist_team_0.SetLabel("DW")
	tasklist_toolbar.AddChild(tasklist_team_0)
	tasklist_team_1 := inputs.NewAvatar("tasklist-team-1", "")
	catalog.ApplyVariant(tasklist_team_1, "Avatar", "Circular")
	tasklist_team_1.SetLabel("ML")
	tasklist_toolbar.AddChild(tasklist_team_1)
	tasklist_team_2 := inputs.NewAvatar("tasklist-team-2", "")
	catalog.ApplyVariant(tasklist_team_2, "Avatar", "Circular")
	tasklist_team_2.SetLabel("PN")
	tasklist_toolbar.AddChild(tasklist_team_2)
	tasklist_team_3 := inputs.NewAvatar("tasklist-team-3", "")
	catalog.ApplyVariant(tasklist_team_3, "Avatar", "Circular")
	tasklist_team_3.SetLabel("TB")
	tasklist_toolbar.AddChild(tasklist_team_3)
	tasklist_main.AddChild(tasklist_toolbar)
	tasklist_groups := inputs.NewContainer("tasklist-groups")
	catalog.ApplyVariant(tasklist_groups, "Container", "Plain")
	tasklist_groups.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	tasklist_groups.OverflowY = inputs.OverflowAuto
	tasklist_groups.SetStretch(1, 1)
	tasklist_todo := inputs.NewContainer("tasklist-todo")
	catalog.ApplyVariant(tasklist_todo, "Container", "Plain")
	tasklist_todo.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	tasklist_todo_head := inputs.NewContainer("tasklist-todo-head")
	catalog.ApplyVariant(tasklist_todo_head, "Container", "Plain")
	tasklist_todo_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_todo_head.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_todo_toggle := inputs.NewButton("tasklist-todo-toggle", "")
	catalog.ApplyVariant(tasklist_todo_toggle, "Button", "Icon")
	tasklist_todo_toggle.SetIconName("expand_more")
	tasklist_todo_toggle.SetTooltip("Collapse To Do")
	tasklist_todo_head.AddChild(tasklist_todo_toggle)
	tasklist_todo_pill := inputs.NewChip("tasklist-todo-pill", "TO DO")
	catalog.ApplyVariant(tasklist_todo_pill, "Chip", "Outlined")
	tasklist_todo_pill.Color = inputs.WidgetColorDefault
	tasklist_todo_head.AddChild(tasklist_todo_pill)
	tasklist_todo_count := inputs.NewLabel("tasklist-todo-count", "8")
	tasklist_todo_count.Typography = theme.UITextStyleCaption
	tasklist_todo_head.AddChild(tasklist_todo_count)
	tasklist_todo_head_spacer := inputs.NewSpacer("tasklist-todo-head-spacer")
	tasklist_todo_head.AddChild(tasklist_todo_head_spacer)
	tasklist_todo_add := inputs.NewButton("tasklist-todo-add", "Add task")
	catalog.ApplyVariant(tasklist_todo_add, "Button", "Text")
	tasklist_todo_add.SetIconName("add")
	tasklist_todo_head.AddChild(tasklist_todo_add)
	tasklist_todo.AddChild(tasklist_todo_head)
	tasklist_todo_tree := inputs.NewTree("tasklist-todo-tree")
	catalog.ApplyVariant(tasklist_todo_tree, "Tree", "Tree")
	tasklist_todo_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, MinWidth: 220, Resizable: true, Sortable: true, Field: "name"}, inputs.TreeColumn{Title: "Sub", Sizing: inputs.ColumnFixed, Width: 56, Field: "subtasks"}, inputs.TreeColumn{Title: "Tags", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Assignee", Sizing: inputs.ColumnFixed, Width: 44, Field: "assignee"}, inputs.TreeColumn{Title: "Also", Sizing: inputs.ColumnFixed, Width: 44, HideTitle: true}, inputs.TreeColumn{Title: "Due date", Sizing: inputs.ColumnFixed, Width: 80, Sortable: true}, inputs.TreeColumn{Title: "Overdue", Sizing: inputs.ColumnFixed, Width: 28, HideTitle: true, Field: "overdue", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "overdue", Icon: "error", Label: "Overdue", Color: theme.ColorValue{Token: "Error"}}}}, inputs.TreeColumn{Title: "Priority", Sizing: inputs.ColumnFixed, Width: 72, Sortable: true, Field: "priority", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "urgent", Icon: "flag", Label: "Urgent", Color: theme.ColorValue{Token: "Error"}}, inputs.ValueIcon{Value: "high", Icon: "flag", Label: "High", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "normal", Icon: "flag", Label: "Normal", Color: theme.ColorValue{Token: "Info"}}, inputs.ValueIcon{Value: "low", Icon: "flag", Label: "Low", Color: theme.ColorValue{Token: "Outline"}}, inputs.ValueIcon{Value: "none", Icon: "flag", Label: "No priority", Color: theme.ColorValue{Token: "OutlineVariant"}}}}, inputs.TreeColumn{Title: "Progress", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Chat", Sizing: inputs.ColumnFixed, Width: 56, Field: "comments", Align: inputs.ColumnAlignRight}})
	tasklist_todo_tree.RowPadV = 2
	tasklist_todo_tree.OverflowX = inputs.OverflowAuto
	tasklist_todo_tree.Selection = selection.Multi
	tasklist_todo_tree.SelectionStyle = selection.CheckboxOnHover
	tasklist_todo_tree.FlatHeader = true
	tasklist_todo_tree.Frameless = true
	tasklist_todo_tree.RowReorder = inputs.RowReorderFlat
	tasklist_todo.AddChild(tasklist_todo_tree)
	tasklist_groups.AddChild(tasklist_todo)
	tasklist_progress := inputs.NewContainer("tasklist-progress")
	catalog.ApplyVariant(tasklist_progress, "Container", "Plain")
	tasklist_progress.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	tasklist_progress_head := inputs.NewContainer("tasklist-progress-head")
	catalog.ApplyVariant(tasklist_progress_head, "Container", "Plain")
	tasklist_progress_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_progress_head.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_progress_toggle := inputs.NewButton("tasklist-progress-toggle", "")
	catalog.ApplyVariant(tasklist_progress_toggle, "Button", "Icon")
	tasklist_progress_toggle.SetIconName("expand_more")
	tasklist_progress_toggle.SetTooltip("Collapse In Progress")
	tasklist_progress_head.AddChild(tasklist_progress_toggle)
	tasklist_progress_pill := inputs.NewChip("tasklist-progress-pill", "IN PROGRESS")
	catalog.ApplyVariant(tasklist_progress_pill, "Chip", "Filled")
	tasklist_progress_pill.Color = inputs.WidgetColorPrimary
	tasklist_progress_head.AddChild(tasklist_progress_pill)
	tasklist_progress_count := inputs.NewLabel("tasklist-progress-count", "6")
	tasklist_progress_count.Typography = theme.UITextStyleCaption
	tasklist_progress_head.AddChild(tasklist_progress_count)
	tasklist_progress_head_spacer := inputs.NewSpacer("tasklist-progress-head-spacer")
	tasklist_progress_head.AddChild(tasklist_progress_head_spacer)
	tasklist_progress_add := inputs.NewButton("tasklist-progress-add", "Add task")
	catalog.ApplyVariant(tasklist_progress_add, "Button", "Text")
	tasklist_progress_add.SetIconName("add")
	tasklist_progress_head.AddChild(tasklist_progress_add)
	tasklist_progress.AddChild(tasklist_progress_head)
	tasklist_progress_tree := inputs.NewTree("tasklist-progress-tree")
	catalog.ApplyVariant(tasklist_progress_tree, "Tree", "Tree")
	tasklist_progress_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, MinWidth: 220, Resizable: true, Sortable: true, Field: "name"}, inputs.TreeColumn{Title: "Sub", Sizing: inputs.ColumnFixed, Width: 56, Field: "subtasks"}, inputs.TreeColumn{Title: "Tags", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Assignee", Sizing: inputs.ColumnFixed, Width: 44, Field: "assignee"}, inputs.TreeColumn{Title: "Also", Sizing: inputs.ColumnFixed, Width: 44, HideTitle: true}, inputs.TreeColumn{Title: "Due date", Sizing: inputs.ColumnFixed, Width: 80, Sortable: true}, inputs.TreeColumn{Title: "Overdue", Sizing: inputs.ColumnFixed, Width: 28, HideTitle: true, Field: "overdue", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "overdue", Icon: "error", Label: "Overdue", Color: theme.ColorValue{Token: "Error"}}}}, inputs.TreeColumn{Title: "Priority", Sizing: inputs.ColumnFixed, Width: 72, Sortable: true, Field: "priority", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "urgent", Icon: "flag", Label: "Urgent", Color: theme.ColorValue{Token: "Error"}}, inputs.ValueIcon{Value: "high", Icon: "flag", Label: "High", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "normal", Icon: "flag", Label: "Normal", Color: theme.ColorValue{Token: "Info"}}, inputs.ValueIcon{Value: "low", Icon: "flag", Label: "Low", Color: theme.ColorValue{Token: "Outline"}}, inputs.ValueIcon{Value: "none", Icon: "flag", Label: "No priority", Color: theme.ColorValue{Token: "OutlineVariant"}}}}, inputs.TreeColumn{Title: "Progress", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Chat", Sizing: inputs.ColumnFixed, Width: 56, Field: "comments", Align: inputs.ColumnAlignRight}})
	tasklist_progress_tree.RowPadV = 2
	tasklist_progress_tree.OverflowX = inputs.OverflowAuto
	tasklist_progress_tree.Selection = selection.Multi
	tasklist_progress_tree.SelectionStyle = selection.CheckboxOnHover
	tasklist_progress_tree.FlatHeader = true
	tasklist_progress_tree.Frameless = true
	tasklist_progress_tree.RowReorder = inputs.RowReorderFlat
	tasklist_progress.AddChild(tasklist_progress_tree)
	tasklist_groups.AddChild(tasklist_progress)
	tasklist_review := inputs.NewContainer("tasklist-review")
	catalog.ApplyVariant(tasklist_review, "Container", "Plain")
	tasklist_review.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	tasklist_review_head := inputs.NewContainer("tasklist-review-head")
	catalog.ApplyVariant(tasklist_review_head, "Container", "Plain")
	tasklist_review_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_review_head.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_review_toggle := inputs.NewButton("tasklist-review-toggle", "")
	catalog.ApplyVariant(tasklist_review_toggle, "Button", "Icon")
	tasklist_review_toggle.SetIconName("expand_more")
	tasklist_review_toggle.SetTooltip("Collapse In Review")
	tasklist_review_head.AddChild(tasklist_review_toggle)
	tasklist_review_pill := inputs.NewChip("tasklist-review-pill", "IN REVIEW")
	catalog.ApplyVariant(tasklist_review_pill, "Chip", "Filled")
	tasklist_review_pill.Color = inputs.WidgetColorWarning
	tasklist_review_head.AddChild(tasklist_review_pill)
	tasklist_review_count := inputs.NewLabel("tasklist-review-count", "5")
	tasklist_review_count.Typography = theme.UITextStyleCaption
	tasklist_review_head.AddChild(tasklist_review_count)
	tasklist_review_head_spacer := inputs.NewSpacer("tasklist-review-head-spacer")
	tasklist_review_head.AddChild(tasklist_review_head_spacer)
	tasklist_review_add := inputs.NewButton("tasklist-review-add", "Add task")
	catalog.ApplyVariant(tasklist_review_add, "Button", "Text")
	tasklist_review_add.SetIconName("add")
	tasklist_review_head.AddChild(tasklist_review_add)
	tasklist_review.AddChild(tasklist_review_head)
	tasklist_review_tree := inputs.NewTree("tasklist-review-tree")
	catalog.ApplyVariant(tasklist_review_tree, "Tree", "Tree")
	tasklist_review_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, MinWidth: 220, Resizable: true, Sortable: true, Field: "name"}, inputs.TreeColumn{Title: "Sub", Sizing: inputs.ColumnFixed, Width: 56, Field: "subtasks"}, inputs.TreeColumn{Title: "Tags", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Assignee", Sizing: inputs.ColumnFixed, Width: 44, Field: "assignee"}, inputs.TreeColumn{Title: "Also", Sizing: inputs.ColumnFixed, Width: 44, HideTitle: true}, inputs.TreeColumn{Title: "Due date", Sizing: inputs.ColumnFixed, Width: 80, Sortable: true}, inputs.TreeColumn{Title: "Overdue", Sizing: inputs.ColumnFixed, Width: 28, HideTitle: true, Field: "overdue", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "overdue", Icon: "error", Label: "Overdue", Color: theme.ColorValue{Token: "Error"}}}}, inputs.TreeColumn{Title: "Priority", Sizing: inputs.ColumnFixed, Width: 72, Sortable: true, Field: "priority", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "urgent", Icon: "flag", Label: "Urgent", Color: theme.ColorValue{Token: "Error"}}, inputs.ValueIcon{Value: "high", Icon: "flag", Label: "High", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "normal", Icon: "flag", Label: "Normal", Color: theme.ColorValue{Token: "Info"}}, inputs.ValueIcon{Value: "low", Icon: "flag", Label: "Low", Color: theme.ColorValue{Token: "Outline"}}, inputs.ValueIcon{Value: "none", Icon: "flag", Label: "No priority", Color: theme.ColorValue{Token: "OutlineVariant"}}}}, inputs.TreeColumn{Title: "Progress", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Chat", Sizing: inputs.ColumnFixed, Width: 56, Field: "comments", Align: inputs.ColumnAlignRight}})
	tasklist_review_tree.RowPadV = 2
	tasklist_review_tree.OverflowX = inputs.OverflowAuto
	tasklist_review_tree.Selection = selection.Multi
	tasklist_review_tree.SelectionStyle = selection.CheckboxOnHover
	tasklist_review_tree.FlatHeader = true
	tasklist_review_tree.Frameless = true
	tasklist_review_tree.RowReorder = inputs.RowReorderFlat
	tasklist_review.AddChild(tasklist_review_tree)
	tasklist_groups.AddChild(tasklist_review)
	tasklist_done := inputs.NewContainer("tasklist-done")
	catalog.ApplyVariant(tasklist_done, "Container", "Plain")
	tasklist_done.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	tasklist_done_head := inputs.NewContainer("tasklist-done-head")
	catalog.ApplyVariant(tasklist_done_head, "Container", "Plain")
	tasklist_done_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_done_head.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_done_toggle := inputs.NewButton("tasklist-done-toggle", "")
	catalog.ApplyVariant(tasklist_done_toggle, "Button", "Icon")
	tasklist_done_toggle.SetIconName("expand_more")
	tasklist_done_toggle.SetTooltip("Collapse Done")
	tasklist_done_head.AddChild(tasklist_done_toggle)
	tasklist_done_pill := inputs.NewChip("tasklist-done-pill", "DONE")
	catalog.ApplyVariant(tasklist_done_pill, "Chip", "Filled")
	tasklist_done_pill.Color = inputs.WidgetColorSuccess
	tasklist_done_head.AddChild(tasklist_done_pill)
	tasklist_done_count := inputs.NewLabel("tasklist-done-count", "6")
	tasklist_done_count.Typography = theme.UITextStyleCaption
	tasklist_done_head.AddChild(tasklist_done_count)
	tasklist_done_head_spacer := inputs.NewSpacer("tasklist-done-head-spacer")
	tasklist_done_head.AddChild(tasklist_done_head_spacer)
	tasklist_done_add := inputs.NewButton("tasklist-done-add", "Add task")
	catalog.ApplyVariant(tasklist_done_add, "Button", "Text")
	tasklist_done_add.SetIconName("add")
	tasklist_done_head.AddChild(tasklist_done_add)
	tasklist_done.AddChild(tasklist_done_head)
	tasklist_done_tree := inputs.NewTree("tasklist-done-tree")
	catalog.ApplyVariant(tasklist_done_tree, "Tree", "Tree")
	tasklist_done_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, MinWidth: 220, Resizable: true, Sortable: true, Field: "name"}, inputs.TreeColumn{Title: "Sub", Sizing: inputs.ColumnFixed, Width: 56, Field: "subtasks"}, inputs.TreeColumn{Title: "Tags", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Assignee", Sizing: inputs.ColumnFixed, Width: 44, Field: "assignee"}, inputs.TreeColumn{Title: "Also", Sizing: inputs.ColumnFixed, Width: 44, HideTitle: true}, inputs.TreeColumn{Title: "Due date", Sizing: inputs.ColumnFixed, Width: 80, Sortable: true}, inputs.TreeColumn{Title: "Overdue", Sizing: inputs.ColumnFixed, Width: 28, HideTitle: true, Field: "overdue", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "overdue", Icon: "error", Label: "Overdue", Color: theme.ColorValue{Token: "Error"}}}}, inputs.TreeColumn{Title: "Priority", Sizing: inputs.ColumnFixed, Width: 72, Sortable: true, Field: "priority", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "urgent", Icon: "flag", Label: "Urgent", Color: theme.ColorValue{Token: "Error"}}, inputs.ValueIcon{Value: "high", Icon: "flag", Label: "High", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "normal", Icon: "flag", Label: "Normal", Color: theme.ColorValue{Token: "Info"}}, inputs.ValueIcon{Value: "low", Icon: "flag", Label: "Low", Color: theme.ColorValue{Token: "Outline"}}, inputs.ValueIcon{Value: "none", Icon: "flag", Label: "No priority", Color: theme.ColorValue{Token: "OutlineVariant"}}}}, inputs.TreeColumn{Title: "Progress", Sizing: inputs.ColumnFixed, Width: 104}, inputs.TreeColumn{Title: "Chat", Sizing: inputs.ColumnFixed, Width: 56, Field: "comments", Align: inputs.ColumnAlignRight}})
	tasklist_done_tree.RowPadV = 2
	tasklist_done_tree.OverflowX = inputs.OverflowAuto
	tasklist_done_tree.Selection = selection.Multi
	tasklist_done_tree.SelectionStyle = selection.CheckboxOnHover
	tasklist_done_tree.FlatHeader = true
	tasklist_done_tree.Frameless = true
	tasklist_done_tree.RowReorder = inputs.RowReorderFlat
	tasklist_done.AddChild(tasklist_done_tree)
	tasklist_groups.AddChild(tasklist_done)
	tasklist_main.AddChild(tasklist_groups)
	tasklist_bulk := inputs.NewContainer("tasklist-bulk")
	catalog.ApplyVariant(tasklist_bulk, "Container", "Filled")
	tasklist_bulk.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasklist_bulk.SetLayoutCrossAlign(core.AlignCenter)
	tasklist_bulk.SetVisible(false)
	tasklist_bulk_count := inputs.NewLabel("tasklist-bulk-count", "0 selected")
	tasklist_bulk_count.Typography = theme.UITextStyleSubtitle
	tasklist_bulk.AddChild(tasklist_bulk_count)
	tasklist_bulk_delete := inputs.NewButton("tasklist-bulk-delete", "")
	catalog.ApplyVariant(tasklist_bulk_delete, "Button", "Icon")
	tasklist_bulk_delete.SetIconName("delete")
	tasklist_bulk_delete.SetTooltip("Delete")
	tasklist_bulk.AddChild(tasklist_bulk_delete)
	tasklist_bulk_spacer := inputs.NewSpacer("tasklist-bulk-spacer")
	tasklist_bulk.AddChild(tasklist_bulk_spacer)
	tasklist_bulk_clear := inputs.NewButton("tasklist-bulk-clear", "")
	catalog.ApplyVariant(tasklist_bulk_clear, "Button", "Icon")
	tasklist_bulk_clear.SetIconName("close")
	tasklist_bulk_clear.SetTooltip("Clear selection")
	tasklist_bulk.AddChild(tasklist_bulk_clear)
	tasklist_main.AddChild(tasklist_bulk)
	tasklist.AddChild(tasklist_main)

	// Wires
	tasklist_sidebar_collapse.SubscribeClicked(func() { tasklist.toggleSidebar() })
	tasklist_sidebar_open.SubscribeClicked(func() { tasklist.toggleSidebar() })
	tasklist_sidebar_search.SubscribeChanged(func(v string) { tasklist.searchWorkspace(v) })
	tasklist_search.SubscribeChanged(func(v string) { tasklist.searchTasks(v) })
	tasklist_subtasks.SubscribeClicked(func() { tasklist.toggleSubtasks() })
	tasklist_me.SubscribeClicked(func() { tasklist.toggleMine() })
	tasklist_todo_toggle.SubscribeClicked(func() { tasklist.toggleGroup("tasklist-todo-tree") })
	tasklist_progress_toggle.SubscribeClicked(func() { tasklist.toggleGroup("tasklist-progress-tree") })
	tasklist_review_toggle.SubscribeClicked(func() { tasklist.toggleGroup("tasklist-review-tree") })
	tasklist_done_toggle.SubscribeClicked(func() { tasklist.toggleGroup("tasklist-done-tree") })
	tasklist_todo_add.SubscribeClicked(func() { tasklist.addTask("tasklist-todo-tree", "To Do") })
	tasklist_progress_add.SubscribeClicked(func() { tasklist.addTask("tasklist-progress-tree", "In Progress") })
	tasklist_review_add.SubscribeClicked(func() { tasklist.addTask("tasklist-review-tree", "In Review") })
	tasklist_done_add.SubscribeClicked(func() { tasklist.addTask("tasklist-done-tree", "Done") })
	tasklist_todo_tree.SubscribeSelectionCountChanged(func(_ int) { tasklist.refreshBulk() })
	tasklist_progress_tree.SubscribeSelectionCountChanged(func(_ int) { tasklist.refreshBulk() })
	tasklist_review_tree.SubscribeSelectionCountChanged(func(_ int) { tasklist.refreshBulk() })
	tasklist_done_tree.SubscribeSelectionCountChanged(func(_ int) { tasklist.refreshBulk() })
	tasklist_todo_tree.SubscribeAddColumn(func() { tasklist.addColumn("tasklist-todo-tree") })
	tasklist_progress_tree.SubscribeAddColumn(func() { tasklist.addColumn("tasklist-progress-tree") })
	tasklist_review_tree.SubscribeAddColumn(func() { tasklist.addColumn("tasklist-review-tree") })
	tasklist_done_tree.SubscribeAddColumn(func() { tasklist.addColumn("tasklist-done-tree") })
	tasklist_bulk_clear.SubscribeClicked(func() { tasklist.clearSelection() })
	tasklist_bulk_delete.SubscribeClicked(func() { tasklist.deleteSelected() })

	// Data
	tasklist.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var TasklistNavDataset = models.Dataset{
	Name:       "nav",
	Target:     "tasklist-nav",
	SourceFunc: &models.FuncSource{Recv: "Tasklist", Name: "WorkspaceSource"},
}

var TasklistTodoDataset = models.Dataset{
	Name:       "todo",
	Target:     "tasklist-todo-tree",
	SourceFunc: &models.FuncSource{Recv: "Tasklist", Name: "TodoSource"},
}

var TasklistProgressDataset = models.Dataset{
	Name:       "progress",
	Target:     "tasklist-progress-tree",
	SourceFunc: &models.FuncSource{Recv: "Tasklist", Name: "ProgressSource"},
}

var TasklistReviewDataset = models.Dataset{
	Name:       "review",
	Target:     "tasklist-review-tree",
	SourceFunc: &models.FuncSource{Recv: "Tasklist", Name: "ReviewSource"},
}

var TasklistDoneDataset = models.Dataset{
	Name:       "done",
	Target:     "tasklist-done-tree",
	SourceFunc: &models.FuncSource{Recv: "Tasklist", Name: "DoneSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (tasklist *Tasklist) bindData() {
	tasklist_nav, _ := core.FindByID(tasklist, "tasklist-nav").(*inputs.Tree)
	tasklist_todo_tree, _ := core.FindByID(tasklist, "tasklist-todo-tree").(*inputs.Tree)
	tasklist_progress_tree, _ := core.FindByID(tasklist, "tasklist-progress-tree").(*inputs.Tree)
	tasklist_review_tree, _ := core.FindByID(tasklist, "tasklist-review-tree").(*inputs.Tree)
	tasklist_done_tree, _ := core.FindByID(tasklist, "tasklist-done-tree").(*inputs.Tree)

	// tasklist-nav ← TasklistNavDataset
	tasklist_nav.SetSource(tasklist.WorkspaceSource())

	// tasklist-todo-tree ← TasklistTodoDataset
	tasklist_todo_tree.SetSource(tasklist.TodoSource())

	// tasklist-progress-tree ← TasklistProgressDataset
	tasklist_progress_tree.SetSource(tasklist.ProgressSource())

	// tasklist-review-tree ← TasklistReviewDataset
	tasklist_review_tree.SetSource(tasklist.ReviewSource())

	// tasklist-done-tree ← TasklistDoneDataset
	tasklist_done_tree.SetSource(tasklist.DoneSource())
}
