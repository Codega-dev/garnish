package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (columnActionForm *ColumnActionForm) Build() {
	columnActionForm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	colaction_label := inputs.NewTextInput("colaction-label")
	colaction_label.SetLabel("Button label")
	columnActionForm.AddChild(colaction_label)
	colaction_icon := inputs.NewTextInput("colaction-icon")
	colaction_icon.SetLabel("Icon")
	columnActionForm.AddChild(colaction_icon)
}
