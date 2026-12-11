package testdata

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

type ModelledShapes struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (modelledShapes *ModelledShapes) Build() {
	modelledShapes.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	table := inputs.NewTable("table")
	table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Status", Field: "status", CellTemplate: &inputs.CellTemplate{Widget: "Chip", Props: map[string]string{"Label": "status"}}}, inputs.TreeColumn{Title: "Kind", Field: "kind", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "page", Icon: "description"}}}})
	modelledShapes.AddChild(table)
	chip := inputs.NewChip("chip", "Active")
	modelledShapes.AddChild(chip)
	fab := inputs.NewFAB("fab", "")
	fab.SetLabel("Compose")
	fab.SetIconName("edit")
	modelledShapes.AddChild(fab)
	tip := inputs.NewToolTip("tip", "")
	tip.Text = "Hello tip"
	modelledShapes.AddChild(tip)
	btn := inputs.NewButton("btn", "Actions")
	btn.EndIconName = "arrow_drop_down"
	btn.Menu = []menus.MenuItem{{Label: "A", OnClick: func() {}}}
	modelledShapes.AddChild(btn)
	bar := inputs.NewProgressBar("bar")
	bar.SetValue(0.4)
	modelledShapes.AddChild(bar)
	badge := inputs.NewBadge("badge")
	badge.Variant = inputs.BadgeCount
	badge.SetCount(5)
	modelledShapes.AddChild(badge)
	check := inputs.NewCheckbox("check", []string{"Agree"})
	check.Selected = map[int]bool{0: true}
	modelledShapes.AddChild(check)
	pad := inputs.NewContainer("pad")
	pad.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(5), Top: 0, Right: theme.Active().Tokens.Space(5), Bottom: 0}})
	modelledShapes.AddChild(pad)
}
