package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (chartBindPanel *ChartBindPanel) Build() {
	chartBindPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ChartWindowPrompt := inputs.NewLabel("ChartWindowPrompt", "Over what window, at what resolution?")
	ChartWindowPrompt.Typography = theme.UITextStyleTitle
	chartBindPanel.AddChild(ChartWindowPrompt)
	ChartWindowRow := inputs.NewContainer("ChartWindowRow")
	ChartWindowRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ChartRange := inputs.NewComboBox("ChartRange", []string{})
	ChartRange.SetLabel("Time range")
	ChartWindowRow.AddChild(ChartRange)
	ChartBucket := inputs.NewComboBox("ChartBucket", []string{})
	ChartBucket.SetLabel("Bucket")
	ChartWindowRow.AddChild(ChartBucket)
	chartBindPanel.AddChild(ChartWindowRow)
	ChartStatsHeader := inputs.NewLabel("ChartStatsHeader", "Per bucket")
	ChartStatsHeader.Typography = theme.UITextStyleOverline
	chartBindPanel.AddChild(ChartStatsHeader)
	ChartAggsRow := inputs.NewContainer("ChartAggsRow")
	catalog.ApplyVariant(ChartAggsRow, "Container", "Plain")
	ChartAggsRow.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitTight), theme.Active().Tokens.Space(theme.GapUnitTight)))
	ChartAggAvg := inputs.NewCheckbox("ChartAggAvg", []string{"avg"})
	ChartAggsRow.AddChild(ChartAggAvg)
	ChartAggSum := inputs.NewCheckbox("ChartAggSum", []string{"sum"})
	ChartAggsRow.AddChild(ChartAggSum)
	ChartAggMin := inputs.NewCheckbox("ChartAggMin", []string{"min"})
	ChartAggsRow.AddChild(ChartAggMin)
	ChartAggMax := inputs.NewCheckbox("ChartAggMax", []string{"max"})
	ChartAggsRow.AddChild(ChartAggMax)
	ChartAggCount := inputs.NewCheckbox("ChartAggCount", []string{"count"})
	ChartAggsRow.AddChild(ChartAggCount)
	ChartAggStddev := inputs.NewCheckbox("ChartAggStddev", []string{"stddev"})
	ChartAggsRow.AddChild(ChartAggStddev)
	ChartAggFirst := inputs.NewCheckbox("ChartAggFirst", []string{"first"})
	ChartAggsRow.AddChild(ChartAggFirst)
	ChartAggLast := inputs.NewCheckbox("ChartAggLast", []string{"last"})
	ChartAggsRow.AddChild(ChartAggLast)
	chartBindPanel.AddChild(ChartAggsRow)
	ChartAggsHelp := inputs.NewLabel("ChartAggsHelp", "")
	ChartAggsHelp.Typography = theme.UITextStyleCaption
	ChartAggsHelp.Wrap = true
	chartBindPanel.AddChild(ChartAggsHelp)
	ChartSplitRow := inputs.NewContainer("ChartSplitRow")
	ChartSplitRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ChartGroup := inputs.NewComboBox("ChartGroup", []string{})
	ChartGroup.Clearable = true
	ChartGroup.SetLabel("Split into series by")
	ChartGroup.SetPlaceholder("One series")
	ChartSplitRow.AddChild(ChartGroup)
	ChartFill := inputs.NewComboBox("ChartFill", []string{})
	ChartFill.SetLabel("Gaps")
	ChartSplitRow.AddChild(ChartFill)
	ChartFormat := inputs.NewComboBox("ChartFormat", []string{})
	ChartFormat.Clearable = true
	ChartFormat.SetLabel("Format")
	ChartFormat.SetPlaceholder("None")
	ChartSplitRow.AddChild(ChartFormat)
	ChartDecimals := inputs.NewComboBox("ChartDecimals", []string{"0", "1", "2", "3", "4"})
	ChartDecimals.SetLabel("Decimals")
	ChartSplitRow.AddChild(ChartDecimals)
	chartBindPanel.AddChild(ChartSplitRow)
	ChartPlotPrompt := inputs.NewLabel("ChartPlotPrompt", "Which column plays which role?")
	ChartPlotPrompt.Typography = theme.UITextStyleTitle
	chartBindPanel.AddChild(ChartPlotPrompt)
	ChartChannelsHead := inputs.NewContainer("ChartChannelsHead")
	catalog.ApplyVariant(ChartChannelsHead, "Container", "Plain")
	ChartChannelsHead.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ChartChannelsHead.SetLayoutCrossAlign(core.AlignCenter)
	ChartChannelsHeader := inputs.NewLabel("ChartChannelsHeader", "Columns the query returns")
	ChartChannelsHeader.Typography = theme.UITextStyleOverline
	ChartChannelsHead.AddChild(ChartChannelsHeader)
	ChartChannelsHeadSpacer := inputs.NewSpacer("ChartChannelsHeadSpacer")
	ChartChannelsHead.AddChild(ChartChannelsHeadSpacer)
	ChartChannelsHint := inputs.NewLabel("ChartChannelsHint", "each column drives one visual role")
	ChartChannelsHint.Typography = theme.UITextStyleCaption
	ChartChannelsHead.AddChild(ChartChannelsHint)
	chartBindPanel.AddChild(ChartChannelsHead)
	ChartChannels := inputs.NewTree("ChartChannels")
	ChartChannels.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Column", MinWidth: 110, Field: "column"}, inputs.TreeColumn{Title: "Type", Sizing: inputs.ColumnFixed, Width: 78, Field: "kind", ValueStyle: inputs.ValueStyleChip}, inputs.TreeColumn{Title: "Role", MinWidth: 130, Field: "role", Editor: inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"Not plotted", "Position (x)", "Value (y)", "Split by", "Interval low", "Interval high", "Spread", "Sample count"}}}})
	ChartChannels.SetVisible(false)
	ChartChannels.SuppressHierarchy = true
	ChartChannels.HideRoot = true
	ChartChannels.FlatHeader = true
	ChartChannels.SetStretch(1, 1)
	chartBindPanel.AddChild(ChartChannels)
	ChartMarkHeader := inputs.NewLabel("ChartMarkHeader", "How to draw it")
	ChartMarkHeader.Typography = theme.UITextStyleOverline
	chartBindPanel.AddChild(ChartMarkHeader)
	ChartMarkRow := inputs.NewContainer("ChartMarkRow")
	ChartMarkRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ChartMark := inputs.NewComboBox("ChartMark", []string{})
	ChartMark.SetLabel("Mark")
	ChartMarkRow.AddChild(ChartMark)
	ChartStroke := inputs.NewComboBox("ChartStroke", []string{})
	ChartStroke.SetLabel("Line")
	ChartMarkRow.AddChild(ChartStroke)
	ChartUncertainty := inputs.NewComboBox("ChartUncertainty", []string{})
	ChartUncertainty.SetLabel("Uncertainty")
	ChartMarkRow.AddChild(ChartUncertainty)
	ChartLevel := inputs.NewComboBox("ChartLevel", []string{})
	ChartLevel.SetLabel("Level")
	ChartMarkRow.AddChild(ChartLevel)
	ChartGoal := inputs.NewTextInput("ChartGoal")
	ChartGoal.SetLabel("Value")
	ChartGoal.SetPlaceholder("none")
	ChartGoal.SetStretch(1, 0)
	ChartMarkRow.AddChild(ChartGoal)
	chartBindPanel.AddChild(ChartMarkRow)
	ChartPlotHelp := inputs.NewLabel("ChartPlotHelp", "")
	ChartPlotHelp.Typography = theme.UITextStyleCaption
	ChartPlotHelp.Wrap = true
	chartBindPanel.AddChild(ChartPlotHelp)

	// Wires
	ChartRange.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onRangeChanged(v) })
	ChartBucket.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onBucketChanged(v) })
	ChartGroup.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onGroupChanged(v) })
	ChartFill.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onFillChanged(v) })
	ChartFormat.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onFormatChanged(v) })
	ChartDecimals.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onDecimalsChanged(v) })
	ChartMark.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onMarkChanged(v) })
	ChartStroke.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onStrokeChanged(v) })
	ChartUncertainty.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onUncertaintyChanged(v) })
	ChartLevel.SubscribeChanged(func(v inputs.ComboChangeEvent) { chartBindPanel.onLevelChanged(v) })
}
