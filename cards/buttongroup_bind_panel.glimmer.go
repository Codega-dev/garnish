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
func (buttonGroupBindPanel *ButtonGroupBindPanel) Build() {
	catalog.ApplyVariant(buttonGroupBindPanel, "Container", "Plain")
	buttonGroupBindPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	LabelPrompt := inputs.NewLabel("LabelPrompt", "Which field labels each button?")
	LabelPrompt.Typography = theme.UITextStyleTitle
	buttonGroupBindPanel.AddChild(LabelPrompt)
	ButtonLabel := inputs.NewComboBox("ButtonLabel", []string{})
	ButtonLabel.SetComboVariant(inputs.ComboAutocomplete)
	ButtonLabel.SetLabel("Button label")
	ButtonLabel.SetPlaceholder("Select a field")
	buttonGroupBindPanel.AddChild(ButtonLabel)
	ButtonLabelRow := NewBindRow("ButtonLabelRow")
	ButtonLabelRow.SetVisible(false)
	buttonGroupBindPanel.AddChild(ButtonLabelRow)
	LabelHelp := inputs.NewLabel("LabelHelp", "")
	LabelHelp.Typography = theme.UITextStyleCaption
	LabelHelp.Wrap = true
	buttonGroupBindPanel.AddChild(LabelHelp)
	MembersPrompt := inputs.NewLabel("MembersPrompt", "Buttons")
	MembersPrompt.Typography = theme.UITextStyleTitle
	buttonGroupBindPanel.AddChild(MembersPrompt)
	MembersHost := inputs.NewContainer("MembersHost")
	MembersHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	MembersTree := inputs.NewTree("MembersTree")
	MembersTree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "#", Sizing: inputs.ColumnFixed, Width: 36, Field: "index"}, inputs.TreeColumn{Title: "Label", MinWidth: 110, Field: "label", Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "Icon", MinWidth: 90, Field: "icon", Editor: inputs.CellEditor{Kind: inputs.EditText}}})
	MembersTree.SuppressHierarchy = true
	MembersTree.HideRoot = true
	MembersTree.Deletable = true
	MembersTree.FlatHeader = true
	MembersTree.SetStretch(1, 0)
	MembersHost.AddChild(MembersTree)
	bg_member_add := inputs.NewButton("bg-member-add", "Add button")
	catalog.ApplyVariant(bg_member_add, "Button", "Text")
	MembersHost.AddChild(bg_member_add)
	buttonGroupBindPanel.AddChild(MembersHost)
	MembersHint := inputs.NewLabel("MembersHint", "")
	MembersHint.Typography = theme.UITextStyleCaption
	MembersHint.Wrap = true
	buttonGroupBindPanel.AddChild(MembersHint)
}
