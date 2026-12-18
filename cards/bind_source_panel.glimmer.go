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
func (bindSourcePanel *BindSourcePanel) Build() {
	bindSourcePanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	LockedTable := inputs.NewLabel("LockedTable", "Notifications")
	LockedTable.SetVisible(false)
	LockedTable.Typography = theme.UITextStyleTitle
	bindSourcePanel.AddChild(LockedTable)
	LockedHint := inputs.NewLabel("LockedHint", "Notices are addressed by the server — one known table.")
	LockedHint.SetVisible(false)
	LockedHint.Typography = theme.UITextStyleCaption
	LockedHint.Wrap = true
	bindSourcePanel.AddChild(LockedHint)
	SourcePickerHost := inputs.NewContainer("SourcePickerHost")
	catalog.ApplyVariant(SourcePickerHost, "Container", "Plain")
	SourcePickerHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	NewServerTable := inputs.NewButton("NewServerTable", "New server table…")
	catalog.ApplyVariant(NewServerTable, "Button", "Text")
	NewServerTable.SetVisible(false)
	SourcePickerHost.AddChild(NewServerTable)
	bindSourcePanel.AddChild(SourcePickerHost)
	AggSection := inputs.NewContainer("AggSection")
	AggSection.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	AggSection.SetVisible(false)
	AggPrompt := inputs.NewLabel("AggPrompt", "What value should it show?")
	AggPrompt.Typography = theme.UITextStyleTitle
	AggSection.AddChild(AggPrompt)
	AggRow := inputs.NewContainer("AggRow")
	AggRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	AggFunc := inputs.NewComboBox("AggFunc", []string{"Count of rows", "Sum of a column", "Average of a column"})
	AggRow.AddChild(AggFunc)
	AggColumn := inputs.NewComboBox("AggColumn", []string{})
	AggColumn.SetLabel("Column")
	AggColumn.SetPlaceholder("Select a column")
	AggRow.AddChild(AggColumn)
	AggFormat := inputs.NewComboBox("AggFormat", []string{"None", "Number", "Currency (USD)", "Percent", "Percent of 1 (×100)"})
	AggFormat.Clearable = true
	AggFormat.SetLabel("Format")
	AggFormat.SetPlaceholder("None")
	AggRow.AddChild(AggFormat)
	AggDecimals := inputs.NewComboBox("AggDecimals", []string{"0", "1", "2", "3", "4"})
	AggDecimals.SetVisible(false)
	AggDecimals.SetLabel("Decimals")
	AggRow.AddChild(AggDecimals)
	AggSection.AddChild(AggRow)
	bindSourcePanel.AddChild(AggSection)

	// Wires
	AggFormat.SubscribeChanged(func(v inputs.ComboChangeEvent) { bindSourcePanel.onAggFormatChanged(v) })
	AggDecimals.SubscribeChanged(func(v inputs.ComboChangeEvent) { bindSourcePanel.onAggDecimalsChanged(v) })
}
