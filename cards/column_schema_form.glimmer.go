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
func (columnSchemaForm *ColumnSchemaForm) Build() {
	columnSchemaForm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	columnSchemaForm.SetFixedSize(400, 0)
	SchemaCard := inputs.NewContainer("SchemaCard")
	catalog.ApplyVariant(SchemaCard, "Container", "Plain")
	SchemaCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	NameInput := inputs.NewTextInput("NameInput")
	NameInput.SetLabel("Column name")
	NameInput.SetSize(theme.TextInputSizeSmall)
	SchemaCard.AddChild(NameInput)
	IdentLabel := inputs.NewLabel("IdentLabel", "")
	SchemaCard.AddChild(IdentLabel)
	TypeCombo := inputs.NewComboBox("TypeCombo", []string{"text", "int", "decimal", "bool", "timestamptz", "uuid", "enum", "reference"})
	TypeCombo.SetLabel("Type")
	SchemaCard.AddChild(TypeCombo)
	EnumCard := inputs.NewContainer("EnumCard")
	catalog.ApplyVariant(EnumCard, "Container", "Plain")
	EnumCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	EnumCard.SetVisible(false)
	EnumRow := inputs.NewContainer("EnumRow")
	catalog.ApplyVariant(EnumRow, "Container", "Plain")
	EnumRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	EnumValueInput := inputs.NewTextInput("EnumValueInput")
	EnumValueInput.SetLabel("Value")
	EnumValueInput.SetSize(theme.TextInputSizeSmall)
	EnumRow.AddChild(EnumValueInput)
	EnumAdd := inputs.NewButton("EnumAdd", "Add value")
	catalog.ApplyVariant(EnumAdd, "Button", "Text")
	EnumRow.AddChild(EnumAdd)
	EnumCard.AddChild(EnumRow)
	EnumBox := inputs.NewContainer("EnumBox")
	catalog.ApplyVariant(EnumBox, "Container", "Plain")
	EnumBox.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	EnumValueRow := inputs.NewContainer("EnumValueRow")
	catalog.ApplyVariant(EnumValueRow, "Container", "Plain")
	EnumValueRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	EnumValueName := inputs.NewLabel("EnumValueName", "draft")
	EnumValueRow.AddChild(EnumValueName)
	EnumValueRemove := inputs.NewButton("EnumValueRemove", "")
	catalog.ApplyVariant(EnumValueRemove, "Button", "Close")
	EnumValueRemove.SetIconName("close")
	EnumValueRemove.SetTooltip("Remove")
	EnumValueRow.AddChild(EnumValueRemove)
	EnumBox.AddChild(EnumValueRow)
	EnumCard.AddChild(EnumBox)
	SchemaCard.AddChild(EnumCard)
	ReferenceCard := inputs.NewContainer("ReferenceCard")
	catalog.ApplyVariant(ReferenceCard, "Container", "Plain")
	ReferenceCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ReferenceCard.SetVisible(false)
	ReferenceCombo := inputs.NewComboBox("ReferenceCombo", []string{})
	ReferenceCombo.SetLabel("References table")
	ReferenceCard.AddChild(ReferenceCombo)
	SchemaCard.AddChild(ReferenceCard)
	RequiredRow := inputs.NewContainer("RequiredRow")
	catalog.ApplyVariant(RequiredRow, "Container", "Plain")
	RequiredRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	RequiredRow.SetLayoutCrossAlign(core.AlignCenter)
	RequiredSwitch_label := inputs.NewLabel("RequiredSwitch-label", "Required")
	RequiredRow.AddChild(RequiredSwitch_label)
	RequiredSwitch := inputs.NewButtonGroup("RequiredSwitch", 0)
	catalog.ApplyVariant(RequiredSwitch, "ButtonGroup", "Switch")
	RequiredSwitch.AddButton("RequiredSwitch_btn_0", "Off")
	RequiredSwitch.AddButton("RequiredSwitch_btn_1", "On")
	RequiredRow.AddChild(RequiredSwitch)
	SchemaCard.AddChild(RequiredRow)
	DefaultInput := inputs.NewTextInput("DefaultInput")
	DefaultInput.SetLabel("Default")
	DefaultInput.SetSize(theme.TextInputSizeSmall)
	SchemaCard.AddChild(DefaultInput)
	StatusLabel := inputs.NewLabel("StatusLabel", "")
	SchemaCard.AddChild(StatusLabel)
	columnSchemaForm.AddChild(SchemaCard)

	// Data
	columnSchemaForm.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var ColumnSchemaFormEnumValuesDataset = models.Dataset{
	Name:       "enumValues",
	Target:     "EnumBox",
	SourceFunc: &models.FuncSource{Recv: "ColumnSchemaForm", Name: "EnumSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "EnumValueName", Column: "value", Field: "Text"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "EnumValueRemove", Signal: "Clicked", Method: "removeEnumRow", Args: []string{"value"}},
	},
	SampleRows: []map[string]any{
		map[string]any{"value": "draft"},
		map[string]any{"value": "final"},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (columnSchemaForm *ColumnSchemaForm) bindData() {
	EnumBox, _ := core.FindByID(columnSchemaForm, "EnumBox").(*inputs.Container)

	// EnumBox ← ColumnSchemaFormEnumValuesDataset
	EnumBox.SetSource(columnSchemaForm.EnumSource(), func() (core.Widget, func(data.Row)) {
		EnumValueRow := inputs.NewContainer("EnumValueRow")
		catalog.ApplyVariant(EnumValueRow, "Container", "Plain")
		EnumValueRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
		EnumValueName := inputs.NewLabel("EnumValueName", "draft")
		EnumValueRow.AddChild(EnumValueName)
		EnumValueRemove := inputs.NewButton("EnumValueRemove", "")
		catalog.ApplyVariant(EnumValueRemove, "Button", "Close")
		EnumValueRemove.SetIconName("close")
		EnumValueRemove.SetTooltip("Remove")
		EnumValueRow.AddChild(EnumValueRemove)
		var rowData data.Row
		EnumValueRemove.SubscribeClicked(func() { columnSchemaForm.removeEnumRow(gqlsource.RecordValue(rowData.Record, "value")) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(EnumValueName, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
		return EnumValueRow, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
