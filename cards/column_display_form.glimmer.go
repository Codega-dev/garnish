package cards

import (
	"fmt"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (columnDisplayForm *ColumnDisplayForm) Build() {
	columnDisplayForm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	columnDisplayForm.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	columnDisplayForm.SetFixedSize(400+2*theme.Active().Tokens.Space(2), 0)
	HeaderCard := inputs.NewContainer("HeaderCard")
	catalog.ApplyVariant(HeaderCard, "Container", "Plain")
	HeaderCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	HeaderCard.OverflowY = inputs.OverflowAuto
	HeaderCard.SetStretch(0, 1)
	HeaderInput := inputs.NewTextInput("HeaderInput")
	HeaderInput.SetLabel("Header")
	HeaderInput.SetSize(theme.TextInputSizeSmall)
	HeaderCard.AddChild(HeaderInput)
	CellTypeCombo := inputs.NewComboBox("CellTypeCombo", []string{})
	CellTypeCombo.SetLabel("Cell Type")
	HeaderCard.AddChild(CellTypeCombo)
	ValueIconCard := inputs.NewContainer("ValueIconCard")
	catalog.ApplyVariant(ValueIconCard, "Container", "Plain")
	ValueIconCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ValueIconCard.SetVisible(false)
	ValueIconTitle := inputs.NewLabel("ValueIconTitle", "Values")
	ValueIconTitle.Typography = theme.UITextStyleOverline
	ValueIconCard.AddChild(ValueIconTitle)
	ValuesFromTitle := inputs.NewLabel("ValuesFromTitle", "Values from")
	ValuesFromTitle.Typography = theme.UITextStyleOverline
	ValueIconCard.AddChild(ValuesFromTitle)
	ValuesFromLine := inputs.NewLabel("ValuesFromLine", "")
	ValuesFromLine.Wrap = true
	ValueIconCard.AddChild(ValuesFromLine)
	ValuesNotice := inputs.NewLabel("ValuesNotice", "")
	ValuesNotice.Typography = theme.UITextStyleCaption
	ValuesNotice.Wrap = true
	ValueIconCard.AddChild(ValuesNotice)
	ValuesButtons := inputs.NewContainer("ValuesButtons")
	catalog.ApplyVariant(ValuesButtons, "Container", "Plain")
	ValuesButtons.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ValuesButtons.SetVisible(false)
	ValuesSuggest := inputs.NewButton("ValuesSuggest", "Suggest from data")
	catalog.ApplyVariant(ValuesSuggest, "Button", "Outlined")
	ValuesSuggest.SetVisible(false)
	ValuesButtons.AddChild(ValuesSuggest)
	ValuesConfirm := inputs.NewButton("ValuesConfirm", "Confirm values")
	catalog.ApplyVariant(ValuesConfirm, "Button", "Filled")
	ValuesConfirm.SetVisible(false)
	ValuesButtons.AddChild(ValuesConfirm)
	ValuesDiscard := inputs.NewButton("ValuesDiscard", "Discard")
	catalog.ApplyVariant(ValuesDiscard, "Button", "Text")
	ValuesDiscard.SetVisible(false)
	ValuesButtons.AddChild(ValuesDiscard)
	ValuesRescan := inputs.NewButton("ValuesRescan", "Re-scan")
	catalog.ApplyVariant(ValuesRescan, "Button", "Text")
	ValuesRescan.SetVisible(false)
	ValuesButtons.AddChild(ValuesRescan)
	ValueIconCard.AddChild(ValuesButtons)
	ValueIconBox := inputs.NewContainer("ValueIconBox")
	catalog.ApplyVariant(ValueIconBox, "Container", "Plain")
	ValueIconBox.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ValueIconCard.AddChild(ValueIconBox)
	ValueIconCaption := inputs.NewLabel("ValueIconCaption", "A value with no icon shows as text.")
	ValueIconCaption.Typography = theme.UITextStyleCaption
	ValueIconCard.AddChild(ValueIconCaption)
	HeaderCard.AddChild(ValueIconCard)
	TextPartsCard := inputs.NewContainer("TextPartsCard")
	catalog.ApplyVariant(TextPartsCard, "Container", "Plain")
	TextPartsCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	TextPartsCard.SetVisible(false)
	TextPartsTitle := inputs.NewLabel("TextPartsTitle", "Parts")
	TextPartsTitle.Typography = theme.UITextStyleOverline
	TextPartsCard.AddChild(TextPartsTitle)
	TextPartsBox := inputs.NewContainer("TextPartsBox")
	catalog.ApplyVariant(TextPartsBox, "Container", "Plain")
	TextPartsBox.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	TextPartsCard.AddChild(TextPartsBox)
	TextPartsAdd := inputs.NewButton("TextPartsAdd", "Add part")
	catalog.ApplyVariant(TextPartsAdd, "Button", "Text")
	TextPartsAdd.SetIconName("add")
	TextPartsCard.AddChild(TextPartsAdd)
	TextPartsPreviewBox := inputs.NewContainer("TextPartsPreviewBox")
	catalog.ApplyVariant(TextPartsPreviewBox, "Container", "Plain")
	TextPartsPreviewBox.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	TextPartsPreview := inputs.NewList("TextPartsPreview")
	TextPartsPreview.SuppressHeader = true
	TextPartsPreviewBox.AddChild(TextPartsPreview)
	TextPartsCard.AddChild(TextPartsPreviewBox)
	TextPartsCaption := inputs.NewLabel("TextPartsCaption", "Sorting and filtering use the column's own field.")
	TextPartsCaption.Typography = theme.UITextStyleCaption
	TextPartsCard.AddChild(TextPartsCaption)
	HeaderCard.AddChild(TextPartsCard)
	CellWidgetCard := inputs.NewContainer("CellWidgetCard")
	catalog.ApplyVariant(CellWidgetCard, "Container", "Plain")
	CellWidgetCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	CellWidgetCard.SetVisible(false)
	CellWidgetCombo := inputs.NewComboBox("CellWidgetCombo", []string{})
	CellWidgetCombo.SetLabel("Widget")
	CellWidgetCard.AddChild(CellWidgetCombo)
	CellPropsBox := inputs.NewContainer("CellPropsBox")
	catalog.ApplyVariant(CellPropsBox, "Container", "Plain")
	CellPropsBox.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	CellWidgetCard.AddChild(CellPropsBox)
	CellPropsAdd := inputs.NewButton("CellPropsAdd", "Add mapping")
	catalog.ApplyVariant(CellPropsAdd, "Button", "Text")
	CellWidgetCard.AddChild(CellPropsAdd)
	HeaderCard.AddChild(CellWidgetCard)
	OptionScopeCard := inputs.NewContainer("OptionScopeCard")
	catalog.ApplyVariant(OptionScopeCard, "Container", "Plain")
	OptionScopeCard.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	OptionScopeCard.SetVisible(false)
	OptionScopeFieldCombo := inputs.NewComboBox("OptionScopeFieldCombo", []string{})
	OptionScopeFieldCombo.SetLabel("Offer rows where")
	OptionScopeCard.AddChild(OptionScopeFieldCombo)
	OptionScopeValueCombo := inputs.NewComboBox("OptionScopeValueCombo", []string{})
	OptionScopeValueCombo.SetLabel("is")
	OptionScopeCard.AddChild(OptionScopeValueCombo)
	HeaderCard.AddChild(OptionScopeCard)
	SizingCombo := inputs.NewComboBox("SizingCombo", []string{"Auto", "Content", "Fixed", "Stretch"})
	SizingCombo.SetLabel("Sizing")
	HeaderCard.AddChild(SizingCombo)
	TotalCombo := inputs.NewComboBox("TotalCombo", []string{"None", "Sum", "Count", "Average", "Min", "Max"})
	TotalCombo.SetHelperText("Shown when the table's Totals row is on.")
	TotalCombo.SetLabel("Total")
	HeaderCard.AddChild(TotalCombo)
	Container2 := inputs.NewContainer("Container2")
	catalog.ApplyVariant(Container2, "Container", "Plain")
	Container2.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	WidthInput := inputs.NewNumberInput("WidthInput")
	WidthInput.SetLabel("Width")
	Container2.AddChild(WidthInput)
	FlexInput := inputs.NewNumberInput("FlexInput")
	FlexInput.SetLabel("Flex")
	Container2.AddChild(FlexInput)
	HeaderCard.AddChild(Container2)
	Container3 := inputs.NewContainer("Container3")
	catalog.ApplyVariant(Container3, "Container", "Plain")
	Container3.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	MinWidthInput := inputs.NewNumberInput("MinWidthInput")
	MinWidthInput.SetLabel("Min Width")
	Container3.AddChild(MinWidthInput)
	MaxWidthInput := inputs.NewNumberInput("MaxWidthInput")
	MaxWidthInput.SetLabel("Max Width * 0 = None")
	Container3.AddChild(MaxWidthInput)
	HeaderCard.AddChild(Container3)
	AlignLabel := inputs.NewLabel("AlignLabel", "Alignment")
	AlignLabel.Typography = theme.UITextStyleOverline
	HeaderCard.AddChild(AlignLabel)
	AlignmentRadio := inputs.NewButtonGroup("AlignmentRadio", theme.ButtonOutlined)
	catalog.ApplyVariant(AlignmentRadio, "ButtonGroup", "Segmented")
	AlignmentRadio.AddButton("AlignmentRadio_btn_0", "Left")
	AlignmentRadio.AddButton("AlignmentRadio_btn_1", "Center")
	AlignmentRadio.AddButton("AlignmentRadio_btn_2", "Right")
	AlignmentRadio.SetStretch(10, 0)
	HeaderCard.AddChild(AlignmentRadio)
	HeaderToggleCard := inputs.NewContainer("HeaderToggleCard")
	catalog.ApplyVariant(HeaderToggleCard, "Container", "Plain")
	HeaderToggleCard.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	HeaderToggleCard.SetLayoutCrossAlign(core.AlignCenter)
	ShowHeaderSwitch_label := inputs.NewLabel("ShowHeaderSwitch-label", "Show header")
	HeaderToggleCard.AddChild(ShowHeaderSwitch_label)
	ShowHeaderSwitch := inputs.NewButtonGroup("ShowHeaderSwitch", 0)
	catalog.ApplyVariant(ShowHeaderSwitch, "ButtonGroup", "Switch")
	ShowHeaderSwitch.AddButton("ShowHeaderSwitch_btn_0", "Off")
	ShowHeaderSwitch.AddButton("ShowHeaderSwitch_btn_1", "On")
	HeaderToggleCard.AddChild(ShowHeaderSwitch)
	HeaderCard.AddChild(HeaderToggleCard)
	TogglesCard := inputs.NewContainer("TogglesCard")
	catalog.ApplyVariant(TogglesCard, "Container", "Plain")
	TogglesCard.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	TogglesCard.SetLayoutCrossAlign(core.AlignCenter)
	SortableSwitch_label := inputs.NewLabel("SortableSwitch-label", "Sortable")
	TogglesCard.AddChild(SortableSwitch_label)
	SortableSwitch := inputs.NewButtonGroup("SortableSwitch", 0)
	catalog.ApplyVariant(SortableSwitch, "ButtonGroup", "Switch")
	SortableSwitch.AddButton("SortableSwitch_btn_0", "Off")
	SortableSwitch.AddButton("SortableSwitch_btn_1", "On")
	TogglesCard.AddChild(SortableSwitch)
	ResizableSwitch_label := inputs.NewLabel("ResizableSwitch-label", "Resizable")
	TogglesCard.AddChild(ResizableSwitch_label)
	ResizableSwitch := inputs.NewButtonGroup("ResizableSwitch", 0)
	catalog.ApplyVariant(ResizableSwitch, "ButtonGroup", "Switch")
	ResizableSwitch.AddButton("ResizableSwitch_btn_0", "Off")
	ResizableSwitch.AddButton("ResizableSwitch_btn_1", "On")
	TogglesCard.AddChild(ResizableSwitch)
	HeaderCard.AddChild(TogglesCard)
	columnDisplayForm.AddChild(HeaderCard)
	EditingCard := inputs.NewContainer("EditingCard")
	catalog.ApplyVariant(EditingCard, "Container", "Plain")
	EditingCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	EditingTitle := inputs.NewLabel("EditingTitle", "Editing")
	EditingTitle.Typography = theme.UITextStyleOverline
	EditingCard.AddChild(EditingTitle)
	EditorCard := NewColumnEditorForm("column-editor-form")
	EditingCard.AddChild(EditorCard)
	columnDisplayForm.AddChild(EditingCard)

	// Wires
	ResizableSwitch.SubscribeChanged(func(v int) { columnDisplayForm.onResizable(v) })
	ShowHeaderSwitch.SubscribeChanged(func(v int) { columnDisplayForm.onShowHeader(v) })
	ValuesSuggest.SubscribeClicked(func() { columnDisplayForm.onValuesSuggest() })
	ValuesConfirm.SubscribeClicked(func() { columnDisplayForm.onValuesConfirm() })
	ValuesDiscard.SubscribeClicked(func() { columnDisplayForm.onValuesDiscard() })
	ValuesRescan.SubscribeClicked(func() { columnDisplayForm.onValuesRescan() })
}

// cellPropRowTemplate is the CellPropsBox item template: one stamped instance
// per mapped prop, in name order (the source carries the sorted prop names,
// so construction order is the row order). The row offers the still-unmapped
// props beside its own (a prop maps at most one field) and the row fields
// beside its own mapped one — a stored field the table no longer offers stays
// selectable so it is never silently dropped. Instances rebuild on every
// reseed, so the updater binds once around the row the source delivers.
func (columnDisplayForm *ColumnDisplayForm) cellPropRowTemplate() inputs.ItemTemplate {
	seq := 0
	return func() (core.Widget, func(data.Row)) {
		idx := seq
		seq++
		row := inputs.NewContainer(fmt.Sprintf("CellPropRow%d", idx))
		row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
		done := false
		update := func(r data.Row) {
			if done {
				return
			}
			done = true
			prop := r.Label
			field := columnDisplayForm.cellProps[prop]
			// The row's own prop heads the options (a stored prop the widget
			// no longer declares still shows what will be pruned on the next
			// pick), followed by every still-unmapped bindable prop — a prop
			// maps one field, so mapped ones are not offered twice.
			propOpts := []string{prop}
			for _, p := range columnDisplayForm.cellPropNames {
				if p != prop {
					if _, mapped := columnDisplayForm.cellProps[p]; !mapped {
						propOpts = append(propOpts, p)
					}
				}
			}
			propCombo := inputs.NewComboBox(fmt.Sprintf("CellPropName%d", idx), propOpts)
			propCombo.SetLabel("Prop")
			propCombo.Trigger().SetSize(theme.TextInputSizeSmall)
			propCombo.Selected = 0
			fieldOpts := append([]string(nil), columnDisplayForm.cellFields...)
			if field != "" && indexOfString(fieldOpts, field) < 0 {
				fieldOpts = append(fieldOpts, field)
			}
			fieldCombo := inputs.NewComboBox(fmt.Sprintf("CellPropField%d", idx), fieldOpts)
			fieldCombo.SetLabel("Field")
			fieldCombo.Trigger().SetSize(theme.TextInputSizeSmall)
			fieldCombo.Selected = indexOfString(fieldOpts, field)
			remove := inputs.NewButton(fmt.Sprintf("CellPropRemove%d", idx), "")
			catalog.ApplyVariant(remove, "Button", "Close")
			remove.SetStartIcon(theme.IconClose)
			remove.Tooltip = "Remove"
			row.AddChild(propCombo)
			row.AddChild(fieldCombo)
			row.AddChild(remove)

			cr := &cellPropRow{prop: prop, propCombo: propCombo, fieldCombo: fieldCombo}
			propCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) { columnDisplayForm.retargetCellProp(cr, ev.Value) })
			fieldCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) { columnDisplayForm.remapCellProp(cr, ev.Value) })
			remove.SubscribeClicked(func() { columnDisplayForm.removeCellProp(cr) })
		}
		return row, update
	}
}

