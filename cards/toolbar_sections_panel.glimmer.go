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
func (toolbarSectionsPanel *ToolbarSectionsPanel) Build() {
	catalog.ApplyVariant(toolbarSectionsPanel, "Container", "Plain")
	toolbarSectionsPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ToolbarSectionsPrompt := inputs.NewLabel("ToolbarSectionsPrompt", "Which sections are on this bar?")
	ToolbarSectionsPrompt.Typography = theme.UITextStyleTitle
	toolbarSectionsPanel.AddChild(ToolbarSectionsPrompt)
	ToolbarSectionsHost := inputs.NewContainer("ToolbarSectionsHost")
	ToolbarSectionsHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	tb_section_row := inputs.NewContainer("tb-section-row")
	tb_section_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	tb_section_row.SetLayoutCrossAlign(core.AlignCenter)
	tb_section_select := inputs.NewButton("tb-section-select", "Section")
	catalog.ApplyVariant(tb_section_select, "Button", "Text")
	tb_section_row.AddChild(tb_section_select)
	tb_section_select_on := inputs.NewButton("tb-section-select-on", "Section")
	catalog.ApplyVariant(tb_section_select_on, "Button", "Text")
	tb_section_select_on.SetVisible(false)
	tb_section_select_on.TextColor = theme.ColorValue{Token: "Primary"}
	tb_section_row.AddChild(tb_section_select_on)
	tb_section_pin := inputs.NewButton("tb-section-pin", "Pin")
	catalog.ApplyVariant(tb_section_pin, "Button", "Text")
	tb_section_row.AddChild(tb_section_pin)
	tb_section_collapse := inputs.NewComboBox("tb-section-collapse", []string{"Auto", "Spill", "Compact"})
	tb_section_row.AddChild(tb_section_collapse)
	tb_section_up := inputs.NewButton("tb-section-up", "")
	catalog.ApplyVariant(tb_section_up, "Button", "Icon")
	tb_section_up.SetIconName("arrow_upward")
	tb_section_up.SetTooltip("Move up")
	tb_section_row.AddChild(tb_section_up)
	tb_section_down := inputs.NewButton("tb-section-down", "")
	catalog.ApplyVariant(tb_section_down, "Button", "Icon")
	tb_section_down.SetIconName("arrow_downward")
	tb_section_down.SetTooltip("Move down")
	tb_section_row.AddChild(tb_section_down)
	tb_section_del := inputs.NewButton("tb-section-del", "")
	catalog.ApplyVariant(tb_section_del, "Button", "Close")
	tb_section_del.SetIconName("close")
	tb_section_del.SetTooltip("Remove")
	tb_section_row.AddChild(tb_section_del)
	ToolbarSectionsHost.AddChild(tb_section_row)
	toolbarSectionsPanel.AddChild(ToolbarSectionsHost)
	ToolbarAddGroup := inputs.NewButton("ToolbarAddGroup", "Add button group")
	catalog.ApplyVariant(ToolbarAddGroup, "Button", "Text")
	toolbarSectionsPanel.AddChild(ToolbarAddGroup)
	ToolbarAddDivider := inputs.NewButton("ToolbarAddDivider", "Add divider")
	catalog.ApplyVariant(ToolbarAddDivider, "Button", "Text")
	toolbarSectionsPanel.AddChild(ToolbarAddDivider)
	ToolbarSectionsHint := inputs.NewLabel("ToolbarSectionsHint", "")
	ToolbarSectionsHint.Typography = theme.UITextStyleCaption
	ToolbarSectionsHint.Wrap = true
	toolbarSectionsPanel.AddChild(ToolbarSectionsHint)

	// Wires
	ToolbarAddGroup.SubscribeClicked(func() { toolbarSectionsPanel.addGroupSection() })
	ToolbarAddDivider.SubscribeClicked(func() { toolbarSectionsPanel.addDividerSection() })

	// Data
	toolbarSectionsPanel.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var ToolbarSectionsPanelSectionsDataset = models.Dataset{
	Name:       "sections",
	Target:     "ToolbarSectionsHost",
	SourceFunc: &models.FuncSource{Recv: "ToolbarSectionsPanel", Name: "SectionsSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "tb-section-select", Column: "badge", Field: "Text"},
		{Target: "tb-section-select", Column: "plain", Field: "Visible"},
		{Target: "tb-section-select-on", Column: "badge", Field: "Text"},
		{Target: "tb-section-select-on", Column: "selected", Field: "Visible"},
		{Target: "tb-section-pin", Column: "pin", Field: "Text"},
		{Target: "tb-section-pin", Column: "group", Field: "Visible"},
		{Target: "tb-section-collapse", Column: "collapse", Field: "Value"},
		{Target: "tb-section-collapse", Column: "group", Field: "Visible"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "tb-section-select", Signal: "Clicked", Method: "Select", PassKey: true},
		{Sender: "tb-section-select-on", Signal: "Clicked", Method: "Select", PassKey: true},
		{Sender: "tb-section-pin", Signal: "Clicked", Method: "togglePin", PassKey: true},
		{Sender: "tb-section-collapse", Signal: "Changed", Method: "pickCollapse", PassKey: true, PassPayload: true},
		{Sender: "tb-section-up", Signal: "Clicked", Method: "moveUp", PassKey: true},
		{Sender: "tb-section-down", Signal: "Clicked", Method: "moveDown", PassKey: true},
		{Sender: "tb-section-del", Signal: "Clicked", Method: "removeSection", PassKey: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (toolbarSectionsPanel *ToolbarSectionsPanel) bindData() {
	ToolbarSectionsHost, _ := core.FindByID(toolbarSectionsPanel, "ToolbarSectionsHost").(*inputs.Container)

	// ToolbarSectionsHost ← ToolbarSectionsPanelSectionsDataset
	ToolbarSectionsHost.SetSource(toolbarSectionsPanel.SectionsSource(), func() (core.Widget, func(data.Row)) {
		tb_section_row := inputs.NewContainer("tb-section-row")
		tb_section_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
		tb_section_row.SetLayoutCrossAlign(core.AlignCenter)
		tb_section_select := inputs.NewButton("tb-section-select", "Section")
		catalog.ApplyVariant(tb_section_select, "Button", "Text")
		tb_section_row.AddChild(tb_section_select)
		tb_section_select_on := inputs.NewButton("tb-section-select-on", "Section")
		catalog.ApplyVariant(tb_section_select_on, "Button", "Text")
		tb_section_select_on.SetVisible(false)
		tb_section_select_on.TextColor = theme.ColorValue{Token: "Primary"}
		tb_section_row.AddChild(tb_section_select_on)
		tb_section_pin := inputs.NewButton("tb-section-pin", "Pin")
		catalog.ApplyVariant(tb_section_pin, "Button", "Text")
		tb_section_row.AddChild(tb_section_pin)
		tb_section_collapse := inputs.NewComboBox("tb-section-collapse", []string{"Auto", "Spill", "Compact"})
		tb_section_row.AddChild(tb_section_collapse)
		tb_section_up := inputs.NewButton("tb-section-up", "")
		catalog.ApplyVariant(tb_section_up, "Button", "Icon")
		tb_section_up.SetIconName("arrow_upward")
		tb_section_up.SetTooltip("Move up")
		tb_section_row.AddChild(tb_section_up)
		tb_section_down := inputs.NewButton("tb-section-down", "")
		catalog.ApplyVariant(tb_section_down, "Button", "Icon")
		tb_section_down.SetIconName("arrow_downward")
		tb_section_down.SetTooltip("Move down")
		tb_section_row.AddChild(tb_section_down)
		tb_section_del := inputs.NewButton("tb-section-del", "")
		catalog.ApplyVariant(tb_section_del, "Button", "Close")
		tb_section_del.SetIconName("close")
		tb_section_del.SetTooltip("Remove")
		tb_section_row.AddChild(tb_section_del)
		var rowData data.Row
		tb_section_select.SubscribeClicked(func() { toolbarSectionsPanel.Select(string(rowData.Key)) })
		tb_section_select_on.SubscribeClicked(func() { toolbarSectionsPanel.Select(string(rowData.Key)) })
		tb_section_pin.SubscribeClicked(func() { toolbarSectionsPanel.togglePin(string(rowData.Key)) })
		tb_section_collapse.SubscribeChanged(func(v0 ComboChangeEvent) { toolbarSectionsPanel.pickCollapse(string(rowData.Key), v0) })
		tb_section_up.SubscribeClicked(func() { toolbarSectionsPanel.moveUp(string(rowData.Key)) })
		tb_section_down.SubscribeClicked(func() { toolbarSectionsPanel.moveDown(string(rowData.Key)) })
		tb_section_del.SubscribeClicked(func() { toolbarSectionsPanel.removeSection(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(tb_section_select, "Button", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "badge")))
			databinding.SetWidgetField(tb_section_select, "Button", "Visible", databinding.AsBool(gqlsource.RecordValue(r.Record, "plain")))
			databinding.SetWidgetField(tb_section_select_on, "Button", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "badge")))
			databinding.SetWidgetField(tb_section_select_on, "Button", "Visible", databinding.AsBool(gqlsource.RecordValue(r.Record, "selected")))
			databinding.SetWidgetField(tb_section_pin, "Button", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "pin")))
			databinding.SetWidgetField(tb_section_pin, "Button", "Visible", databinding.AsBool(gqlsource.RecordValue(r.Record, "group")))
			databinding.SetWidgetField(tb_section_collapse, "ComboBox", "Value", databinding.AsString(gqlsource.RecordValue(r.Record, "collapse")))
			databinding.SetWidgetField(tb_section_collapse, "ComboBox", "Visible", databinding.AsBool(gqlsource.RecordValue(r.Record, "group")))
		}
		return tb_section_row, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
