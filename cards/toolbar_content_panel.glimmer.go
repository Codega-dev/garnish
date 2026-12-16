package cards

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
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
func (toolbarContentPanel *ToolbarContentPanel) Build() {
	catalog.ApplyVariant(toolbarContentPanel, "Container", "Plain")
	toolbarContentPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ToolbarContentPrompt := inputs.NewLabel("ToolbarContentPrompt", "What is in the selected section?")
	ToolbarContentPrompt.Typography = theme.UITextStyleTitle
	toolbarContentPanel.AddChild(ToolbarContentPrompt)
	tb_content_empty := inputs.NewLabel("tb-content-empty", "Select a section in Sections to edit its content.")
	toolbarContentPanel.AddChild(tb_content_empty)
	tb_content_divider := inputs.NewLabel("tb-content-divider", "Dividers carry no content — reorder or delete them from Sections.")
	tb_content_divider.SetVisible(false)
	toolbarContentPanel.AddChild(tb_content_divider)
	tb_content_other := inputs.NewLabel("tb-content-other", "This section binds through its own Configure data wizard; fold policy lives in Sections.")
	tb_content_other.SetVisible(false)
	toolbarContentPanel.AddChild(tb_content_other)
	ToolbarMembersSection := inputs.NewContainer("ToolbarMembersSection")
	catalog.ApplyVariant(ToolbarMembersSection, "Container", "Plain")
	ToolbarMembersSection.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ToolbarMembersSection.SetVisible(false)
	ToolbarMembersHost := inputs.NewContainer("ToolbarMembersHost")
	ToolbarMembersHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	tb_member_row := inputs.NewContainer("tb-member-row")
	tb_member_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	tb_member_row.SetLayoutCrossAlign(core.AlignCenter)
	tb_member_idx := inputs.NewLabel("tb-member-idx", "0")
	tb_member_row.AddChild(tb_member_idx)
	tb_member_label := inputs.NewTextInput("tb-member-label")
	tb_member_label.SetLabel("Label")
	tb_member_row.AddChild(tb_member_label)
	tb_member_icon := inputs.NewTextInput("tb-member-icon")
	tb_member_icon.SetLabel("Icon")
	tb_member_row.AddChild(tb_member_icon)
	tb_member_del := inputs.NewButton("tb-member-del", "")
	catalog.ApplyVariant(tb_member_del, "Button", "Close")
	tb_member_del.SetIconName("close")
	tb_member_del.SetTooltip("Remove")
	tb_member_row.AddChild(tb_member_del)
	ToolbarMembersHost.AddChild(tb_member_row)
	ToolbarMembersSection.AddChild(ToolbarMembersHost)
	tb_member_add := inputs.NewButton("tb-member-add", "Add button")
	catalog.ApplyVariant(tb_member_add, "Button", "Text")
	ToolbarMembersSection.AddChild(tb_member_add)
	toolbarContentPanel.AddChild(ToolbarMembersSection)
	ToolbarOptionsSection := inputs.NewContainer("ToolbarOptionsSection")
	catalog.ApplyVariant(ToolbarOptionsSection, "Container", "Plain")
	ToolbarOptionsSection.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ToolbarOptionsSection.SetVisible(false)
	ToolbarOptionsHost := inputs.NewContainer("ToolbarOptionsHost")
	ToolbarOptionsHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	tb_option_row := inputs.NewContainer("tb-option-row")
	tb_option_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	tb_option_row.SetLayoutCrossAlign(core.AlignCenter)
	tb_option_value := inputs.NewTextInput("tb-option-value")
	tb_option_value.SetLabel("Option")
	tb_option_row.AddChild(tb_option_value)
	tb_option_del := inputs.NewButton("tb-option-del", "")
	catalog.ApplyVariant(tb_option_del, "Button", "Close")
	tb_option_del.SetIconName("close")
	tb_option_del.SetTooltip("Remove")
	tb_option_row.AddChild(tb_option_del)
	ToolbarOptionsHost.AddChild(tb_option_row)
	ToolbarOptionsSection.AddChild(ToolbarOptionsHost)
	tb_option_add := inputs.NewButton("tb-option-add", "Add option")
	catalog.ApplyVariant(tb_option_add, "Button", "Text")
	ToolbarOptionsSection.AddChild(tb_option_add)
	toolbarContentPanel.AddChild(ToolbarOptionsSection)
	ToolbarContentHint := inputs.NewLabel("ToolbarContentHint", "")
	ToolbarContentHint.Typography = theme.UITextStyleCaption
	ToolbarContentHint.Wrap = true
	toolbarContentPanel.AddChild(ToolbarContentHint)

	// Wires
	tb_member_add.SubscribeClicked(func() { toolbarContentPanel.addSelectedMember() })
	tb_option_add.SubscribeClicked(func() { toolbarContentPanel.addSelectedOption() })

	// Data
	toolbarContentPanel.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var ToolbarContentPanelMembersDataset = models.Dataset{
	Name:       "members",
	Target:     "ToolbarMembersHost",
	SourceFunc: &models.FuncSource{Recv: "ToolbarContentPanel", Name: "MembersSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "tb-member-idx", Column: "badge", Field: "Text"},
		{Target: "tb-member-label", Column: "label", Field: "Text"},
		{Target: "tb-member-icon", Column: "icon", Field: "Text"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "tb-member-label", Signal: "Changed", Method: "setMemberLabel", PassKey: true, PassPayload: true},
		{Sender: "tb-member-icon", Signal: "Changed", Method: "setMemberIcon", PassKey: true, PassPayload: true},
		{Sender: "tb-member-del", Signal: "Clicked", Method: "removeMemberRow", PassKey: true},
	},
}

var ToolbarContentPanelOptionsDataset = models.Dataset{
	Name:       "options",
	Target:     "ToolbarOptionsHost",
	SourceFunc: &models.FuncSource{Recv: "ToolbarContentPanel", Name: "OptionsSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "tb-option-value", Column: "value", Field: "Text"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "tb-option-value", Signal: "Changed", Method: "setOptionValue", PassKey: true, PassPayload: true},
		{Sender: "tb-option-del", Signal: "Clicked", Method: "removeOptionRow", PassKey: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (toolbarContentPanel *ToolbarContentPanel) bindData() {
	ToolbarMembersHost, _ := core.FindByID(toolbarContentPanel, "ToolbarMembersHost").(*inputs.Container)
	ToolbarOptionsHost, _ := core.FindByID(toolbarContentPanel, "ToolbarOptionsHost").(*inputs.Container)

	// ToolbarMembersHost ← ToolbarContentPanelMembersDataset
	ToolbarMembersHost.SetSource(toolbarContentPanel.MembersSource(), func() (core.Widget, func(data.Row)) {
		tb_member_row := inputs.NewContainer("tb-member-row")
		tb_member_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
		tb_member_row.SetLayoutCrossAlign(core.AlignCenter)
		tb_member_idx := inputs.NewLabel("tb-member-idx", "0")
		tb_member_row.AddChild(tb_member_idx)
		tb_member_label := inputs.NewTextInput("tb-member-label")
		tb_member_label.SetLabel("Label")
		tb_member_row.AddChild(tb_member_label)
		tb_member_icon := inputs.NewTextInput("tb-member-icon")
		tb_member_icon.SetLabel("Icon")
		tb_member_row.AddChild(tb_member_icon)
		tb_member_del := inputs.NewButton("tb-member-del", "")
		catalog.ApplyVariant(tb_member_del, "Button", "Close")
		tb_member_del.SetIconName("close")
		tb_member_del.SetTooltip("Remove")
		tb_member_row.AddChild(tb_member_del)
		var rowData data.Row
		tb_member_label.SubscribeChanged(func(v0 string) { toolbarContentPanel.setMemberLabel(string(rowData.Key), v0) })
		tb_member_icon.SubscribeChanged(func(v0 string) { toolbarContentPanel.setMemberIcon(string(rowData.Key), v0) })
		tb_member_del.SubscribeClicked(func() { toolbarContentPanel.removeMemberRow(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(tb_member_idx, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "badge")))
			databinding.SetWidgetField(tb_member_label, "TextInput", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "label")))
			databinding.SetWidgetField(tb_member_icon, "TextInput", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "icon")))
		}
		return tb_member_row, func(r data.Row) { rowData = r; innerUpdate(r) }
	})

	// ToolbarOptionsHost ← ToolbarContentPanelOptionsDataset
	ToolbarOptionsHost.SetSource(toolbarContentPanel.OptionsSource(), func() (core.Widget, func(data.Row)) {
		tb_option_row := inputs.NewContainer("tb-option-row")
		tb_option_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
		tb_option_row.SetLayoutCrossAlign(core.AlignCenter)
		tb_option_value := inputs.NewTextInput("tb-option-value")
		tb_option_value.SetLabel("Option")
		tb_option_row.AddChild(tb_option_value)
		tb_option_del := inputs.NewButton("tb-option-del", "")
		catalog.ApplyVariant(tb_option_del, "Button", "Close")
		tb_option_del.SetIconName("close")
		tb_option_del.SetTooltip("Remove")
		tb_option_row.AddChild(tb_option_del)
		var rowData data.Row
		tb_option_value.SubscribeChanged(func(v0 string) { toolbarContentPanel.setOptionValue(string(rowData.Key), v0) })
		tb_option_del.SubscribeClicked(func() { toolbarContentPanel.removeOptionRow(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(tb_option_value, "TextInput", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
		return tb_option_row, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
