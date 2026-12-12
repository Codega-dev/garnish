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
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (columnEditorForm *ColumnEditorForm) Build() {
	columnEditorForm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	columnEditorForm.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	columnEditorForm.SetFixedSize(400+2*theme.Active().Tokens.Space(2), 0)
	EditorKindCombo := inputs.NewComboBox("EditorKindCombo", []string{"None (read-only)", "Text", "Number", "Choice", "Checkbox"})
	EditorKindCombo.SetLabel("Editor")
	columnEditorForm.AddChild(EditorKindCombo)
	NoEditorCaption := inputs.NewLabel("NoEditorCaption", "No editor: the cell is read-only.")
	NoEditorCaption.Typography = theme.UITextStyleCaption
	columnEditorForm.AddChild(NoEditorCaption)
	OptionsCard := inputs.NewContainer("OptionsCard")
	catalog.ApplyVariant(OptionsCard, "Container", "Plain")
	OptionsCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	OptionsCaption := inputs.NewLabel("OptionsCaption", "Static list")
	OptionsCaption.Typography = theme.UITextStyleOverline
	OptionsCard.AddChild(OptionsCaption)
	OptionsChips := inputs.NewChipInput("OptionsChips")
	OptionsChips.SetLabel("Options")
	OptionsChips.SetPlaceholder("Type an option, press Enter")
	OptionsCard.AddChild(OptionsChips)
	OptionsFromCaption := inputs.NewLabel("OptionsFromCaption", "From the column's values")
	OptionsFromCaption.Typography = theme.UITextStyleCaption
	OptionsCard.AddChild(OptionsFromCaption)
	OptionsFromBox := inputs.NewContainer("OptionsFromBox")
	catalog.ApplyVariant(OptionsFromBox, "Container", "Plain")
	OptionsFromBox.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitTight), theme.Active().Tokens.Space(theme.GapUnitTight)))
	OptionsFromBox.SetVisible(false)
	OptionsFromChip := inputs.NewChip("OptionsFromChip", "")
	catalog.ApplyVariant(OptionsFromChip, "Chip", "Soft")
	OptionsFromChip.SetChipSize(inputs.ChipSizeSmall)
	OptionsFromBox.AddChild(OptionsFromChip)
	OptionsCard.AddChild(OptionsFromBox)
	columnEditorForm.AddChild(OptionsCard)
	NumberCard := inputs.NewContainer("NumberCard")
	catalog.ApplyVariant(NumberCard, "Container", "Plain")
	NumberCard.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	MinInput := inputs.NewTextInput("MinInput")
	MinInput.SetLabel("Min")
	MinInput.SetPlaceholder("no bound")
	MinInput.SetSize(theme.TextInputSizeSmall)
	NumberCard.AddChild(MinInput)
	MaxInput := inputs.NewTextInput("MaxInput")
	MaxInput.SetLabel("Max")
	MaxInput.SetPlaceholder("no bound")
	MaxInput.SetSize(theme.TextInputSizeSmall)
	NumberCard.AddChild(MaxInput)
	StepInput := inputs.NewTextInput("StepInput")
	StepInput.SetLabel("Step")
	StepInput.SetPlaceholder("any")
	StepInput.SetSize(theme.TextInputSizeSmall)
	NumberCard.AddChild(StepInput)
	columnEditorForm.AddChild(NumberCard)
	MessageInput := inputs.NewTextInput("MessageInput")
	MessageInput.SetLabel("Error message")
	MessageInput.SetSize(theme.TextInputSizeSmall)
	columnEditorForm.AddChild(MessageInput)
	RequiredBox := inputs.NewCheckbox("RequiredBox", []string{"Required"})
	columnEditorForm.AddChild(RequiredBox)

	// Wires
	EditorKindCombo.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnEditorForm.onKindPicked(v) })
	OptionsChips.SubscribeChanged(func(v []string) { columnEditorForm.setOptions(v) })
	MinInput.SubscribeChanged(func(v string) { columnEditorForm.onMinTyped(v) })
	MaxInput.SubscribeChanged(func(v string) { columnEditorForm.onMaxTyped(v) })
	StepInput.SubscribeChanged(func(v string) { columnEditorForm.onStepTyped(v) })
	MessageInput.SubscribeChanged(func(v string) { columnEditorForm.onMessageTyped(v) })
	RequiredBox.SubscribeChanged(func(_ []int) { columnEditorForm.onRequiredToggled() })

	// Data
	columnEditorForm.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var ColumnEditorFormOptionsFromDataset = models.Dataset{
	Name:       "optionsFrom",
	Target:     "OptionsFromBox",
	SourceFunc: &models.FuncSource{Recv: "ColumnEditorForm", Name: "OptionsFromSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "OptionsFromChip", Column: "value", Field: "Label"},
	},
	SampleRows: []map[string]any{
		{"value": "open"},
		{"value": "done"},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (columnEditorForm *ColumnEditorForm) bindData() {
	OptionsFromBox, _ := core.FindByID(columnEditorForm, "OptionsFromBox").(*inputs.Container)

	// OptionsFromBox ← ColumnEditorFormOptionsFromDataset
	OptionsFromBox.SetSource(columnEditorForm.OptionsFromSource(), func() (core.Widget, func(data.Row)) {
		OptionsFromChip := inputs.NewChip("OptionsFromChip", "")
		catalog.ApplyVariant(OptionsFromChip, "Chip", "Soft")
		OptionsFromChip.SetChipSize(inputs.ChipSizeSmall)
		return OptionsFromChip, func(r data.Row) {
			databinding.SetWidgetField(OptionsFromChip, "Chip", "Label", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
	})
}
