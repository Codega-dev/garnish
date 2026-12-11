package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (dataSourcePicker *DataSourcePicker) Build() {
	dataSourcePicker.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	SourcePrompt := inputs.NewLabel("SourcePrompt", "Where should the data come from?")
	SourcePrompt.Typography = theme.UITextStyleTitle
	dataSourcePicker.AddChild(SourcePrompt)
	Separator6 := inputs.NewSeparator("Separator6")
	dataSourcePicker.AddChild(Separator6)
	SourceKind := inputs.NewRadioButton("SourceKind", []string{"Server table", "Standalone", "Function Call"})
	catalog.ApplyVariant(SourceKind, "RadioButton", "Card")
	SourceKind.Descriptions = []string{"Pull data from a table on the server", "Manual rows stored in the doc.", "Use the results of a function for data"}
	SourceTable := inputs.NewComboBox("SourceTable", []string{})
	SourceTable.Clearable = true
	SourceTable.SetComboVariant(inputs.ComboAutocomplete)
	SourceTable.SetLabel("Server Table")
	SourceTable.SetPlaceholder("Select a table")
	SourceKind.AddCardChild(0, SourceTable)
	Container3 := inputs.NewContainer("Container3")
	Container3.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Container3.SetVisible(false)
	SourceKind.AddCardChild(1, Container3)
	FunctionCallDropdown := inputs.NewComboBox("FunctionCallDropdown", []string{})
	FunctionCallDropdown.SetLabel("Function")
	FunctionCallDropdown.SetPlaceholder("Select a function")
	SourceKind.AddCardChild(2, FunctionCallDropdown)
	dataSourcePicker.AddChild(SourceKind)
	SourceHint := inputs.NewLabel("SourceHint", "")
	SourceHint.Typography = theme.UITextStyleCaption
	SourceHint.Wrap = true
	dataSourcePicker.AddChild(SourceHint)
}