// valueIconRowTemplate is the ValueIconBox item template: one stamped instance
// per value in display order (the source carries the ordered values, so
// construction order is the row order). A mapped row has two lines: the raw
// value, its Label box, Icon picker, Tone combo (every tone as its own chip)
// and, for an Icon column, a Colour swatch; then the live preview chip, the
// From marker and the row's buttons. An Unmapped row has no editors: the value,
// a neutral preview, its From marker and Map / Add to list.
func (columnDisplayForm *ColumnDisplayForm) valueIconRowTemplate() inputs.ItemTemplate {
	seq := 0
	return func() (core.Widget, func(data.Row)) {
		idx := seq
		seq++
		row := inputs.NewContainer(fmt.Sprintf("ValueIconRow%d", idx))
		row.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		done := false
		update := func(r data.Row) {
			if done {
				return
			}
			done = true
			value := r.Label
			e := columnDisplayForm.valueEntry(value)
			chipStyle := columnDisplayForm.chipStyle
			top := inputs.NewContainer(fmt.Sprintf("ValueIconTop%d", idx))
			top.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
			top.SetLayoutCrossAlign(core.AlignCenter)
			bottom := inputs.NewContainer(fmt.Sprintf("ValueIconBottom%d", idx))
			bottom.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
			bottom.SetLayoutCrossAlign(core.AlignCenter)
			row.AddChild(top)
			row.AddChild(bottom)
			name := inputs.NewLabel(fmt.Sprintf("ValueIconValue%d", idx), value)
			name.SetFixedSize(theme.Active().Tokens.Space(22), 0)
			top.AddChild(name)
			preview := inputs.NewStatusChip(fmt.Sprintf("ValuePreview%d", idx), "", "", inputs.ToneNeutral)
			columnDisplayForm.previews[value] = preview
			if !e.Unmapped {
				labelBox := inputs.NewTextInput(fmt.Sprintf("ValueLabel%d", idx))
				labelBox.SetSize(theme.TextInputSizeSmall)
				labelBox.SetPlaceholder(value)
				labelBox.SetText(e.Label)
				labelBox.SetFixedSize(theme.Active().Tokens.Space(26), 0)
				labelBox.SubscribeChanged(func(s string) { columnDisplayForm.onValueLabelTyped(value, s) })
				top.AddChild(labelBox)
				picker := iconPickerCell(fmt.Sprintf("ValueIconPicker%d", idx), e.Icon, theme.Active().Tokens.Space(34), func(picked string) {
					columnDisplayForm.onValueIconPicked(value, picked)
				})
				top.AddChild(picker)
				tone := inputs.NewComboBox(fmt.Sprintf("ValueTone%d", idx), nil)
				tone.SetOptionPairs(toneOptions())
				tone.SortOptions = false
				tone.Trigger().SetSize(theme.TextInputSizeSmall)
				tone.Selected = int(e.Tone)
				tone.SetFixedSize(theme.Active().Tokens.Space(28), 0)
				tone.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
					if ev.Index >= 0 && ev.Index < len(inputs.Tones()) {
						columnDisplayForm.onValueTonePicked(value, inputs.Tones()[ev.Index])
					}
				})
				top.AddChild(tone)
				if !chipStyle {
					swatch := inputs.NewColorField(fmt.Sprintf("ValueIconColor%d", idx))
					swatch.UseCellVariant()
					swatch.SetFixedSize(theme.Active().Tokens.Space(32), 0)
					swatch.SetColorValue(columnDisplayForm.valueColorFor(value))
					swatch.SubscribeColorValueChanged(func(cv theme.ColorValue) {
						columnDisplayForm.onValueColorPicked(value, cv)
					})
					top.AddChild(swatch)
				}
			}
			bottom.AddChild(preview)
			if !e.Unmapped {
				columnDisplayForm.refreshPreview(value)
			}
			if e.From != "" {
				from := inputs.NewLabel(fmt.Sprintf("ValueFrom%d", idx), e.From)
				from.Typography = theme.UITextStyleCaption
				bottom.AddChild(from)
			}
			if e.Unmapped {
				text, fn := "Add to list", columnDisplayForm.onValueAdd
				if strings.HasPrefix(e.From, "schema") {
					text, fn = "Map", columnDisplayForm.onValueMap
				}
				btn := inputs.NewButton(fmt.Sprintf("ValueMap%d", idx), text)
				catalog.ApplyVariant(btn, "Button", "Text")
				btn.SubscribeClicked(func() { fn(value) })
				bottom.AddChild(btn)
			} else if e.From == "not in schema" || (columnDisplayForm.readout != nil && columnDisplayForm.readout.Removable) {
				remove := inputs.NewButton(fmt.Sprintf("ValueRemove%d", idx), "")
				catalog.ApplyVariant(remove, "Button", "Close")
				remove.SetStartIcon(theme.IconClose)
				remove.Tooltip = "Remove from list"
				remove.SubscribeClicked(func() { columnDisplayForm.onValueRemove(value) })
				bottom.AddChild(remove)
			}
		}
		return row, update
	}
}

