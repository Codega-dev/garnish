// Edit this file visually:
//
//	GARNISH_OPEN=pages/models.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"

	"example.com/garnish/cards"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (models *Models) Build() {
	models.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_alert := inputs.NewNotificationList("review-alert")
	catalog.ApplyVariant(review_alert, "NotificationList", "Stack")
	review_alert.MaxVisible = 1
	review_alert.Open = false
	models.AddChild(review_alert)
	review_header := inputs.NewContainer("review-header")
	review_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_set_label := inputs.NewLabel("review-set-label", "Set:")
	review_header.AddChild(review_set_label)
	review_set := inputs.NewComboBox("review-set", []string{"default"})
	review_set.SetLabel("Review Set")
	review_header.AddChild(review_set)
	review_filter_label := inputs.NewLabel("review-filter-label", "Filter:")
	review_header.AddChild(review_filter_label)
	review_filter := inputs.NewComboBox("review-filter", []string{"disputes", "verify-all", "decided"})
	review_filter.SetLabel("Review Filter")
	review_header.AddChild(review_filter)
	review_order_label := inputs.NewLabel("review-order-label", "Order:")
	review_header.AddChild(review_order_label)
	review_order := inputs.NewComboBox("review-order", []string{"widget", "operator"})
	review_order.SetLabel("Review Order")
	review_header.AddChild(review_order)
	review_progress := inputs.NewLabel("review-progress", "nothing loaded")
	review_header.AddChild(review_progress)
	review_reload := inputs.NewButton("review-reload", "")
	catalog.ApplyVariant(review_reload, "Button", "Icon")
	review_reload.SetIconName("refresh")
	review_reload.SetTooltip("Reload")
	review_header.AddChild(review_reload)
	review_source := inputs.NewComboBox("review-source", []string{"visual", "claims"})
	review_source.SetLabel("Review Source")
	review_header.AddChild(review_source)
	review_claim_set := inputs.NewComboBox("review-claim-set", []string{""})
	review_claim_set.SetVisible(false)
	review_header.AddChild(review_claim_set)
	review_claim_mode := inputs.NewComboBox("review-claim-mode", []string{"misfits", "all", "agree"})
	review_claim_mode.SetVisible(false)
	review_header.AddChild(review_claim_mode)
	models.AddChild(review_header)
	review_tabs := inputs.NewTabView("review-tabs")
	review_tabs.SetStretch(1, 1)
	models_labels := inputs.NewContainer("models-labels")
	models_labels.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	models_labels.SetStretch(1, 1)
	models_dataset_desc := inputs.NewLabel("models-dataset-desc", "Dataset description loads with the set.")
	models_dataset_desc.Wrap = true
	models_labels.AddChild(models_dataset_desc)
	models_coverage_slot := core.NewBaseWidget("models-coverage-slot")
	models_coverage_slot.SetLayout(layout.NewVerticalLayout(0))
	models_coverage_slot.SetFixedSize(0, 200)
	review_coverage := inputs.NewContainer("review-coverage")
	review_coverage.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_coverage.OverflowY = inputs.OverflowAuto
	review_coverage.SetStretch(1, 1)
	review_coverage_legend := inputs.NewLabel("review-coverage-legend", "What the columns mean — rows: labelled pairs from this bucket · share: that count as a percentage of the set, the coverage number · real / false-positive: pairs carrying each stored label; a bucket missing a class cannot exercise it · oracle agrees: share where the oracle verdict matches the stored label; low means the labels here are wrong or the oracle cannot handle this material — the queue is where you find out which.")
	review_coverage_legend.Wrap = true
	review_coverage.AddChild(review_coverage_legend)
	review_coverage_op_title := inputs.NewLabel("review-coverage-op-title", "By operator")
	review_coverage.AddChild(review_coverage_op_title)
	review_coverage_op := inputs.NewTree("review-coverage-op")
	review_coverage_op.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Bucket"}, inputs.TreeColumn{Title: "Rows"}, inputs.TreeColumn{Title: "Share"}, inputs.TreeColumn{Title: "Real"}, inputs.TreeColumn{Title: "False-positive"}, inputs.TreeColumn{Title: "Oracle agrees"}})
	review_coverage_op.SetVisible(false)
	review_coverage_op.OverflowY = inputs.OverflowAuto
	review_coverage.AddChild(review_coverage_op)
	review_coverage_widget_title := inputs.NewLabel("review-coverage-widget-title", "By widget")
	review_coverage.AddChild(review_coverage_widget_title)
	review_coverage_widget := inputs.NewTree("review-coverage-widget")
	review_coverage_widget.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Bucket"}, inputs.TreeColumn{Title: "Rows"}, inputs.TreeColumn{Title: "Share"}, inputs.TreeColumn{Title: "Real"}, inputs.TreeColumn{Title: "False-positive"}, inputs.TreeColumn{Title: "Oracle agrees"}})
	review_coverage_widget.SetVisible(false)
	review_coverage_widget.OverflowY = inputs.OverflowAuto
	review_coverage.AddChild(review_coverage_widget)
	models_coverage_slot.AddChild(review_coverage)
	models_labels.AddChild(models_coverage_slot)
	models_labels_strata_title := inputs.NewLabel("models-labels-strata-title", "Labels per strata — counts with the misfit share (rows the oracle disagrees with)")
	models_labels_strata_title.Wrap = true
	models_labels.AddChild(models_labels_strata_title)
	models_labels_strata := inputs.NewTree("models-labels-strata")
	models_labels_strata.OverflowY = inputs.OverflowAuto
	models_labels.AddChild(models_labels_strata)
	models_queue_slot := core.NewBaseWidget("models-queue-slot")
	models_queue_slot.SetLayout(layout.NewVerticalLayout(0))
	models_queue_slot.SetStretch(1, 1)
	models_labels.AddChild(models_queue_slot)
	review_tabs.AddTab("Labels", models_labels)
	models_runs := inputs.NewContainer("models-runs")
	models_runs.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	models_runs.SetStretch(1, 1)
	models_arch_title := inputs.NewLabel("models-arch-title", "Architectures — what can train, and on which datasets")
	models_arch_title.Wrap = true
	models_runs.AddChild(models_arch_title)
	models_arch_tree := inputs.NewTree("models-arch-tree")
	models_arch_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Architecture"}, inputs.TreeColumn{Title: "Datasets"}, inputs.TreeColumn{Title: "Queued"}})
	models_arch_tree.OverflowY = inputs.OverflowAuto
	models_arch_tree.SetFixedSize(0, 200)
	models_runs.AddChild(models_arch_tree)
	models_pick_row := inputs.NewContainer("models-pick-row")
	models_pick_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	models_pick_row.SetVisible(false)
	models_pick_label := inputs.NewLabel("models-pick-label", "Dataset:")
	models_pick_row.AddChild(models_pick_label)
	models_dataset_picker := inputs.NewComboBox("models-dataset-picker", []string{})
	models_pick_row.AddChild(models_dataset_picker)
	models_dataset_add := inputs.NewButton("models-dataset-add", "Add to run")
	catalog.ApplyVariant(models_dataset_add, "Button", "Outlined")
	models_pick_row.AddChild(models_dataset_add)
	models_runs.AddChild(models_pick_row)
	models_composition := inputs.NewLabel("models-composition", "No datasets staged — pick an architecture and a dataset.")
	models_composition.Wrap = true
	models_runs.AddChild(models_composition)
	models_train := inputs.NewButton("models-train", "Queue training")
	catalog.ApplyVariant(models_train, "Button", "Filled")
	models_runs.AddChild(models_train)
	review_tabs.AddTab("Runs", models_runs)
	models_holdout := core.NewBaseWidget("models-holdout")
	models_holdout.SetLayout(layout.NewVerticalLayout(0))
	models_holdout.SetStretch(1, 1)
	// Near-white ground: the grid is frameless, so the page shows straight
	// through it — this keeps the matrix on white instead of the app
	// ground. SurfaceHighest is the ramp's near-white top (not a hardcoded
	// #FFF), so dark themes still resolve sanely.
	review_strata := inputs.NewContainer("review-strata")
	review_strata.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_strata.Fill = theme.ColorValue{Token: "SurfaceHighest"}
	review_strata.OverflowY = inputs.OverflowAuto
	review_strata.SetStretch(1, 1)
	review_strata_legend := inputs.NewTree("review-strata-legend")
	catalog.ApplyVariant(review_strata_legend, "Tree", "Strata")
	review_strata_legend.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{}, inputs.TreeColumn{}, inputs.TreeColumn{}, inputs.TreeColumn{}})
	review_strata_legend.SetVisible(false)
	review_strata_legend.SuppressHeader = true
	review_strata_legend.Selection = selection.None
	review_strata_legend.SetStretch(1, 0)
	review_strata.AddChild(review_strata_legend)
	review_strata_controls := inputs.NewContainer("review-strata-controls")
	review_strata_controls.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_strata_controls.Fill = theme.ColorValue{Token: "SurfaceHighest"}
	review_strata_rows_label := inputs.NewLabel("review-strata-rows-label", "Rows:")
	review_strata_controls.AddChild(review_strata_rows_label)
	review_strata_rows := inputs.NewComboBox("review-strata-rows", []string{"operator", "lens"})
	review_strata_controls.AddChild(review_strata_rows)
	review_strata_cols_label := inputs.NewLabel("review-strata-cols-label", "Cols:")
	review_strata_controls.AddChild(review_strata_cols_label)
	review_strata_cols := inputs.NewComboBox("review-strata-cols", []string{"lens", "operator"})
	review_strata_controls.AddChild(review_strata_cols)
	review_strata_floor_label := inputs.NewLabel("review-strata-floor-label", "Floor:")
	review_strata_controls.AddChild(review_strata_floor_label)
	review_strata_floor := inputs.NewNumberInput("review-strata-floor")
	review_strata_floor.SetValue(30)
	review_strata_controls.AddChild(review_strata_floor)
	review_strata_ceiling_label := inputs.NewLabel("review-strata-ceiling-label", "Ceiling:")
	review_strata_controls.AddChild(review_strata_ceiling_label)
	review_strata_ceiling := inputs.NewNumberInput("review-strata-ceiling")
	review_strata_ceiling.SetValue(300)
	review_strata_controls.AddChild(review_strata_ceiling)
	review_strata.AddChild(review_strata_controls)
	review_strata_balance := inputs.NewLabel("review-strata-balance", "")
	review_strata_balance.Wrap = true
	review_strata.AddChild(review_strata_balance)
	review_strata_grid := inputs.NewTree("review-strata-grid")
	catalog.ApplyVariant(review_strata_grid, "Tree", "Strata")
	review_strata_grid.SetVisible(false)
	review_strata_grid.OverflowY = inputs.OverflowAuto
	review_strata.AddChild(review_strata_grid)
	review_strata_summary := inputs.NewLabel("review-strata-summary", "")
	review_strata_summary.Wrap = true
	review_strata.AddChild(review_strata_summary)
	models_holdout.AddChild(review_strata)
	review_tabs.AddTab("Holdout", models_holdout)
	Container1 := inputs.NewContainer("Container1")
	Container1.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_split := inputs.NewSplitter("review-split", inputs.SplitterVertical)
	review_split.Ratio = 0.32
	review_left := inputs.NewContainer("review-left")
	review_left.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_queue := inputs.NewTree("review-queue")
	review_queue.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Widget"}, inputs.TreeColumn{Title: "Verdict"}, inputs.TreeColumn{Title: "Oracle"}})
	review_queue.OverflowY = inputs.OverflowAuto
	review_queue.SetStretch(1, 1)
	review_left.AddChild(review_queue)
	review_split.AddChild(review_left)
	review_card := cards.NewReviewPanel()
	review_split.AddChild(review_card)
	Container1.AddChild(review_split)
	review_tabs.AddTab("Review", Container1)
	models.AddChild(review_tabs)
	review_restart_confirm := dialogs.NewDialog("review-restart-confirm")
	review_restart_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_restart_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	review_restart_status := inputs.NewLabel("review-restart-status", "")
	review_restart_status.Wrap = true
	review_restart_confirm.AddChild(review_restart_status)
	review_restart_actions := inputs.NewContainer("review-restart-actions")
	review_restart_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_restart_actions.SetLayoutCrossAlign(core.AlignEnd)
	review_restart_spacer := inputs.NewSpacer("review-restart-spacer")
	review_restart_actions.AddChild(review_restart_spacer)
	review_restart_later := inputs.NewButton("review-restart-later", "Later")
	catalog.ApplyVariant(review_restart_later, "Button", "Text")
	review_restart_actions.AddChild(review_restart_later)
	review_restart_now := inputs.NewButton("review-restart-now", "Restart now")
	catalog.ApplyVariant(review_restart_now, "Button", "Filled")
	review_restart_actions.AddChild(review_restart_now)
	review_restart_confirm.AddChild(review_restart_actions)
	models.AddChild(review_restart_confirm)

	// Wires
	review_restart_later.SubscribeClicked(func() { models.restartLater() })
	review_restart_now.SubscribeClicked(func() { models.restartNow() })
}
