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
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (training *Training) Build() {
	training.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training.SetStretch(1, 1)
	page := inputs.NewContainer("page")
	catalog.ApplyVariant(page, "Container", "Plain")
	page.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.ScreenMarginUnits)))
	page.OverflowY = inputs.OverflowAuto
	page.SetStretch(1, 1)
	header := inputs.NewContainer("header")
	catalog.ApplyVariant(header, "Container", "Plain")
	header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	page_title := inputs.NewLabel("page-title", "Training")
	page_title.SetSelectable(true)
	page_title.Typography = theme.UITextStyleHeadline
	header.AddChild(page_title)
	new_run := inputs.NewButton("new-run", "New run")
	catalog.ApplyVariant(new_run, "Button", "Filled")
	header.AddChild(new_run)
	reload := inputs.NewButton("reload", "")
	catalog.ApplyVariant(reload, "Button", "Icon")
	reload.SetIconName("refresh")
	reload.SetTooltip("Reload")
	header.AddChild(reload)
	page.AddChild(header)
	status_banner := inputs.NewNotificationList("status-banner")
	catalog.ApplyVariant(status_banner, "NotificationList", "Stack")
	status_banner.MaxVisible = 1
	status_banner.Open = false
	page.AddChild(status_banner)
	runs_table := inputs.NewTree("runs-table")
	catalog.ApplyVariant(runs_table, "Tree", "Table")
	runs_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Title", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Dataset", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Base", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "State", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Baseline → Tuned", Resizable: true, CellType: "Label"}, inputs.TreeColumn{Title: "Worst class", Resizable: true, CellType: "Label"}, inputs.TreeColumn{Title: "Misfits open", Resizable: true, CellType: "Label"}, inputs.TreeColumn{Title: "Filed", Resizable: true, Sortable: true}})
	runs_table.OverflowY = inputs.OverflowAuto
	runs_table.StickyHeader = true
	page.AddChild(runs_table)
	run_head := inputs.NewContainer("run-head")
	catalog.ApplyVariant(run_head, "Container", "Plain")
	run_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	run_title := inputs.NewLabel("run-title", "")
	run_title.SetSelectable(true)
	run_title.Typography = theme.UITextStyleSubtitle
	run_head.AddChild(run_title)
	chip_dataset := inputs.NewChip("chip-dataset", "")
	catalog.ApplyVariant(chip_dataset, "Chip", "Outlined")
	run_head.AddChild(chip_dataset)
	chip_base := inputs.NewChip("chip-base", "")
	catalog.ApplyVariant(chip_base, "Chip", "Outlined")
	run_head.AddChild(chip_base)
	chip_outdir := inputs.NewChip("chip-outdir", "")
	catalog.ApplyVariant(chip_outdir, "Chip", "Outlined")
	run_head.AddChild(chip_outdir)
	chip_floor := inputs.NewChip("chip-floor", "")
	catalog.ApplyVariant(chip_floor, "Chip", "Outlined")
	run_head.AddChild(chip_floor)
	chip_state := inputs.NewChip("chip-state", "")
	catalog.ApplyVariant(chip_state, "Chip", "Filled")
	chip_state.Color = inputs.WidgetColorPrimary
	run_head.AddChild(chip_state)
	open_ticket := inputs.NewLink("open-ticket", "Open ticket")
	run_head.AddChild(open_ticket)
	page.AddChild(run_head)
	stage_tabs := inputs.NewStepper("stage-tabs")
	catalog.ApplyVariant(stage_tabs, "Stepper", "Vertical")
	stage_tabs.SetStretch(1, 0)
	step_spec := inputs.NewContainer("step-spec")
	step_spec.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_spec := cards.NewTrainingSpec()
	step_spec.AddChild(training_spec)
	stage_tabs.AddStep("Spec", step_spec)
	stage_tabs.SetStepKey(0, "spec")
	step_planning := inputs.NewContainer("step-planning")
	step_planning.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_planning := cards.NewTrainingPlanning()
	step_planning.AddChild(training_planning)
	stage_tabs.AddStep("Planning", step_planning)
	stage_tabs.SetStepKey(1, "planning")
	step_generating := inputs.NewContainer("step-generating")
	step_generating.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_generating := cards.NewTrainingGenerating()
	step_generating.AddChild(training_generating)
	stage_tabs.AddStep("Generating", step_generating)
	stage_tabs.SetStepKey(2, "generating")
	step_holdout := inputs.NewContainer("step-holdout")
	step_holdout.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_holdout := cards.NewTrainingHoldout()
	step_holdout.AddChild(training_holdout)
	stage_tabs.AddStep("Holdout", step_holdout)
	stage_tabs.SetStepKey(3, "holdout")
	step_baseline := inputs.NewContainer("step-baseline")
	step_baseline.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_baseline := cards.NewTrainingBaseline()
	step_baseline.AddChild(training_baseline)
	stage_tabs.AddStep("Baseline", step_baseline)
	stage_tabs.SetStepKey(4, "baseline")
	step_budget := inputs.NewContainer("step-budget")
	step_budget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_budget := cards.NewTrainingBudget()
	step_budget.AddChild(training_budget)
	stage_tabs.AddStep("Budget", step_budget)
	stage_tabs.SetStepKey(5, "budget")
	step_training := inputs.NewContainer("step-training")
	step_training.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_training := cards.NewTrainingTraining()
	step_training.AddChild(training_training)
	stage_tabs.AddStep("Training", step_training)
	stage_tabs.SetStepKey(6, "training")
	step_mining := inputs.NewContainer("step-mining")
	step_mining.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_mining := cards.NewTrainingMining()
	step_mining.AddChild(training_mining)
	stage_tabs.AddStep("Mining", step_mining)
	stage_tabs.SetStepKey(7, "mining")
	step_misfits := inputs.NewContainer("step-misfits")
	step_misfits.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_misfits := cards.NewTrainingMisfits()
	step_misfits.AddChild(training_misfits)
	stage_tabs.AddStep("Misfits", step_misfits)
	stage_tabs.SetStepKey(8, "misfits")
	step_comparing := inputs.NewContainer("step-comparing")
	step_comparing.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_comparing := cards.NewTrainingComparing()
	step_comparing.AddChild(training_comparing)
	stage_tabs.AddStep("Comparing", step_comparing)
	stage_tabs.SetStepKey(9, "comparing")
	step_adopting := inputs.NewContainer("step-adopting")
	step_adopting.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_adopting := cards.NewTrainingAdopting()
	step_adopting.AddChild(training_adopting)
	stage_tabs.AddStep("Adopting", step_adopting)
	stage_tabs.SetStepKey(10, "adopting")
	step_done := inputs.NewContainer("step-done")
	step_done.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_done := cards.NewTrainingDone()
	step_done.AddChild(training_done)
	stage_tabs.AddStep("Done", step_done)
	stage_tabs.SetStepKey(11, "done")
	step_withdrawn := inputs.NewContainer("step-withdrawn")
	step_withdrawn.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	training_withdrawn := cards.NewTrainingWithdrawn()
	step_withdrawn.AddChild(training_withdrawn)
	stage_tabs.AddStep("Withdrawn", step_withdrawn)
	stage_tabs.SetStepKey(12, "withdrawn")
	page.AddChild(stage_tabs)
	gpu_strip := inputs.NewContainer("gpu-strip")
	catalog.ApplyVariant(gpu_strip, "Container", "Outlined")
	gpu_strip.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	gpu_cards := inputs.NewContainer("gpu-cards")
	catalog.ApplyVariant(gpu_cards, "Container", "Plain")
	gpu_cards.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	gpu_cards.SetVisible(false)
	training_gpu_card := inputs.NewContainer("training-gpu-card")
	catalog.ApplyVariant(training_gpu_card, "Container", "Plain")
	training_gpu_card.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	training_gpu_name := inputs.NewLabel("training-gpu-name", "")
	training_gpu_name.SetSelectable(true)
	training_gpu_card.AddChild(training_gpu_name)
	training_gpu_skill := inputs.NewLabel("training-gpu-skill", "")
	training_gpu_skill.SetSelectable(true)
	training_gpu_skill.Typography = theme.UITextStyleCaption
	training_gpu_card.AddChild(training_gpu_skill)
	training_gpu_util := inputs.NewProgressBar("training-gpu-util")
	training_gpu_card.AddChild(training_gpu_util)
	gpu_cards.AddChild(training_gpu_card)
	gpu_strip.AddChild(gpu_cards)
	gpu_none := inputs.NewLabel("gpu-none", "Reading GPUs…")
	gpu_none.SetSelectable(true)
	gpu_strip.AddChild(gpu_none)
	gpu_queue := inputs.NewLink("gpu-queue", "GPU queue")
	gpu_strip.AddChild(gpu_queue)
	page.AddChild(gpu_strip)
	training.AddChild(page)

	// Data
	training.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var TrainingRunsTableDataset = models.Dataset{
	Name:   "runsTable",
	Target: "runs-table",
	Op:     ops.TableQuery{Field: "sftTrainings"},
	OrderBy: []models.OrderClause{
		{Field: "createdAt", Dir: models.Desc},
	},
	Columns: []models.ColumnBinding{{Field: "title"}, {Field: "dataset"}, {Field: "base"}, {Field: "state.name"}, {Field: "", Func: &models.FuncCall{Func: "runScoreSpan", Args: []string{"baselineScore", "tunedScore"}}}, {Field: "", Func: &models.FuncCall{Func: "runDash", Args: []string{"worstClass"}}}, {Field: "", Func: &models.FuncCall{Func: "runDash", Args: []string{"misfitsOpen"}}}, {Field: "createdAt"}},
}

