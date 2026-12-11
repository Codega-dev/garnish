package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (pluginEnableForm *PluginEnableForm) Build() {
	pluginEnableForm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_enable_info := inputs.NewLabel("plugin-enable-info", "")
	plugin_enable_info.Wrap = true
	pluginEnableForm.AddChild(plugin_enable_info)
	plugin_enable_group_picker := inputs.NewComboBox("plugin-enable-group-picker", []string{})
	plugin_enable_group_picker.SetVisible(false)
	plugin_enable_group_picker.SetLabel("Group")
	plugin_enable_group_picker.SetPlaceholder("Choose a group")
	plugin_enable_group_picker.SetStretch(1, 0)
	pluginEnableForm.AddChild(plugin_enable_group_picker)
	plugin_enable_failure := inputs.NewNotice("plugin-enable-failure", "")
	plugin_enable_failure.SetVisible(false)
	plugin_enable_failure.SetSeverity(inputs.NoticeError)
	pluginEnableForm.AddChild(plugin_enable_failure)
}
