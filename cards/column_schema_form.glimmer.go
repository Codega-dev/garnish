package cards

import (
	"fmt"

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
}

// enumRowSeq mints per-instance row shell ids; never reused, so a
// restamped row cannot collide with a live one.
var enumRowSeq int

// enumRowTemplate is the EnumBox item template: one stamped row per enum
// value — the value label plus its remove button. Rows reseed wholesale
// (a Reload rebuilds every row around the current values), so the updater
// binds once around the row it arrives with. Label ids stay
// position-based (EnumValueName0, …) so seeded rows read like the list
// they replace; shell ids are sequence-based so coexisting instances
// never collide.
func enumRowTemplate(src *data.Strings, onRemove func(value string)) inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		enumRowSeq++
		seq := enumRowSeq
		row := inputs.NewContainer(fmt.Sprintf("EnumValueRow%d", seq))
		catalog.ApplyVariant(row, "Container", "Plain")
		row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
		var bound bool
		update := func(r data.Row) {
			if bound {
				return
			}
			bound = true
			i := src.IndexOfKey(r.Key)
			if i < 0 {
				i = 0
			}
			v := r.Label
			lbl := inputs.NewLabel(fmt.Sprintf("EnumValueName%d", i), v)
			row.AddChild(lbl)
			remove := inputs.NewButton(fmt.Sprintf("EnumValueRemove%d", i), "")
			catalog.ApplyVariant(remove, "Button", "Close")
			remove.SetStartIcon(theme.IconClose)
			remove.Tooltip = "Remove"
			row.AddChild(remove)
			remove.SubscribeClicked(func() { onRemove(v) })
		}
		return row, update
	}
}
