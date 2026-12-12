package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (bindFilterPanel *BindFilterPanel) Build() {
	bindFilterPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	FilterPrompt := inputs.NewLabel("FilterPrompt", "Which rows show")
	FilterPrompt.Typography = theme.UITextStyleTitle
	bindFilterPanel.AddChild(FilterPrompt)
	AudienceCard := inputs.NewContainer("AudienceCard")
	AudienceCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	AudienceCard.SetVisible(false)
	AudiencePrompt := inputs.NewLabel("AudiencePrompt", "Who are the notices for?")
	AudiencePrompt.Typography = theme.UITextStyleTitle
	AudienceCard.AddChild(AudiencePrompt)
	AudienceRadio := inputs.NewRadioButton("AudienceRadio", []string{"All notices", "Server-wide", "My group", "Addressed to me"})
	AudienceCard.AddChild(AudienceRadio)
	HideDismissedLabel := inputs.NewLabel("HideDismissedLabel", "Hide dismissed")
	AudienceCard.AddChild(HideDismissedLabel)
	HideDismissedHost := inputs.NewContainer("HideDismissedHost")
	HideDismissedHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	HideDismissed := inputs.NewButtonGroup("HideDismissed", 0)
	catalog.ApplyVariant(HideDismissed, "ButtonGroup", "Switch")
	HideDismissed.AddButton("HideDismissed_btn_0", "Off")
	HideDismissed.AddButton("HideDismissed_btn_1", "On")
	HideDismissedHost.AddChild(HideDismissed)
	AudienceCard.AddChild(HideDismissedHost)
	UnreadOnlyLabel := inputs.NewLabel("UnreadOnlyLabel", "Unread only")
	AudienceCard.AddChild(UnreadOnlyLabel)
	UnreadOnlyHost := inputs.NewContainer("UnreadOnlyHost")
	UnreadOnlyHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	UnreadOnly := inputs.NewButtonGroup("UnreadOnly", 0)
	catalog.ApplyVariant(UnreadOnly, "ButtonGroup", "Switch")
	UnreadOnly.AddButton("UnreadOnly_btn_0", "Off")
	UnreadOnly.AddButton("UnreadOnly_btn_1", "On")
	UnreadOnlyHost.AddChild(UnreadOnly)
	AudienceCard.AddChild(UnreadOnlyHost)
	AudienceHelp := inputs.NewLabel("AudienceHelp", "Visibility is enforced by the server — these clauses only choose which of your notices to show.")
	AudienceHelp.Typography = theme.UITextStyleCaption
	AudienceHelp.Wrap = true
	AudienceCard.AddChild(AudienceHelp)
	bindFilterPanel.AddChild(AudienceCard)
	ClausesHost := inputs.NewContainer("ClausesHost")
	ClausesHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	bindFilterPanel.AddChild(ClausesHost)
	ClausesCaption := inputs.NewLabel("ClausesCaption", "")
	ClausesCaption.SetVisible(false)
	ClausesCaption.Typography = theme.UITextStyleCaption
	ClausesCaption.Wrap = true
	bindFilterPanel.AddChild(ClausesCaption)
	AddCond := inputs.NewButton("AddCond", "Add condition")
	catalog.ApplyVariant(AddCond, "Button", "Text")
	bindFilterPanel.AddChild(AddCond)
	FilterCount := inputs.NewLabel("FilterCount", "")
	FilterCount.Typography = theme.UITextStyleCaption
	bindFilterPanel.AddChild(FilterCount)
	SeriesFilterHost := inputs.NewContainer("SeriesFilterHost")
	SeriesFilterHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	SeriesFilterHost.SetVisible(false)
	SeriesFilterHost.SetStretch(1, 0)
	SeriesFilterEd := inputs.NewRuleEditor("SeriesFilterEd", nil, predicate.Node{})
	SeriesFilterHost.AddChild(SeriesFilterEd)
	bindFilterPanel.AddChild(SeriesFilterHost)
	SeriesEmptyRow := inputs.NewContainer("SeriesEmptyRow")
	SeriesEmptyRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	SeriesEmptyRow.SetLayoutCrossAlign(core.AlignCenter)
	SeriesEmptyRow.SetVisible(false)
	SeriesEmptyLabel := inputs.NewLabel("SeriesEmptyLabel", "When empty")
	SeriesEmptyRow.AddChild(SeriesEmptyLabel)
	SeriesEmpty := inputs.NewComboBox("SeriesEmpty", []string{"Draw whole series", "Draw nothing"})
	SeriesEmpty.SetLabel("Empty selection")
	SeriesEmptyRow.AddChild(SeriesEmpty)
	bindFilterPanel.AddChild(SeriesEmptyRow)
	SeriesFilterHelp := inputs.NewLabel("SeriesFilterHelp", "")
	SeriesFilterHelp.SetVisible(false)
	SeriesFilterHelp.Typography = theme.UITextStyleCaption
	SeriesFilterHelp.Wrap = true
	bindFilterPanel.AddChild(SeriesFilterHelp)
}
