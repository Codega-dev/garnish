package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (timelineBindPanel *TimelineBindPanel) Build() {
	timelineBindPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	TimelinePrompt := inputs.NewLabel("TimelinePrompt", "Which fields fill each event?")
	TimelinePrompt.Typography = theme.UITextStyleTitle
	timelineBindPanel.AddChild(TimelinePrompt)
	TimelineActor := inputs.NewComboBox("TimelineActor", []string{})
	TimelineActor.SetComboVariant(inputs.ComboAutocomplete)
	TimelineActor.SetLabel("Actor")
	TimelineActor.SetPlaceholder("None")
	timelineBindPanel.AddChild(TimelineActor)
	TimelineActorRow := NewBindRow("TimelineActorRow")
	TimelineActorRow.SetVisible(false)
	timelineBindPanel.AddChild(TimelineActorRow)
	TimelineAction := inputs.NewComboBox("TimelineAction", []string{})
	TimelineAction.SetComboVariant(inputs.ComboAutocomplete)
	TimelineAction.SetLabel("Action")
	TimelineAction.SetPlaceholder("None")
	timelineBindPanel.AddChild(TimelineAction)
	TimelineActionRow := NewBindRow("TimelineActionRow")
	TimelineActionRow.SetVisible(false)
	timelineBindPanel.AddChild(TimelineActionRow)
	TimelineTarget := inputs.NewComboBox("TimelineTarget", []string{})
	TimelineTarget.SetComboVariant(inputs.ComboAutocomplete)
	TimelineTarget.SetLabel("Target")
	TimelineTarget.SetPlaceholder("None")
	timelineBindPanel.AddChild(TimelineTarget)
	TimelineTargetRow := NewBindRow("TimelineTargetRow")
	TimelineTargetRow.SetVisible(false)
	timelineBindPanel.AddChild(TimelineTargetRow)
	TimelineTitle := inputs.NewComboBox("TimelineTitle", []string{})
	TimelineTitle.SetComboVariant(inputs.ComboAutocomplete)
	TimelineTitle.SetLabel("Title")
	TimelineTitle.SetPlaceholder("None")
	timelineBindPanel.AddChild(TimelineTitle)
	TimelineTitleRow := NewBindRow("TimelineTitleRow")
	TimelineTitleRow.SetVisible(false)
	timelineBindPanel.AddChild(TimelineTitleRow)
	TimelineBody := inputs.NewComboBox("TimelineBody", []string{})
	TimelineBody.SetComboVariant(inputs.ComboAutocomplete)
	TimelineBody.SetLabel("Body")
	TimelineBody.SetPlaceholder("None")
	timelineBindPanel.AddChild(TimelineBody)
	TimelineBodyRow := NewBindRow("TimelineBodyRow")
	TimelineBodyRow.SetVisible(false)
	timelineBindPanel.AddChild(TimelineBodyRow)
	TimelineTime := inputs.NewComboBox("TimelineTime", []string{})
	TimelineTime.SetComboVariant(inputs.ComboAutocomplete)
	TimelineTime.SetLabel("Time")
	TimelineTime.SetPlaceholder("None")
	timelineBindPanel.AddChild(TimelineTime)
	TimelineTimeRow := NewBindRow("TimelineTimeRow")
	TimelineTimeRow.SetVisible(false)
	timelineBindPanel.AddChild(TimelineTimeRow)
	TimelineMark := inputs.NewComboBox("TimelineMark", []string{})
	TimelineMark.SetComboVariant(inputs.ComboAutocomplete)
	TimelineMark.SetLabel("Mark")
	TimelineMark.SetPlaceholder("None")
	timelineBindPanel.AddChild(TimelineMark)
	TimelineMarkRow := NewBindRow("TimelineMarkRow")
	TimelineMarkRow.SetVisible(false)
	timelineBindPanel.AddChild(TimelineMarkRow)
	TimelineHint := inputs.NewLabel("TimelineHint", "")
	TimelineHint.Typography = theme.UITextStyleCaption
	TimelineHint.Wrap = true
	timelineBindPanel.AddChild(TimelineHint)
	MarksPrompt := inputs.NewLabel("MarksPrompt", "Which values get an icon and a tone?")
	MarksPrompt.Typography = theme.UITextStyleTitle
	timelineBindPanel.AddChild(MarksPrompt)
	TimelineMarks := inputs.NewContainer("TimelineMarks")
	TimelineMarks.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	TimelineMarks.SetVisible(false)
	timelineBindPanel.AddChild(TimelineMarks)
	MarksHint := inputs.NewLabel("MarksHint", "")
	MarksHint.Typography = theme.UITextStyleCaption
	MarksHint.Wrap = true
	timelineBindPanel.AddChild(MarksHint)
}
