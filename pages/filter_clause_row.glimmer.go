package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (filterClauseRow *filterClauseRow) Build() {
	filterClauseRow.SetLayout(layout.NewVerticalLayout(0))
	card := inputs.NewContainer(filterClauseRow.ID() + "-card")
	card.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	card.SetLayoutCrossAlign(core.AlignStart)
	fields := core.NewBaseWidget(filterClauseRow.ID() + "-fields")
	fields.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	fields.SetStretch(1, 0)
	fieldhost := core.NewBaseWidget(filterClauseRow.ID() + "-fieldhost")
	fieldhost.SetLayout(layout.NewVerticalLayout(0))
	fieldhost.SetStretch(1, 0)
	fieldhint := inputs.NewLabel(filterClauseRow.ID()+"-fieldhint", "Pick a query to choose a field")
	fieldhint.SetVisible(false)
	fieldhint.Typography = theme.UITextStyleCaption
	fieldhost.AddChild(fieldhint)
	field := inputs.NewComboBox(filterClauseRow.ID()+"-field", []string{})
	field.SetVisible(false)
	fieldhost.AddChild(field)
	fields.AddChild(fieldhost)
	body := core.NewBaseWidget(filterClauseRow.ID() + "-body")
	body.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	body.SetLayoutCrossAlign(core.AlignCenter)
	op := inputs.NewComboBox(filterClauseRow.ID()+"-op", []string{})
	body.AddChild(op)
	operand := core.NewBaseWidget(filterClauseRow.ID() + "-operand")
	operand.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	operand.SetStretch(1, 0)
	wid := inputs.NewComboBox(filterClauseRow.ID()+"-wid", []string{})
	wid.SetVisible(false)
	operand.AddChild(wid)
	emptycap := inputs.NewLabel(filterClauseRow.ID()+"-emptycap", "When empty:")
	emptycap.SetVisible(false)
	emptycap.Typography = theme.UITextStyleCaption
	operand.AddChild(emptycap)
	empty := inputs.NewComboBox(filterClauseRow.ID()+"-empty", []string{"Show all", "Show none", "Match empty"})
	empty.SetVisible(false)
	operand.AddChild(empty)
	const_ := inputs.NewTextInput(filterClauseRow.ID() + "-const")
	const_.SetVisible(false)
	const_.SetLabel("Context key")
	operand.AddChild(const_)
	valedit := inputs.NewFilterEditor(filterClauseRow.ID()+"-valedit", nil, nil, inputs.ColumnFilter{})
	catalog.ApplyVariant(valedit, "FilterEditor", "Inline")
	valedit.SetVisible(false)
	operand.AddChild(valedit)
	body.AddChild(operand)
	fields.AddChild(body)
	kind := inputs.NewComboBox(filterClauseRow.ID()+"-kind", []string{})
	kind.SetLabel("Value from")
	kind.SetStretch(1, 0)
	fields.AddChild(kind)
	card.AddChild(fields)
	remove := inputs.NewButton(filterClauseRow.ID()+"-remove", "")
	catalog.ApplyVariant(remove, "Button", "Close")
	remove.SetIconName("close")
	remove.SetTooltip("Remove")
	card.AddChild(remove)
	filterClauseRow.AddChild(card)
}
