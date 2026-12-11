package cards

import (
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (createTicket *CreateTicket) Build() {
	createTicket.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Dialog1 := dialogs.NewDialog("Dialog1")
	createTicket.AddChild(Dialog1)
}
