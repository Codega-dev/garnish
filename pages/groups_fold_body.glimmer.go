// Edit this file visually:
//
//	GARNISH_OPEN=pages/groups_fold_body.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (groupsFoldBody *GroupsFoldBody) Build() {
	groupsFoldBody.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	groups_fold_target := inputs.NewComboBox("groups-fold-target", []string{})
	groupsFoldBody.AddChild(groups_fold_target)
	groups_fold_blast := inputs.NewLabel("groups-fold-blast", "")
	groups_fold_blast.Typography = theme.UITextStyleCaption
	groupsFoldBody.AddChild(groups_fold_blast)
	groups_fold_status := inputs.NewLabel("groups-fold-status", "")
	groups_fold_status.Typography = theme.UITextStyleCaption
	groupsFoldBody.AddChild(groups_fold_status)
}
