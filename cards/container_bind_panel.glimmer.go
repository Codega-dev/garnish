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
func (containerBindPanel *ContainerBindPanel) Build() {
	catalog.ApplyVariant(containerBindPanel, "Container", "Plain")
	containerBindPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	TemplatePrompt := inputs.NewLabel("TemplatePrompt", "Which widget shows each row?")
	TemplatePrompt.Typography = theme.UITextStyleTitle
	containerBindPanel.AddChild(TemplatePrompt)
	ContainerWidgetCombo := inputs.NewComboBox("ContainerWidgetCombo", []string{})
	ContainerWidgetCombo.SetComboVariant(inputs.ComboAutocomplete)
	ContainerWidgetCombo.SetLabel("Row widget")
	ContainerWidgetCombo.SetPlaceholder("Select a widget")
	containerBindPanel.AddChild(ContainerWidgetCombo)
	ContainerWidgetHelp := inputs.NewLabel("ContainerWidgetHelp", "")
	ContainerWidgetHelp.Typography = theme.UITextStyleCaption
	ContainerWidgetHelp.Wrap = true
	containerBindPanel.AddChild(ContainerWidgetHelp)
	FieldPrompt := inputs.NewLabel("FieldPrompt", "Which field fills it?")
	FieldPrompt.Typography = theme.UITextStyleTitle
	containerBindPanel.AddChild(FieldPrompt)
	ContainerField := inputs.NewComboBox("ContainerField", []string{})
	ContainerField.SetComboVariant(inputs.ComboAutocomplete)
	ContainerField.SetLabel("Field")
	ContainerField.SetPlaceholder("Select a field")
	containerBindPanel.AddChild(ContainerField)
	ContainerFieldRow := NewBindRow("ContainerFieldRow")
	ContainerFieldRow.SetVisible(false)
	containerBindPanel.AddChild(ContainerFieldRow)
	ContainerFieldHelp := inputs.NewLabel("ContainerFieldHelp", "")
	ContainerFieldHelp.Typography = theme.UITextStyleCaption
	ContainerFieldHelp.Wrap = true
	containerBindPanel.AddChild(ContainerFieldHelp)
	ContainerHint := inputs.NewLabel("ContainerHint", "")
	ContainerHint.Typography = theme.UITextStyleCaption
	ContainerHint.Wrap = true
	containerBindPanel.AddChild(ContainerHint)
}