// textPartRowTemplate is the TextPartsBox item template: one stamped instance
// per part, in order (the source carries the part indexes, so construction
// order is the row order). Each row offers the table's row fields (a stored
// field the table no longer offers stays selectable), the four text styles, a
// separator, and Move up / Move down / Remove buttons — each hidden where it
// cannot act (no Move up on the first row, no Move down on the last, no Remove
// on the only part, no Separator on the first row, which never draws).
// Instances rebuild on every structural edit, so the updater binds once.
func (columnDisplayForm *ColumnDisplayForm) textPartRowTemplate() inputs.ItemTemplate {
	seq := 0
	return func() (core.Widget, func(data.Row)) {
		idx := seq
		seq++
		row := inputs.NewContainer(fmt.Sprintf("TextPartRow%d", idx))
		row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
		done := false
		update := func(r data.Row) {
			if done {
				return
			}
			done = true
			parts := columnDisplayForm.textParts
			if idx >= len(parts) {
				return
			}
			part := parts[idx]
			fieldOpts := append([]string(nil), columnDisplayForm.partFields...)
			if part.Field != "" && indexOfString(fieldOpts, part.Field) < 0 {
				fieldOpts = append(fieldOpts, part.Field)
			}
			fieldCombo := inputs.NewComboBox(fmt.Sprintf("TextPartField%d", idx), fieldOpts)
			fieldCombo.SetLabel("Field")
			fieldCombo.Trigger().SetSize(theme.TextInputSizeSmall)
			fieldCombo.Selected = indexOfString(fieldOpts, part.Field)
			styleCombo := inputs.NewComboBox(fmt.Sprintf("TextPartStyle%d", idx), textPartStyleOptions)
			styleCombo.SetLabel("Style")
			styleCombo.Trigger().SetSize(theme.TextInputSizeSmall)
			styleCombo.Selected = max(indexOfString(textPartStyleOptions, part.Style), 0)
			sep := inputs.NewTextInput(fmt.Sprintf("TextPartSeparator%d", idx))
			sep.SetLabel("Separator")
			sep.SetSize(theme.TextInputSizeSmall)
			sep.SetPlaceholder("gap")
			sep.SetText(part.Separator)
			sep.SetVisible(idx > 0)
			up := inputs.NewButton(fmt.Sprintf("TextPartUp%d", idx), "")
			catalog.ApplyVariant(up, "Button", "Icon")
			up.SetStartIcon(theme.IconArrowUp)
			up.Tooltip = "Move up"
			up.SetVisible(idx > 0)
			down := inputs.NewButton(fmt.Sprintf("TextPartDown%d", idx), "")
			catalog.ApplyVariant(down, "Button", "Icon")
			down.SetStartIcon(theme.IconArrowDown)
			down.Tooltip = "Move down"
			down.SetVisible(idx < len(parts)-1)
			remove := inputs.NewButton(fmt.Sprintf("TextPartRemove%d", idx), "")
			catalog.ApplyVariant(remove, "Button", "Close")
			remove.SetStartIcon(theme.IconClose)
			remove.Tooltip = "Remove"
			remove.SetVisible(len(parts) > 1)
			row.AddChild(fieldCombo)
			row.AddChild(styleCombo)
			row.AddChild(sep)
			row.AddChild(up)
			row.AddChild(down)
			row.AddChild(remove)

			fieldCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) { columnDisplayForm.setTextPartField(idx, ev.Value) })
			styleCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) { columnDisplayForm.setTextPartStyle(idx, ev.Value) })
			sep.SubscribeChanged(func(s string) { columnDisplayForm.setTextPartSeparator(idx, s) })
			up.SubscribeClicked(func() { columnDisplayForm.moveTextPart(idx, -1) })
			down.SubscribeClicked(func() { columnDisplayForm.moveTextPart(idx, 1) })
			remove.SubscribeClicked(func() { columnDisplayForm.removeTextPart(idx) })
		}
		return row, update
	}
}
