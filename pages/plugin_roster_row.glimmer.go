package pages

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
//
// Children take receiver-id ids (id+"-line", id+"-dot", …); the roster
// item template stamps the row and applyRosterRow binds each delivery.
func (pluginRosterRow *PluginRosterRow) Build() {
	pluginRosterRow.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	line := inputs.NewContainer(pluginRosterRow.ID() + "-line")
	line.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	line.SetLayoutCrossAlign(core.AlignCenter)
	dot := inputs.NewLabel(pluginRosterRow.ID()+"-dot", "")
	dot.IconTint = true
	line.AddChild(dot)
	pick := inputs.NewButton(pluginRosterRow.ID()+"-pick", "")
	catalog.ApplyVariant(pick, "Button", "Text")
	line.AddChild(pick)
	spacer := inputs.NewSpacer(pluginRosterRow.ID() + "-spacer")
	line.AddChild(spacer)
	mem := inputs.NewLabel(pluginRosterRow.ID()+"-mem", "—")
	mem.Typography = theme.UITextStyleCaption
	line.AddChild(mem)
	pluginRosterRow.AddChild(line)
	sub := inputs.NewLabel(pluginRosterRow.ID()+"-sub", "")
	sub.Typography = theme.UITextStyleCaption
	pluginRosterRow.AddChild(sub)
}
