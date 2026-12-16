package issuetracker

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (issueDetail *IssueDetail) Build() {
	issueDetail.SetLayout(layout.NewVerticalLayout(0))
	issue_topbar := inputs.NewContainer("issue-topbar")
	catalog.ApplyVariant(issue_topbar, "Container", "Filled")
	issue_topbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_topbar.SetLayoutCrossAlign(core.AlignCenter)
	issue_topbar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(1)}})
	issue_brand := inputs.NewLabel("issue-brand", "Orbit")
	issue_brand.Typography = theme.UITextStyleTitle
	issue_brand.IconName = "hub"
	issue_topbar.AddChild(issue_brand)
	issue_topbar_spacer := inputs.NewSpacer("issue-topbar-spacer")
	issue_topbar.AddChild(issue_topbar_spacer)
	issue_create := inputs.NewButton("issue-create", "Create")
	catalog.ApplyVariant(issue_create, "Button", "Filled")
	issue_create.SetIconName("add")
	issue_topbar.AddChild(issue_create)
	issue_notify := inputs.NewButton("issue-notify", "Notifications")
	catalog.ApplyVariant(issue_notify, "Button", "Text")
	issue_notify.SetIconName("notifications")
	issue_topbar.AddChild(issue_notify)
	issue_notify_count := inputs.NewBadge("issue-notify-count")
	catalog.ApplyVariant(issue_notify_count, "Badge", "Count")
	issue_notify_count.SetCount(3)
	issue_topbar.AddChild(issue_notify_count)
	issue_me := inputs.NewAvatar("issue-me", "")
	catalog.ApplyVariant(issue_me, "Avatar", "Circular")
	issue_me.SetLabel("DW")
	issue_me.SetSize(32)
	issue_topbar.AddChild(issue_me)
	issueDetail.AddChild(issue_topbar)
	issue_body := inputs.NewContainer("issue-body")
	catalog.ApplyVariant(issue_body, "Container", "Plain")
	issue_body.SetLayout(layout.NewHorizontalLayout(0))
	issue_body.SetStretch(1, 1)
	issue_sidebar := inputs.NewContainer("issue-sidebar")
	catalog.ApplyVariant(issue_sidebar, "Container", "Filled")
	issue_sidebar.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	issue_sidebar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(2), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(2), Bottom: theme.Active().Tokens.Space(2)}})
	issue_sidebar.SetFixedSize(240, 0)
	issue_project := inputs.NewContainer("issue-project")
	catalog.ApplyVariant(issue_project, "Container", "Plain")
	issue_project.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_project.SetLayoutCrossAlign(core.AlignCenter)
	issue_project.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(2), Top: 0, Right: theme.Active().Tokens.Space(2), Bottom: theme.Active().Tokens.Space(2)}})
	issue_project_avatar := inputs.NewAvatar("issue-project-avatar", "")
	catalog.ApplyVariant(issue_project_avatar, "Avatar", "Rounded")
	issue_project_avatar.SetLabel("OR")
	issue_project_avatar.SetSize(40)
	issue_project.AddChild(issue_project_avatar)
	issue_project_text := inputs.NewContainer("issue-project-text")
	catalog.ApplyVariant(issue_project_text, "Container", "Plain")
	issue_project_text.SetLayout(layout.NewVerticalLayout(0))
	issue_project_name := inputs.NewLabel("issue-project-name", "Orbit Checkout")
	issue_project_name.Typography = theme.UITextStyleSubtitle
	issue_project_text.AddChild(issue_project_name)
	issue_project_kind := inputs.NewLabel("issue-project-kind", "Software project")
	issue_project_kind.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_project_kind.Typography = theme.UITextStyleCaption
	issue_project_text.AddChild(issue_project_kind)
	issue_project.AddChild(issue_project_text)
	issue_sidebar.AddChild(issue_project)
	issue_nav := inputs.NewList("issue-nav")
	catalog.ApplyVariant(issue_nav, "Tree", "List")
	issue_nav.OverflowY = inputs.OverflowAuto
	issue_nav.MinimalChrome = true
	issue_nav.SetStretch(1, 1)
	issue_sidebar.AddChild(issue_nav)
	issue_body.AddChild(issue_sidebar)
	issue_main := inputs.NewContainer("issue-main")
	catalog.ApplyVariant(issue_main, "Container", "Plain")
	issue_main.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	issue_main.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(6), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(6), Bottom: 0}})
	issue_main.SetStretch(1, 1)
	issue_crumbs := inputs.NewLabel("issue-crumbs", "Projects / Orbit Checkout / ORB-120 / ORB-142")
	issue_crumbs.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_crumbs.Typography = theme.UITextStyleCaption
	issue_main.AddChild(issue_crumbs)
	issue_title_row := inputs.NewContainer("issue-title-row")
	catalog.ApplyVariant(issue_title_row, "Container", "Plain")
	issue_title_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_title_row.SetLayoutCrossAlign(core.AlignCenter)
	issue_key := inputs.NewChip("issue-key", "ORB-142")
	catalog.ApplyVariant(issue_key, "Chip", "Outlined")
	issue_key.Icon = "task"
	issue_title_row.AddChild(issue_key)
	issue_title := inputs.NewTextInput("issue-title")
	catalog.ApplyVariant(issue_title, "TextInput", "Bare")
	issue_title.SetText("Promo code is rejected at checkout for returning customers")
	issue_title.SetStretch(1, 0)
	issue_title_row.AddChild(issue_title)
	issue_main.AddChild(issue_title_row)
	issue_actions := inputs.NewContainer("issue-actions")
	catalog.ApplyVariant(issue_actions, "Container", "Plain")
	issue_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	issue_actions.SetLayoutCrossAlign(core.AlignCenter)
	issue_add_child := inputs.NewButton("issue-add-child", "Add child issue")
	catalog.ApplyVariant(issue_add_child, "Button", "Outlined")
	issue_add_child.SetIconName("add")
	issue_actions.AddChild(issue_add_child)
	issue_status := inputs.NewComboBox("issue-status", []string{"To Do", "In Progress", "In Review", "Done"})
	catalog.ApplyVariant(issue_status, "ComboBox", "Filled")
	issue_status.SetValue("In Progress")
	issue_status.SetFixedSize(160, 0)
	issue_actions.AddChild(issue_status)
	issue_watching := inputs.NewChip("issue-watching", "Watching")
	catalog.ApplyVariant(issue_watching, "Chip", "Outlined")
	issue_watching.SetVisible(false)
	issue_watching.Icon = "visibility"
	issue_actions.AddChild(issue_watching)
	issue_actions_spacer := inputs.NewSpacer("issue-actions-spacer")
	issue_actions.AddChild(issue_actions_spacer)
	issue_more := inputs.NewButton("issue-more", "")
	catalog.ApplyVariant(issue_more, "Button", "Icon")
	issue_more.SetIconName("more_vert")
	issue_more.Menu = []menus.MenuItem{{Label: "Watch", IconName: "visibility"}, {Label: "Mark as done", IconName: "check_circle"}}
	issue_more.SetTooltip("More actions")
	issue_actions.AddChild(issue_more)
	issue_main.AddChild(issue_actions)
	issue_columns := inputs.NewContainer("issue-columns")
	catalog.ApplyVariant(issue_columns, "Container", "Plain")
	issue_columns.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(4)))
	issue_columns.SetStretch(1, 1)
	issue_left := inputs.NewContainer("issue-left")
	catalog.ApplyVariant(issue_left, "Container", "Plain")
	issue_left.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	issue_left.OverflowY = inputs.OverflowAuto
	issue_left.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: 0, Right: theme.Active().Tokens.Space(2), Bottom: theme.Active().Tokens.Space(4)}})
	issue_left.SetStretch(1, 1)
	issue_desc := inputs.NewContainer("issue-desc")
	catalog.ApplyVariant(issue_desc, "Container", "Plain")
	issue_desc.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	issue_desc_title := inputs.NewLabel("issue-desc-title", "Description")
	issue_desc_title.Typography = theme.UITextStyleSubtitle
	issue_desc.AddChild(issue_desc_title)
	issue_desc_editor := editors.NewEditor("issue-desc-editor", nil)
	catalog.ApplyVariant(issue_desc_editor, "Editor", "Markdown Document")
	issue_desc_editor.SetSource("**Steps to reproduce**\n\n1. Sign in as a returning customer\n2. Add any item to the cart\n3. Apply promo code SPRING24 and continue to payment\n\n**Expected**\n\nThe discount is applied and the total updates.\n\n**Actual**\n\nThe code is rejected with a generic error and the cart total is unchanged. New customers are not affected.")
	issue_desc_editor.SetFixedSize(0, 400)
	issue_desc.AddChild(issue_desc_editor)
	issue_left.AddChild(issue_desc)
	issue_children := inputs.NewContainer("issue-children")
	catalog.ApplyVariant(issue_children, "Container", "Plain")
	issue_children.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	issue_children_head := inputs.NewContainer("issue-children-head")
	catalog.ApplyVariant(issue_children_head, "Container", "Plain")
	issue_children_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	issue_children_head.SetLayoutCrossAlign(core.AlignCenter)
	issue_children_title := inputs.NewLabel("issue-children-title", "Child issues")
	issue_children_title.Typography = theme.UITextStyleSubtitle
	issue_children_head.AddChild(issue_children_title)
	issue_children_progress := inputs.NewProgressBar("issue-children-progress")
	catalog.ApplyVariant(issue_children_progress, "ProgressBar", "Linear")
	issue_children_progress.SetValue(0.43)
	issue_children_progress.SetFixedSize(160, 0)
	issue_children_head.AddChild(issue_children_progress)
	issue_children_done := inputs.NewLabel("issue-children-done", "3 of 7 done")
	issue_children_done.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_children_done.Typography = theme.UITextStyleCaption
	issue_children_head.AddChild(issue_children_done)
	issue_children.AddChild(issue_children_head)
	issue_children_table := inputs.NewTable("issue-children-table")
	issue_children_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Key", Field: "key"}, inputs.TreeColumn{Title: "Summary", Field: "summary"}, inputs.TreeColumn{Title: "Priority", Field: "priority", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "High", Icon: "arrow_upward", Color: theme.ColorValue{Token: "Error"}}, inputs.ValueIcon{Value: "Medium", Icon: "remove", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "Low", Icon: "arrow_downward", Color: theme.ColorValue{Token: "Primary"}}}}, inputs.TreeColumn{Title: "Assignee", Field: "assignee"}, inputs.TreeColumn{Title: "Status", Field: "status", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "Done", Icon: "check_circle", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "In Progress", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Primary"}}, inputs.ValueIcon{Value: "To Do", Icon: "fiber_manual_record", Color: theme.ColorValue{Token: "Outline"}}}}})
	issue_children_table.OverflowX = inputs.OverflowAuto
	issue_children_table.SetStretch(1, 0)
	issue_children.AddChild(issue_children_table)
	issue_left.AddChild(issue_children)
	issue_activity := inputs.NewContainer("issue-activity")
	catalog.ApplyVariant(issue_activity, "Container", "Plain")
	issue_activity.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	issue_activity_title := inputs.NewLabel("issue-activity-title", "Activity")
	issue_activity_title.Typography = theme.UITextStyleSubtitle
	issue_activity.AddChild(issue_activity_title)
	issue_activity_tabs := inputs.NewTabView("issue-activity-tabs")
	catalog.ApplyVariant(issue_activity_tabs, "TabView", "Standard")
	issue_activity_tabs.SetStretch(1, 0)
	issue_all := inputs.NewDiscussion("issue-all")
	issue_all.OverflowY = inputs.OverflowVisible
	issue_all.SetStretch(1, 0)
	issue_activity_tabs.AddTab("All", issue_all)
	issue_comments := inputs.NewDiscussion("issue-comments")
	issue_comments.OverflowY = inputs.OverflowVisible
	issue_comments.SetStretch(1, 0)
	issue_activity_tabs.AddTab("Comments", issue_comments)
	issue_history := inputs.NewTimeline("issue-history")
	catalog.ApplyVariant(issue_history, "Timeline", "Compact")
	issue_activity_tabs.AddTab("History", issue_history)
	issue_worklog := inputs.NewTable("issue-worklog")
	issue_worklog.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Who", Field: "who"}, inputs.TreeColumn{Title: "Logged", Field: "logged"}, inputs.TreeColumn{Title: "Date", CellType: "date", Field: "date"}, inputs.TreeColumn{Title: "Note", Field: "note"}})
	issue_worklog.SetStretch(1, 0)
	issue_activity_tabs.AddTab("Work log", issue_worklog)
	issue_activity.AddChild(issue_activity_tabs)
	issue_left.AddChild(issue_activity)
	issue_columns.AddChild(issue_left)
	issue_right := inputs.NewContainer("issue-right")
	catalog.ApplyVariant(issue_right, "Container", "Plain")
	issue_right.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	issue_right.SetFixedSize(340, 0)
	issue_details := inputs.NewAccordion("issue-details", "Details")
	catalog.ApplyVariant(issue_details, "Accordion", "Rounded")
	issue_details.SetExpanded(true)
	issue_details.SetFixedSize(340, 0)
	issue_fields := inputs.NewContainer("issue-fields")
	catalog.ApplyVariant(issue_fields, "Container", "Plain")
	issue_fields.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	issue_fields.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(1), Right: 0, Bottom: theme.Active().Tokens.Space(1)}})
	issue_f_assignee := inputs.NewContainer("issue-f-assignee")
	catalog.ApplyVariant(issue_f_assignee, "Container", "Plain")
	issue_f_assignee.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_assignee.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_assignee_label := inputs.NewLabel("issue-f-assignee-label", "Assignee")
	issue_f_assignee_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_assignee_label.Typography = theme.UITextStyleCaption
	issue_f_assignee_label.SetFixedSize(112, 0)
	issue_f_assignee.AddChild(issue_f_assignee_label)
	issue_f_assignee_av := inputs.NewAvatar("issue-f-assignee-av", "")
	catalog.ApplyVariant(issue_f_assignee_av, "Avatar", "Circular")
	issue_f_assignee_av.SetLabel("DW")
	issue_f_assignee_av.SetSize(24)
	issue_f_assignee.AddChild(issue_f_assignee_av)
	issue_f_assignee_val := inputs.NewComboBox("issue-f-assignee-val", []string{"Dana Whitfield", "Marco Lenz", "Priya Shah", "Unassigned"})
	catalog.ApplyVariant(issue_f_assignee_val, "ComboBox", "Bare")
	issue_f_assignee_val.SetValue("Dana Whitfield")
	issue_f_assignee_val.SetStretch(1, 0)
	issue_f_assignee.AddChild(issue_f_assignee_val)
	issue_fields.AddChild(issue_f_assignee)
	issue_f_reporter := inputs.NewContainer("issue-f-reporter")
	catalog.ApplyVariant(issue_f_reporter, "Container", "Plain")
	issue_f_reporter.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_reporter.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_reporter_label := inputs.NewLabel("issue-f-reporter-label", "Reporter")
	issue_f_reporter_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_reporter_label.Typography = theme.UITextStyleCaption
	issue_f_reporter_label.SetFixedSize(112, 0)
	issue_f_reporter.AddChild(issue_f_reporter_label)
	issue_f_reporter_av := inputs.NewAvatar("issue-f-reporter-av", "")
	catalog.ApplyVariant(issue_f_reporter_av, "Avatar", "Circular")
	issue_f_reporter_av.SetLabel("AC")
	issue_f_reporter_av.SetSize(24)
	issue_f_reporter.AddChild(issue_f_reporter_av)
	issue_f_reporter_val := inputs.NewLabel("issue-f-reporter-val", "Alex Chen")
	issue_f_reporter.AddChild(issue_f_reporter_val)
	issue_fields.AddChild(issue_f_reporter)
	issue_f_labels := inputs.NewContainer("issue-f-labels")
	catalog.ApplyVariant(issue_f_labels, "Container", "Plain")
	issue_f_labels.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_labels.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_labels_label := inputs.NewLabel("issue-f-labels-label", "Labels")
	issue_f_labels_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_labels_label.Typography = theme.UITextStyleCaption
	issue_f_labels_label.SetFixedSize(112, 0)
	issue_f_labels.AddChild(issue_f_labels_label)
	issue_f_labels_val := inputs.NewContainer("issue-f-labels-val")
	catalog.ApplyVariant(issue_f_labels_val, "Container", "Plain")
	issue_f_labels_val.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(1), theme.Active().Tokens.Space(1)))
	issue_f_labels_val.SetStretch(1, 0)
	issue_lab_1 := inputs.NewChip("issue-lab-1", "checkout")
	catalog.ApplyVariant(issue_lab_1, "Chip", "Outlined")
	issue_f_labels_val.AddChild(issue_lab_1)
	issue_lab_2 := inputs.NewChip("issue-lab-2", "promo")
	catalog.ApplyVariant(issue_lab_2, "Chip", "Outlined")
	issue_f_labels_val.AddChild(issue_lab_2)
	issue_lab_3 := inputs.NewChip("issue-lab-3", "regression")
	catalog.ApplyVariant(issue_lab_3, "Chip", "Outlined")
	issue_f_labels_val.AddChild(issue_lab_3)
	issue_f_labels.AddChild(issue_f_labels_val)
	issue_fields.AddChild(issue_f_labels)
	issue_f_priority := inputs.NewContainer("issue-f-priority")
	catalog.ApplyVariant(issue_f_priority, "Container", "Plain")
	issue_f_priority.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_priority.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_priority_label := inputs.NewLabel("issue-f-priority-label", "Priority")
	issue_f_priority_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_priority_label.Typography = theme.UITextStyleCaption
	issue_f_priority_label.SetFixedSize(112, 0)
	issue_f_priority.AddChild(issue_f_priority_label)
	issue_f_priority_val := inputs.NewLabel("issue-f-priority-val", "High")
	issue_f_priority_val.TextColor = theme.ColorValue{Token: "Error"}
	issue_f_priority_val.IconName = "arrow_upward"
	issue_f_priority.AddChild(issue_f_priority_val)
	issue_fields.AddChild(issue_f_priority)
	issue_f_sprint := inputs.NewContainer("issue-f-sprint")
	catalog.ApplyVariant(issue_f_sprint, "Container", "Plain")
	issue_f_sprint.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_sprint.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_sprint_label := inputs.NewLabel("issue-f-sprint-label", "Sprint")
	issue_f_sprint_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_sprint_label.Typography = theme.UITextStyleCaption
	issue_f_sprint_label.SetFixedSize(112, 0)
	issue_f_sprint.AddChild(issue_f_sprint_label)
	issue_f_sprint_val := inputs.NewLabel("issue-f-sprint-val", "Sprint 14")
	issue_f_sprint.AddChild(issue_f_sprint_val)
	issue_fields.AddChild(issue_f_sprint)
	issue_f_points := inputs.NewContainer("issue-f-points")
	catalog.ApplyVariant(issue_f_points, "Container", "Plain")
	issue_f_points.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_points.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_points_label := inputs.NewLabel("issue-f-points-label", "Story points")
	issue_f_points_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_points_label.Typography = theme.UITextStyleCaption
	issue_f_points_label.SetFixedSize(112, 0)
	issue_f_points.AddChild(issue_f_points_label)
	issue_f_points_val := inputs.NewNumberInput("issue-f-points-val")
	catalog.ApplyVariant(issue_f_points_val, "NumberInput", "Bare")
	issue_f_points_val.SetValue(5)
	issue_f_points_val.SetFixedSize(96, 0)
	issue_f_points.AddChild(issue_f_points_val)
	issue_fields.AddChild(issue_f_points)
	issue_f_version := inputs.NewContainer("issue-f-version")
	catalog.ApplyVariant(issue_f_version, "Container", "Plain")
	issue_f_version.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_version.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_version_label := inputs.NewLabel("issue-f-version-label", "Fix version")
	issue_f_version_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_version_label.Typography = theme.UITextStyleCaption
	issue_f_version_label.SetFixedSize(112, 0)
	issue_f_version.AddChild(issue_f_version_label)
	issue_f_version_val := inputs.NewComboBox("issue-f-version-val", []string{"v2.3", "v2.4", "v2.5"})
	catalog.ApplyVariant(issue_f_version_val, "ComboBox", "Bare")
	issue_f_version_val.SetValue("v2.4")
	issue_f_version_val.SetStretch(1, 0)
	issue_f_version.AddChild(issue_f_version_val)
	issue_fields.AddChild(issue_f_version)
	issue_f_due := inputs.NewContainer("issue-f-due")
	catalog.ApplyVariant(issue_f_due, "Container", "Plain")
	issue_f_due.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_due.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_due_label := inputs.NewLabel("issue-f-due-label", "Due date")
	issue_f_due_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_due_label.Typography = theme.UITextStyleCaption
	issue_f_due_label.SetFixedSize(112, 0)
	issue_f_due.AddChild(issue_f_due_label)
	issue_f_due_val := inputs.NewLabel("issue-f-due-val", "Dec 4, 2026")
	issue_f_due.AddChild(issue_f_due_val)
	issue_fields.AddChild(issue_f_due)
	issue_f_created := inputs.NewContainer("issue-f-created")
	catalog.ApplyVariant(issue_f_created, "Container", "Plain")
	issue_f_created.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_created.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_created_label := inputs.NewLabel("issue-f-created-label", "Created")
	issue_f_created_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_created_label.Typography = theme.UITextStyleCaption
	issue_f_created_label.SetFixedSize(112, 0)
	issue_f_created.AddChild(issue_f_created_label)
	issue_f_created_val := inputs.NewLabel("issue-f-created-val", "Nov 2, 2026")
	issue_f_created.AddChild(issue_f_created_val)
	issue_fields.AddChild(issue_f_created)
	issue_f_updated := inputs.NewContainer("issue-f-updated")
	catalog.ApplyVariant(issue_f_updated, "Container", "Plain")
	issue_f_updated.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	issue_f_updated.SetLayoutCrossAlign(core.AlignCenter)
	issue_f_updated_label := inputs.NewLabel("issue-f-updated-label", "Updated")
	issue_f_updated_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	issue_f_updated_label.Typography = theme.UITextStyleCaption
	issue_f_updated_label.SetFixedSize(112, 0)
	issue_f_updated.AddChild(issue_f_updated_label)
	issue_f_updated_val := inputs.NewLabel("issue-f-updated-val", "2 hours ago")
	issue_f_updated.AddChild(issue_f_updated_val)
	issue_fields.AddChild(issue_f_updated)
	issue_details.AddChild(issue_fields)
	issue_right.AddChild(issue_details)
	issue_columns.AddChild(issue_right)
	issue_main.AddChild(issue_columns)
	issue_body.AddChild(issue_main)
	issueDetail.AddChild(issue_body)

	// Wires
	issue_children_table.SubscribeActivated(func(v inputs.RowActivated) { issueDetail.advanceChild(v) })
	issue_create.SubscribeClicked(func() { issueDetail.addChildIssue() })
	issue_add_child.SubscribeClicked(func() { issueDetail.addChildIssue() })
	issue_notify.SubscribeClicked(func() { issueDetail.readNotifications() })
	issue_status.SubscribeChanged(func(v inputs.ComboChangeEvent) { issueDetail.statusChanged(v) })

	// Data
	issueDetail.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var IssueDetailNavDataset = models.Dataset{
	Name:       "nav",
	Target:     "issue-nav",
	SourceFunc: &models.FuncSource{Recv: "IssueDetail", Name: "NavSource"},
}

