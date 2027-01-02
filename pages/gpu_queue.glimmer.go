// Edit this file visually:
//
//	GARNISH_OPEN=pages/gpu_queue.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (gpuQueue *GpuQueue) Build() {
	gpuQueue.SetLayout(layout.NewVerticalLayout(0))
	gpu_page := inputs.NewContainer("gpu-page")
	catalog.ApplyVariant(gpu_page, "Container", "Plain")
	gpu_page.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	gpu_page.SetStretch(1, 1)
	gpu_header := inputs.NewContainer("gpu-header")
	catalog.ApplyVariant(gpu_header, "Container", "Plain")
	gpu_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	gpu_title := inputs.NewLabel("gpu-title", "GPU queue")
	gpu_title.Typography = theme.UITextStyleHeadline
	gpu_header.AddChild(gpu_title)
	gpu_paused_chip := inputs.NewChip("gpu-paused-chip", "0 parked")
	catalog.ApplyVariant(gpu_paused_chip, "Chip", "Filled")
	gpu_paused_chip.SetVisible(false)
	gpu_paused_chip.Color = inputs.WidgetColorInfo
	gpu_header.AddChild(gpu_paused_chip)
	gpu_new_rule := inputs.NewButton("gpu-new-rule", "New rule")
	catalog.ApplyVariant(gpu_new_rule, "Button", "Outlined")
	gpu_header.AddChild(gpu_new_rule)
	gpu_reload := inputs.NewButton("gpu-reload", "")
	catalog.ApplyVariant(gpu_reload, "Button", "Icon")
	gpu_reload.SetIconName("refresh")
	gpu_reload.SetTooltip("Reload")
	gpu_header.AddChild(gpu_reload)
	gpu_status := inputs.NewLabel("gpu-status", "")
	gpu_status.Typography = theme.UITextStyleCaption
	gpu_status.SetStretch(1, 0)
	gpu_header.AddChild(gpu_status)
	gpu_page.AddChild(gpu_header)
	gpu_banner := inputs.NewNotificationList("gpu-banner")
	catalog.ApplyVariant(gpu_banner, "NotificationList", "Stack")
	gpu_banner.MaxVisible = 1
	gpu_banner.Open = false
	gpu_page.AddChild(gpu_banner)
	gpu_charts := inputs.NewContainer("gpu-charts")
	catalog.ApplyVariant(gpu_charts, "Container", "Outlined")
	gpu_charts.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.ScreenMarginUnits)))
	gpu_charts.SetFixedSize(0, 160)
	gpu_charts.SetStretch(1, 0)
	gpu_chart_util := charts.NewChart("gpu-chart-util")
	catalog.ApplyVariant(gpu_chart_util, "Chart", "TimeSeries")
	gpu_chart_util.Title = "GPU utilization %"
	gpu_chart_util.SetFixedSize(0, 128)
	gpu_chart_util.SetStretch(1, 0)
	gpu_charts.AddChild(gpu_chart_util)
	gpu_chart_mem := charts.NewChart("gpu-chart-mem")
	catalog.ApplyVariant(gpu_chart_mem, "Chart", "TimeSeries")
	gpu_chart_mem.Title = "GPU memory %"
	gpu_chart_mem.SetFixedSize(0, 128)
	gpu_chart_mem.SetStretch(1, 0)
	gpu_charts.AddChild(gpu_chart_mem)
	gpu_chart_spill := charts.NewChart("gpu-chart-spill")
	catalog.ApplyVariant(gpu_chart_spill, "Chart", "TimeSeries")
	gpu_chart_spill.Title = "GPU spillover MB"
	gpu_chart_spill.SetFixedSize(0, 128)
	gpu_chart_spill.SetStretch(1, 0)
	gpu_charts.AddChild(gpu_chart_spill)
	gpu_page.AddChild(gpu_charts)
	gpu_split := inputs.NewSplitter("gpu-split", inputs.SplitterVertical)
	gpu_split.Ratio = 0.7
	gpu_split.SetStretch(1, 1)
	gpu_tree := inputs.NewTree("gpu-tree")
	catalog.ApplyVariant(gpu_tree, "Tree", "Table")
	gpu_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Job", Resizable: true}, inputs.TreeColumn{Title: "Kind", Resizable: true}, inputs.TreeColumn{Title: "Tier", Resizable: true}, inputs.TreeColumn{Title: "Skill", Resizable: true}, inputs.TreeColumn{Title: "Wait/Elapsed", Resizable: true}, inputs.TreeColumn{Title: "Fits", Resizable: true}})
	gpu_tree.HideRoot = true
	gpu_tree.OverflowY = inputs.OverflowAuto
	gpu_tree.SetStretch(1, 1)
	gpu_split.AddChild(gpu_tree)
	gpu_detail := inputs.NewTabView("gpu-detail")
	gpu_job_detail := inputs.NewContainer("gpu-job-detail")
	catalog.ApplyVariant(gpu_job_detail, "Container", "Plain")
	gpu_job_detail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	gpu_job_title := inputs.NewLabel("gpu-job-title", "Select a job, a card or a rule.")
	gpu_job_title.Typography = theme.UITextStyleSubtitle
	gpu_job_title.Wrap = true
	gpu_job_detail.AddChild(gpu_job_title)
	gpu_job_facts := inputs.NewLabel("gpu-job-facts", "")
	gpu_job_facts.Wrap = true
	gpu_job_detail.AddChild(gpu_job_facts)
	gpu_fits_table := inputs.NewTree("gpu-fits-table")
	catalog.ApplyVariant(gpu_fits_table, "Tree", "Table")
	gpu_fits_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Resource", Resizable: true}, inputs.TreeColumn{Title: "Fits", Resizable: true}, inputs.TreeColumn{Title: "Why", Resizable: true}})
	gpu_fits_table.HideRoot = true
	gpu_fits_table.OverflowY = inputs.OverflowAuto
	gpu_fits_table.SetStretch(1, 1)
	gpu_job_detail.AddChild(gpu_fits_table)
	gpu_ticket_link := inputs.NewLink("gpu-ticket-link", "Open ticket")
	gpu_ticket_link.SetVisible(false)
	gpu_job_detail.AddChild(gpu_ticket_link)
	gpu_detail.AddTab("Job", gpu_job_detail)
	gpu_card_detail := inputs.NewContainer("gpu-card-detail")
	catalog.ApplyVariant(gpu_card_detail, "Container", "Plain")
	gpu_card_detail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	gpu_card_title := inputs.NewLabel("gpu-card-title", "")
	gpu_card_title.Typography = theme.UITextStyleSubtitle
	gpu_card_title.Wrap = true
	gpu_card_detail.AddChild(gpu_card_title)
	gpu_card_facts := inputs.NewLabel("gpu-card-facts", "")
	gpu_card_facts.Wrap = true
	gpu_card_detail.AddChild(gpu_card_facts)
	gpu_card_spark := charts.NewChart("gpu-card-spark")
	catalog.ApplyVariant(gpu_card_spark, "Chart", "Sparkline")
	gpu_card_spark.Title = "Utilization %"
	gpu_card_spark.SetFixedSize(0, 80)
	gpu_card_spark.SetStretch(1, 0)
	gpu_card_detail.AddChild(gpu_card_spark)
	gpu_card_spark_mem := charts.NewChart("gpu-card-spark-mem")
	catalog.ApplyVariant(gpu_card_spark_mem, "Chart", "Sparkline")
	gpu_card_spark_mem.Title = "Memory %"
	gpu_card_spark_mem.SetFixedSize(0, 80)
	gpu_card_spark_mem.SetStretch(1, 0)
	gpu_card_detail.AddChild(gpu_card_spark_mem)
	gpu_card_spark_temp := charts.NewChart("gpu-card-spark-temp")
	catalog.ApplyVariant(gpu_card_spark_temp, "Chart", "Sparkline")
	gpu_card_spark_temp.Title = "Temperature C"
	gpu_card_spark_temp.SetFixedSize(0, 80)
	gpu_card_spark_temp.SetStretch(1, 0)
	gpu_card_detail.AddChild(gpu_card_spark_temp)
	gpu_detail.AddTab("Card", gpu_card_detail)
	gpu_rule_card := newGpuRuleForm()
	gpu_detail.AddTab("Rule", gpu_rule_card)
	gpu_split.AddChild(gpu_detail)
	gpu_page.AddChild(gpu_split)
	gpuQueue.AddChild(gpu_page)
}

// Binding ledger, in design_build's format. The page's sources are not
// omni tables: mci serves one gpu.queue reply (app/gpuqueue.Fetch) and
// gpu_queue.go fills the widgets below from it on every poll, so no
// models.Dataset exists to carry these.
//
//   - gpu-paused-chip: bind "text" to gpuQueue.pausedCount (the reply carries no paused count; the chip shows the parked count)
//   - gpu-tree: bind "rows" to gpuQueue.queued.label (resources, groups and job rows, rendered by renderTree)
//   - gpu-job-detail: bind "text" to gpuQueue.queued.script (the reply carries no spec; the pane shows the job's own columns and rule)
//   - gpu-fits-table: bind "rows" to gpuQueue.fits.why (the selected job's fits, one row per resource)
//   - gpu-ticket-link: bind "text" to gpuQueue.queued.ticketId (derived from a bug:<id>:<state> job key)
//   - gpu-card-detail: bind "text" to gpuQueue.resources.name (the selected card's inventory and sparklines)
