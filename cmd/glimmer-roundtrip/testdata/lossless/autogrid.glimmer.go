package testdata

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

type AutoGrid struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (autoGrid *AutoGrid) Build() {
	autoGrid.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	header := inputs.NewContainer("header")
	header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	autoGrid.AddChild(header)
	kpi_grid := inputs.NewContainer("kpi_grid")
	kpi_grid.SetLayout(layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), theme.Active().Tokens.Space(4), theme.Active().Tokens.Space(4)))
	kpi_1 := inputs.NewCard("kpi_1")
	catalog.ApplyVariant(kpi_1, "Card", "Outlined")
	kpi_grid.AddChild(kpi_1)
	kpi_2 := inputs.NewCard("kpi_2")
	catalog.ApplyVariant(kpi_2, "Card", "Outlined")
	kpi_2.SetGridSpan(2)
	kpi_grid.AddChild(kpi_2)
	kpi_3 := inputs.NewCard("kpi_3")
	catalog.ApplyVariant(kpi_3, "Card", "Outlined")
	kpi_grid.AddChild(kpi_3)
	kpi_4 := inputs.NewCard("kpi_4")
	catalog.ApplyVariant(kpi_4, "Card", "Outlined")
	kpi_grid.AddChild(kpi_4)
	kpi_5 := inputs.NewCard("kpi_5")
	catalog.ApplyVariant(kpi_5, "Card", "Outlined")
	kpi_grid.AddChild(kpi_5)
	kpi_6 := inputs.NewCard("kpi_6")
	catalog.ApplyVariant(kpi_6, "Card", "Outlined")
	kpi_grid.AddChild(kpi_6)
	chart := inputs.NewCard("chart")
	catalog.ApplyVariant(chart, "Card", "Outlined")
	chart.SetGridSpan(core.SpanFull)
	kpi_grid.AddChild(chart)
	table := inputs.NewCard("table")
	catalog.ApplyVariant(table, "Card", "Outlined")
	table.SetGridSpan(core.SpanFull)
	kpi_grid.AddChild(table)
	autoGrid.AddChild(kpi_grid)
	fixed_grid := inputs.NewContainer("fixed_grid")
	fixed_grid.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(2), theme.Active().Tokens.Space(2)))
	autoGrid.AddChild(fixed_grid)
}