var IssueDetailChildrentableDataset = models.Dataset{
	Name:       "childrentable",
	Target:     "issue-children-table",
	SourceFunc: &models.FuncSource{Recv: "IssueDetail", Name: "ChildrenSource"},
}

var IssueDetailAllactivityDataset = models.Dataset{
	Name:       "allactivity",
	Target:     "issue-all",
	SourceFunc: &models.FuncSource{Recv: "IssueDetail", Name: "AllSource"},
}

var IssueDetailCommentsactivityDataset = models.Dataset{
	Name:       "commentsactivity",
	Target:     "issue-comments",
	SourceFunc: &models.FuncSource{Recv: "IssueDetail", Name: "CommentsSource"},
}

var IssueDetailHistoryactivityDataset = models.Dataset{
	Name:       "historyactivity",
	Target:     "issue-history",
	SourceFunc: &models.FuncSource{Recv: "IssueDetail", Name: "HistorySource"},
}

var IssueDetailWorklogtableDataset = models.Dataset{
	Name:       "worklogtable",
	Target:     "issue-worklog",
	SourceFunc: &models.FuncSource{Recv: "IssueDetail", Name: "WorklogSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (issueDetail *IssueDetail) bindData() {
	issue_nav, _ := core.FindByID(issueDetail, "issue-nav").(*inputs.Tree)
	issue_children_table, _ := core.FindByID(issueDetail, "issue-children-table").(*inputs.Tree)
	issue_all, _ := core.FindByID(issueDetail, "issue-all").(*inputs.Discussion)
	issue_comments, _ := core.FindByID(issueDetail, "issue-comments").(*inputs.Discussion)
	issue_history, _ := core.FindByID(issueDetail, "issue-history").(*inputs.Timeline)
	issue_worklog, _ := core.FindByID(issueDetail, "issue-worklog").(*inputs.Tree)

	// issue-nav ← IssueDetailNavDataset
	issue_nav.SetSource(issueDetail.NavSource())

	// issue-children-table ← IssueDetailChildrentableDataset
	issue_children_table.SetSource(issueDetail.ChildrenSource())

	// issue-all ← IssueDetailAllactivityDataset
	issue_all.SetSource(issueDetail.AllSource())

	// issue-comments ← IssueDetailCommentsactivityDataset
	issue_comments.SetSource(issueDetail.CommentsSource())

	// issue-history ← IssueDetailHistoryactivityDataset
	issue_history.SetSource(issueDetail.HistorySource())

	// issue-worklog ← IssueDetailWorklogtableDataset
	issue_worklog.SetSource(issueDetail.WorklogSource())
}
