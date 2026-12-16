package issuetracker

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (issueBoard *IssueBoard) Build() {
	issueBoard.SetLayout(layout.NewVerticalLayout(0))
	board_topbar := inputs.NewContainer("board-topbar")
	catalog.ApplyVariant(board_topbar, "Container", "Filled")
	board_topbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	board_topbar.SetLayoutCrossAlign(core.AlignCenter)
	board_topbar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(1)}})
	board_brand := inputs.NewLabel("board-brand", "Orbit")
	board_brand.Typography = theme.UITextStyleTitle
	board_brand.IconName = "hub"
	board_topbar.AddChild(board_brand)
	board_topbar_spacer := inputs.NewSpacer("board-topbar-spacer")
	board_topbar.AddChild(board_topbar_spacer)
	board_create := inputs.NewButton("board-create", "Create")
	catalog.ApplyVariant(board_create, "Button", "Filled")
	board_create.SetIconName("add")
	board_topbar.AddChild(board_create)
	board_notify := inputs.NewButton("board-notify", "Notifications")
	catalog.ApplyVariant(board_notify, "Button", "Text")
	board_notify.SetIconName("notifications")
	board_topbar.AddChild(board_notify)
	board_notify_count := inputs.NewBadge("board-notify-count")
	catalog.ApplyVariant(board_notify_count, "Badge", "Count")
	board_notify_count.SetCount(3)
	board_topbar.AddChild(board_notify_count)
	board_me := inputs.NewAvatar("board-me", "")
	catalog.ApplyVariant(board_me, "Avatar", "Circular")
	board_me.SetLabel("DW")
	board_me.SetSize(32)
	board_topbar.AddChild(board_me)
	issueBoard.AddChild(board_topbar)
	board_body := inputs.NewContainer("board-body")
	catalog.ApplyVariant(board_body, "Container", "Plain")
	board_body.SetLayout(layout.NewHorizontalLayout(0))
	board_body.SetStretch(1, 1)
	board_sidebar := inputs.NewContainer("board-sidebar")
	catalog.ApplyVariant(board_sidebar, "Container", "Filled")
	board_sidebar.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	board_sidebar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(2), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(2), Bottom: theme.Active().Tokens.Space(2)}})
	board_sidebar.SetFixedSize(240, 0)
	board_project := inputs.NewContainer("board-project")
	catalog.ApplyVariant(board_project, "Container", "Plain")
	board_project.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	board_project.SetLayoutCrossAlign(core.AlignCenter)
	board_project.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(2), Top: 0, Right: theme.Active().Tokens.Space(2), Bottom: theme.Active().Tokens.Space(2)}})
	board_project_avatar := inputs.NewAvatar("board-project-avatar", "")
	catalog.ApplyVariant(board_project_avatar, "Avatar", "Rounded")
	board_project_avatar.SetLabel("OR")
	board_project_avatar.SetSize(40)
	board_project.AddChild(board_project_avatar)
	board_project_text := inputs.NewContainer("board-project-text")
	catalog.ApplyVariant(board_project_text, "Container", "Plain")
	board_project_text.SetLayout(layout.NewVerticalLayout(0))
	board_project_name := inputs.NewLabel("board-project-name", "Orbit Checkout")
	board_project_name.Typography = theme.UITextStyleSubtitle
	board_project_text.AddChild(board_project_name)
	board_project_kind := inputs.NewLabel("board-project-kind", "Software project")
	board_project_kind.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	board_project_kind.Typography = theme.UITextStyleCaption
	board_project_text.AddChild(board_project_kind)
	board_project.AddChild(board_project_text)
	board_sidebar.AddChild(board_project)
	board_nav := inputs.NewList("board-nav")
	catalog.ApplyVariant(board_nav, "Tree", "List")
	board_nav.OverflowY = inputs.OverflowAuto
	board_nav.MinimalChrome = true
	board_nav.SetStretch(1, 1)
	board_sidebar.AddChild(board_nav)
	board_body.AddChild(board_sidebar)
	board_main := inputs.NewContainer("board-main")
	catalog.ApplyVariant(board_main, "Container", "Plain")
	board_main.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	board_main.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(6), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(2)}})
	board_main.SetStretch(1, 1)
	board_crumbs := inputs.NewLabel("board-crumbs", "Projects / Orbit Checkout / Board")
	board_crumbs.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	board_crumbs.Typography = theme.UITextStyleCaption
	board_main.AddChild(board_crumbs)
	board_head := inputs.NewContainer("board-head")
	catalog.ApplyVariant(board_head, "Container", "Plain")
	board_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	board_head.SetLayoutCrossAlign(core.AlignCenter)
	board_title := inputs.NewLabel("board-title", "Sprint 14 board")
	board_title.Typography = theme.UITextStyleTitle
	board_head.AddChild(board_title)
	board_sprint := inputs.NewChip("board-sprint", "5 days left")
	catalog.ApplyVariant(board_sprint, "Chip", "Outlined")
	board_sprint.Icon = "schedule"
	board_head.AddChild(board_sprint)
	board_count := inputs.NewLabel("board-count", "18 issues")
	board_count.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	board_count.Typography = theme.UITextStyleCaption
	board_head.AddChild(board_count)
	board_head_spacer := inputs.NewSpacer("board-head-spacer")
	board_head.AddChild(board_head_spacer)
	board_complete := inputs.NewButton("board-complete", "Complete sprint")
	catalog.ApplyVariant(board_complete, "Button", "Outlined")
	board_complete.SetIconName("check")
	board_head.AddChild(board_complete)
	board_main.AddChild(board_head)
	board_kanban := inputs.NewKanban("board-kanban")
	board_kanban.SetStretch(1, 1)
	board_main.AddChild(board_kanban)
	board_body.AddChild(board_main)
	issueBoard.AddChild(board_body)

	// Wires
	board_kanban.SubscribeCardActivated(func(v string) { issueBoard.selectCard(v) })
	board_create.SubscribeClicked(func() { issueBoard.createCard() })
	board_notify.SubscribeClicked(func() { issueBoard.readNotifications() })
	board_complete.SubscribeClicked(func() { issueBoard.completeSprint() })

	// Data
	issueBoard.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var IssueBoardNavDataset = models.Dataset{
	Name:       "nav",
	Target:     "board-nav",
	SourceFunc: &models.FuncSource{Recv: "IssueBoard", Name: "NavSource"},
}

