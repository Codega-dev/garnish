package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (pluginConfig *PluginConfig) Build() {
	catalog.ApplyVariant(pluginConfig, "Container", "Plain")
	pluginConfig.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	empty := inputs.NewLabel(pluginConfig.ID()+"-empty", "This plugin exposes no configurable values.")
	empty.Typography = theme.UITextStyleCaption
	pluginConfig.AddChild(empty)
	offline := inputs.NewLabel(pluginConfig.ID()+"-offline", "Plugin offline — cached values, read-only.")
	offline.Typography = theme.UITextStyleCaption
	pluginConfig.AddChild(offline)
	grid := inputs.NewPropertyGrid(pluginConfig.ID() + "-grid")
	catalog.ApplyVariant(grid, "PropertyGrid", "Standard")
	grid.SetVisible(false)
	pluginConfig.AddChild(grid)
	status := inputs.NewLabel(pluginConfig.ID()+"-status", "")
	status.Typography = theme.UITextStyleCaption
	pluginConfig.AddChild(status)
	actions := inputs.NewContainer(pluginConfig.ID() + "-actions")
	catalog.ApplyVariant(actions, "Container", "Plain")
	actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	spacer := inputs.NewSpacer(pluginConfig.ID() + "-spacer")
	actions.AddChild(spacer)
	save := inputs.NewButton(pluginConfig.ID()+"-save", "Save")
	catalog.ApplyVariant(save, "Button", "Filled")
	actions.AddChild(save)
	pluginConfig.AddChild(actions)

	// Wires
	grid.SubscribeEdited(func(v inputs.PropertyEdited) { pluginConfig.onFieldEdited(v) })
}
