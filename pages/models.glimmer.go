// Edit this file visually:
//
//	GARNISH_OPEN=pages/models.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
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
}