var IssueBoardKanbanDataset = models.Dataset{
	Name:       "kanban",
	Target:     "board-kanban",
	SourceFunc: &models.FuncSource{Recv: "IssueBoard", Name: "CardsSource"},
	Board:      &models.BoardSpec{TitleField: "title", BadgeField: "badge", LabelsField: "labels", AssigneesField: "assignees", ColumnField: "status"},
	BoardLanes: []models.BoardLane{{Key: "todo", Title: "To Do", WipLimit: 8}, {Key: "doing", Title: "In Progress", WipLimit: 4}, {Key: "review", Title: "In Review", WipLimit: 3}, {Key: "done", Title: "Done"}},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (issueBoard *IssueBoard) bindData() {
	board_nav, _ := core.FindByID(issueBoard, "board-nav").(*inputs.Tree)
	board_kanban, _ := core.FindByID(issueBoard, "board-kanban").(*inputs.Kanban)

	// board-nav ← IssueBoardNavDataset
	board_nav.SetSource(issueBoard.NavSource())

	// board-kanban ← IssueBoardKanbanDataset
	board_kanbanMapping := inputs.KanbanCardMapping{TitleField: "title", BadgeField: "badge", LabelsField: "labels", AssigneesField: "assignees", ColumnField: "status"}
	board_kanban.SetCardMapping(board_kanbanMapping)
	board_kanban.SetColumns([]inputs.KanbanColumn{{Key: "todo", Title: "To Do", WipLimit: 8}, {Key: "doing", Title: "In Progress", WipLimit: 4}, {Key: "review", Title: "In Review", WipLimit: 3}, {Key: "done", Title: "Done"}})
	board_kanbanCards := gqlsource.NewKanbanAdapter(issueBoard.CardsSource(), board_kanbanMapping)
	board_kanban.SetSource(board_kanbanCards)
	board_kanban.OnUpdate = board_kanbanCards.Poll
}
