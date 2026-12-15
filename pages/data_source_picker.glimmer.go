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
	SourceScroll := inputs.NewContainer("SourceScroll")
	catalog.ApplyVariant(SourceScroll, "Container", "Plain")
	SourceScroll.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	SourceScroll.OverflowY = inputs.OverflowAuto
	SourceScroll.SetStretch(1, 1)
	SourceKind := inputs.NewRadioButton("SourceKind", []string{"Server table", "Standalone", "Function Call", "Ticket workflow"})
	catalog.ApplyVariant(SourceKind, "RadioButton", "Card")
	SourceKind.Descriptions = []string{"Pull data from a table on the server", "Manual rows stored in the doc.", "Use the results of a function for data", "Sync steps to a ticket type's workflow; each step binds the ticket."}
	SourceTable := inputs.NewComboBox("SourceTable", []string{})
	SourceTable.Clearable = true
	SourceTable.SetComboVariant(inputs.ComboAutocomplete)
	SourceTable.SetLabel("Server Table")
	SourceTable.SetPlaceholder("Select a table")
	SourceTable.SetSize(theme.TextInputSizeSmall)
	SourceKind.AddCardChild(0, SourceTable)
	Container3 := inputs.NewContainer("Container3")
	Container3.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Container3.SetVisible(false)
	options_form := newEmptyOptionsForm()
	Container3.AddChild(options_form)
	SourceKind.AddCardChild(1, Container3)
	FunctionCallDropdown := inputs.NewComboBox("FunctionCallDropdown", []string{})
	FunctionCallDropdown.SetLabel("Function")
	FunctionCallDropdown.SetPlaceholder("Select a function")
	SourceKind.AddCardChild(2, FunctionCallDropdown)
	WorkflowCard := inputs.NewContainer("WorkflowCard")
	WorkflowCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	WorkflowTable := inputs.NewComboBox("WorkflowTable", []string{})
	WorkflowTable.Clearable = true
	WorkflowTable.SetComboVariant(inputs.ComboAutocomplete)
	WorkflowTable.SetLabel("Ticket table")
	WorkflowTable.SetPlaceholder("Select a ticket table")
	WorkflowCard.AddChild(WorkflowTable)
	SourceKind.AddCardChild(3, WorkflowCard)
	SourceScroll.AddChild(SourceKind)
	dataSourcePicker.AddChild(SourceScroll)
	SourceHint := inputs.NewLabel("SourceHint", "")
	SourceHint.Typography = theme.UITextStyleCaption
	SourceHint.Wrap = true
	dataSourcePicker.AddChild(SourceHint)
}
