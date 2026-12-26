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
func (reviewPanel *ReviewPanel) Build() {
	reviewPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	reviewPanel.OverflowY = inputs.OverflowAuto
	review_premise := inputs.NewLabel("review-premise", "")
	review_premise.Wrap = true
	review_premise.SetVisible(false)
	reviewPanel.AddChild(review_premise)
	Alert3 := inputs.NewNotificationList("Alert3")
	catalog.ApplyVariant(Alert3, "NotificationList", "Stack")
	Alert3.MaxVisible = 1
	Alert3.Open = false
	reviewPanel.AddChild(Alert3)
	review_actions := inputs.NewContainer("review-actions")
	review_actions.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitDefault), theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_action_group := inputs.NewButtonGroup("review-action-group", 0)
	catalog.ApplyVariant(review_action_group, "ButtonGroup", "Outlined")
	review_action_group.AddButton("review_action_group_btn_0", "Option 1")
	review_action_group.SetVisible(false)
	review_actions.AddChild(review_action_group)
	Spacer2 := inputs.NewSpacer("Spacer2")
	Spacer2.SetStretch(1, 0)
	review_actions.AddChild(Spacer2)
	review_marks_label := inputs.NewLabel("review-marks-label", "Marks")
	review_actions.AddChild(review_marks_label)
	review_marks := inputs.NewButtonGroup("review-marks", 0)
	catalog.ApplyVariant(review_marks, "ButtonGroup", "Switch")
	review_marks.AddButton("review_marks_btn_0", "Off")
	review_marks.AddButton("review_marks_btn_1", "On")
	review_marks.SetSwitchOn(true)
	review_actions.AddChild(review_marks)
	review_zoom := inputs.NewButton("review-zoom", "Preview (p)")
	catalog.ApplyVariant(review_zoom, "Button", "Text")
	review_zoom.SetVisible(false)
	review_actions.AddChild(review_zoom)
	reviewPanel.AddChild(review_actions)
	review_images := inputs.NewContainer("review-images")
	review_images.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_col_a := inputs.NewContainer("review-col-a")
	review_col_a.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	review_col_a.SetStretch(1, 0)
	review_img_a_header := inputs.NewLabel("review-img-a-header", "Current")
	review_col_a.AddChild(review_img_a_header)
	review_img_a := inputs.NewImage("review-img-a", nil)
	review_img_a.SetStretch(1, 1)
	review_col_a.AddChild(review_img_a)
	review_live_a := inputs.NewContainer("review-live-a")
	review_live_a.SetVisible(false)
	review_live_a.SetStretch(1, 0)
	review_col_a.AddChild(review_live_a)
	review_cap_a := inputs.NewLabel("review-cap-a", "asdf")
	review_cap_a.Wrap = true
	review_col_a.AddChild(review_cap_a)
	review_images.AddChild(review_col_a)
	review_col_b := inputs.NewContainer("review-col-b")
	review_col_b.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	review_col_b.SetStretch(1, 0)
	review_img_b_header := inputs.NewLabel("review-img-b-header", "Proposed")
	review_col_b.AddChild(review_img_b_header)
	review_img_b := inputs.NewImage("review-img-b", nil)
	review_img_b.SetStretch(1, 1)
	review_col_b.AddChild(review_img_b)
	review_live_b := inputs.NewContainer("review-live-b")
	review_live_b.SetVisible(false)
	review_col_b.AddChild(review_live_b)
	review_cap_b := inputs.NewLabel("review-cap-b", "asdf")
	review_cap_b.Wrap = true
	review_col_b.AddChild(review_cap_b)
	review_images.AddChild(review_col_b)
	reviewPanel.AddChild(review_images)
	review_evidence := inputs.NewContainer("review-evidence")
	review_evidence.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	review_evidence.SetVisible(false)
	reviewPanel.AddChild(review_evidence)
	review_finding := inputs.NewLabel("review-finding", "")
	review_finding.Wrap = true
	reviewPanel.AddChild(review_finding)
	review_oracle := inputs.NewLabel("review-oracle", "")
	review_oracle.Wrap = true
	reviewPanel.AddChild(review_oracle)
	review_votes := inputs.NewLabel("review-votes", "")
	review_votes.Wrap = true
	reviewPanel.AddChild(review_votes)
	review_chat := inputs.NewChat("review-chat")
	reviewPanel.AddChild(review_chat)
}