// TrainingGpuCardsDataset stamps the GPU strip: one plain card per GPU row
// of Training.GPURows(), binding the row's title, resident skill and
// utilization to the card's designed name label, skill label and bar.
var TrainingGpuCardsDataset = models.Dataset{
	Name:       "gpu_cards",
	Target:     "gpu-cards",
	SourceFunc: &models.FuncSource{Recv: "Training", Name: "GPURows"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "training-gpu-name", Column: "title", Field: "Text"},
		{Target: "training-gpu-skill", Column: "skill", Field: "Text"},
		{Target: "training-gpu-util", Column: "util", Field: "Value"},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (training *Training) bindData() {
	cfg := appsettings.Load()
	ctx, cancel := context.WithCancel(context.Background())
	training.AddUnmountCancel(cancel)

	gpu_cards, _ := core.FindByID(training, "gpu-cards").(*inputs.Container)
	runs_table, _ := core.FindByID(training, "runs-table").(*inputs.Tree)

	// runs-table ← TrainingRunsTableDataset
	runsTableSrc := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), TrainingRunsTableDataset, gqlsource.FieldsFromColumns(runs_table.Columns(), TrainingRunsTableDataset.Fields()))
	runsTableSrc.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	runsTableSrc.SetAuthFailFn(authstate.Fail)
	runs_table.SetSource(runsTableSrc)
	if !runs_table.Designer.InDesigner {
		runs_table.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Training/runs-table"))
	}
	runsTableBinding := databinding.Bind(databinding.Config{Source: runsTableSrc, Filters: nil})
	runs_table.SubscribeReload(runsTableBinding.Refresh)
	runs_table.SubscribeUpdate(runsTableBinding.Poll)
	runsTableColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{
		0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "sftTrainings", Field: "title"},
		1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "sftTrainings", Field: "dataset"},
		2: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "sftTrainings", Field: "base"},
		7: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "sftTrainings", Field: "createdAt"},
	})
	runs_table.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if runsTableColumnOptions.Overflow(col) {
			return nil
		}
		opts := runsTableColumnOptions.FilterOptions(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go runsTableColumnOptions.PrefetchWhen(context.Background(), runsTableSrc.Activated())
	runs_table.Designer.CellFromType = func(n *inputs.TreeNode, col int, typeName string) core.Widget {
		switch col {
		case 4:
			return inputs.NewLabel(runs_table.ID()+"-func4-"+string(runs_table.RowKeyOf(n)), runScoreSpan(databinding.AsString(gqlsource.RecordValue(n.Record, "baselineScore")), databinding.AsString(gqlsource.RecordValue(n.Record, "tunedScore"))))
		case 5:
			return inputs.NewLabel(runs_table.ID()+"-func5-"+string(runs_table.RowKeyOf(n)), runDash(databinding.AsString(gqlsource.RecordValue(n.Record, "worstClass"))))
		case 6:
			return inputs.NewLabel(runs_table.ID()+"-func6-"+string(runs_table.RowKeyOf(n)), runDash(databinding.AsString(gqlsource.RecordValue(n.Record, "misfitsOpen"))))
		}
		return nil
	}
	runs_table.OnAppear = func() { runsTableSrc.Activate() }
	go runsTableSrc.Watch(ctx)

	// gpu-cards ← TrainingGpuCardsDataset
	gpu_cards.SetSource(training.GPURows(), func() (core.Widget, func(data.Row)) {
		training_gpu_card := inputs.NewContainer("training-gpu-card")
		catalog.ApplyVariant(training_gpu_card, "Container", "Plain")
		training_gpu_card.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		training_gpu_name := inputs.NewLabel("training-gpu-name", "")
		training_gpu_name.SetSelectable(true)
		training_gpu_card.AddChild(training_gpu_name)
		training_gpu_skill := inputs.NewLabel("training-gpu-skill", "")
		training_gpu_skill.SetSelectable(true)
		training_gpu_skill.Typography = theme.UITextStyleCaption
		training_gpu_card.AddChild(training_gpu_skill)
		training_gpu_util := inputs.NewProgressBar("training-gpu-util")
		training_gpu_card.AddChild(training_gpu_util)
		return training_gpu_card, func(r data.Row) {
			databinding.SetWidgetField(training_gpu_name, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "title")))
			databinding.SetWidgetField(training_gpu_skill, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "skill")))
			databinding.SetWidgetField(training_gpu_util, "ProgressBar", "Value", databinding.AsFloat(gqlsource.RecordValue(r.Record, "util")))
		}
	})
}
