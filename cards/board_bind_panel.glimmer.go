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
func (boardBindPanel *BoardBindPanel) Build() {
	boardBindPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	CardsPrompt := inputs.NewLabel("CardsPrompt", "Which fields fill each card?")
	CardsPrompt.Typography = theme.UITextStyleTitle
	boardBindPanel.AddChild(CardsPrompt)
	BoardTitle := inputs.NewComboBox("BoardTitle", []string{})
	BoardTitle.SetComboVariant(inputs.ComboAutocomplete)
	BoardTitle.SetLabel("Card title")
	BoardTitle.SetPlaceholder("Select a field")
	boardBindPanel.AddChild(BoardTitle)
	BoardTitleRow := NewBindRow("BoardTitleRow")
	BoardTitleRow.SetVisible(false)
	boardBindPanel.AddChild(BoardTitleRow)
	BoardBadge := inputs.NewComboBox("BoardBadge", []string{})
	BoardBadge.SetComboVariant(inputs.ComboAutocomplete)
	BoardBadge.SetLabel("Badge")
	BoardBadge.SetPlaceholder("None")
	boardBindPanel.AddChild(BoardBadge)
	BoardBadgeRow := NewBindRow("BoardBadgeRow")
	BoardBadgeRow.SetVisible(false)
	boardBindPanel.AddChild(BoardBadgeRow)
	BoardLabels := inputs.NewComboBox("BoardLabels", []string{})
	BoardLabels.SetComboVariant(inputs.ComboAutocomplete)
	BoardLabels.SetLabel("Labels")
	BoardLabels.SetPlaceholder("None")
	boardBindPanel.AddChild(BoardLabels)
	BoardLabelsRow := NewBindRow("BoardLabelsRow")
	BoardLabelsRow.SetVisible(false)
	boardBindPanel.AddChild(BoardLabelsRow)
	BoardAssignees := inputs.NewComboBox("BoardAssignees", []string{})
	BoardAssignees.SetComboVariant(inputs.ComboAutocomplete)
	BoardAssignees.SetLabel("Assignees")
	BoardAssignees.SetPlaceholder("None")
	boardBindPanel.AddChild(BoardAssignees)
	BoardAssigneesRow := NewBindRow("BoardAssigneesRow")
	BoardAssigneesRow.SetVisible(false)
	boardBindPanel.AddChild(BoardAssigneesRow)
	BoardColumn := inputs.NewComboBox("BoardColumn", []string{})
	BoardColumn.SetComboVariant(inputs.ComboAutocomplete)
	BoardColumn.SetLabel("Lane key")
	BoardColumn.SetPlaceholder("Select a field")
	boardBindPanel.AddChild(BoardColumn)
	BoardColumnRow := NewBindRow("BoardColumnRow")
	BoardColumnRow.SetVisible(false)
	boardBindPanel.AddChild(BoardColumnRow)
	CardsHint := inputs.NewLabel("CardsHint", "")
	CardsHint.Typography = theme.UITextStyleCaption
	CardsHint.Wrap = true
	boardBindPanel.AddChild(CardsHint)
	LanesPrompt := inputs.NewLabel("LanesPrompt", "Which lanes do cards land in?")
	LanesPrompt.Typography = theme.UITextStyleTitle
	boardBindPanel.AddChild(LanesPrompt)
	BoardLanes := inputs.NewTree("BoardLanes")
	BoardLanes.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Key", MinWidth: 90, Field: "key"}, inputs.TreeColumn{Title: "Title", MinWidth: 110, Field: "title", Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "WIP", Sizing: inputs.ColumnFixed, Width: 60, Field: "wipLimit", Editor: inputs.CellEditor{Kind: inputs.EditNumber, HasMin: true, Step: 1}}})
	BoardLanes.SuppressHierarchy = true
	BoardLanes.HideRoot = true
	BoardLanes.Deletable = true
	BoardLanes.FlatHeader = true
	BoardLanes.SetStretch(1, 1)
	boardBindPanel.AddChild(BoardLanes)
	LaneForm := inputs.NewContainer("LaneForm")
	LaneForm.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	LaneKeyInput := inputs.NewTextInput("LaneKeyInput")
	LaneKeyInput.SetLabel("Key")
	LaneKeyInput.SetPlaceholder("doing")
	LaneForm.AddChild(LaneKeyInput)
	LaneTitleInput := inputs.NewTextInput("LaneTitleInput")
	LaneTitleInput.SetLabel("Title")
	LaneTitleInput.SetPlaceholder("Doing")
	LaneForm.AddChild(LaneTitleInput)
	LaneWipInput := inputs.NewTextInput("LaneWipInput")
	LaneWipInput.SetLabel("WIP")
	LaneWipInput.SetPlaceholder("0")
	LaneForm.AddChild(LaneWipInput)
	AddLane := inputs.NewButton("AddLane", "Add")
	catalog.ApplyVariant(AddLane, "Button", "Text")
	LaneForm.AddChild(AddLane)
	boardBindPanel.AddChild(LaneForm)
	DeriveRow := inputs.NewContainer("DeriveRow")
	DeriveRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	DeriveLanes := inputs.NewButton("DeriveLanes", "Derive lanes")
	catalog.ApplyVariant(DeriveLanes, "Button", "Outlined")
	DeriveRow.AddChild(DeriveLanes)
	LanesNote := inputs.NewLabel("LanesNote", "")
	LanesNote.Typography = theme.UITextStyleCaption
	LanesNote.Wrap = true
	DeriveRow.AddChild(LanesNote)
	boardBindPanel.AddChild(DeriveRow)
	LanesHint := inputs.NewLabel("LanesHint", "")
	LanesHint.Typography = theme.UITextStyleCaption
	LanesHint.Wrap = true
	boardBindPanel.AddChild(LanesHint)
}
