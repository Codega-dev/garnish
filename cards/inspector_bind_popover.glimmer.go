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
func (inspectorBindPopover *InspectorBindPopover) Build() {
	inspectorBindPopover.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_bind_hint := inputs.NewLabel("ip-bind-hint", "")
	ip_bind_hint.SetVisible(false)
	ip_bind_hint.Typography = theme.UITextStyleCaption
	ip_bind_hint.Wrap = true
	inspectorBindPopover.AddChild(ip_bind_hint)
	ip_bind_text := inputs.NewComboBox("ip-bind-text", []string{})
	ip_bind_text.SetVisible(false)
	ip_bind_text.SetComboVariant(inputs.ComboFreeSolo)
	inspectorBindPopover.AddChild(ip_bind_text)
	ip_bind_icon := inputs.NewComboBox("ip-bind-icon", []string{})
	ip_bind_icon.SetVisible(false)
	ip_bind_icon.SetComboVariant(inputs.ComboAutocomplete)
	inspectorBindPopover.AddChild(ip_bind_icon)
	ip_bind_bool := inputs.NewContainer("ip-bind-bool")
	catalog.ApplyVariant(ip_bind_bool, "Container", "Plain")
	ip_bind_bool.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_bind_bool.SetVisible(false)
	ip_bind_bool_static := inputs.NewCheckbox("ip-bind-bool-static", []string{""})
	ip_bind_bool.AddChild(ip_bind_bool_static)
	ip_bind_bool_pick := inputs.NewComboBox("ip-bind-bool-pick", []string{})
	ip_bind_bool_pick.SetComboVariant(inputs.ComboAutocomplete)
	ip_bind_bool_pick.SetStretch(1, 0)
	ip_bind_bool.AddChild(ip_bind_bool_pick)
	inspectorBindPopover.AddChild(ip_bind_bool)
	ip_bind_int := inputs.NewContainer("ip-bind-int")
	catalog.ApplyVariant(ip_bind_int, "Container", "Plain")
	ip_bind_int.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_bind_int.SetVisible(false)
	ip_bind_int_static := inputs.NewTextInput("ip-bind-int-static")
	ip_bind_int_static.SetSize(theme.TextInputSizeSmall)
	ip_bind_int.AddChild(ip_bind_int_static)
	ip_bind_int_pick := inputs.NewComboBox("ip-bind-int-pick", []string{})
	ip_bind_int_pick.SetComboVariant(inputs.ComboAutocomplete)
	ip_bind_int_pick.SetStretch(1, 0)
	ip_bind_int.AddChild(ip_bind_int_pick)
	inspectorBindPopover.AddChild(ip_bind_int)

	// Wires
	ip_bind_text.SubscribeChanged(func(v inputs.ComboChangeEvent) { inspectorBindPopover.onTextPicked(v) })
	ip_bind_icon.SubscribeChanged(func(v inputs.ComboChangeEvent) { inspectorBindPopover.onIconPicked(v) })
	ip_bind_bool_static.SubscribeChanged(func(v []int) { inspectorBindPopover.onStaticChecked(v) })
	ip_bind_bool_pick.SubscribeChanged(func(v inputs.ComboChangeEvent) { inspectorBindPopover.onBoolPicked(v) })
	ip_bind_int_static.SubscribeChanged(func(v string) { inspectorBindPopover.onIntTyped(v) })
	ip_bind_int_pick.SubscribeChanged(func(v inputs.ComboChangeEvent) { inspectorBindPopover.onIntPicked(v) })
}
