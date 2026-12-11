package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (baseTicket *BaseTicket) Build() {
	baseTicket.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	baseTicket.SetStretch(1, 1)
	base_title := inputs.NewLabel("base-title", "Activate a ticket in the table to read it here.")
	base_title.SetSelectable(true)
	base_title.Typography = theme.UITextStyleTitle
	baseTicket.AddChild(base_title)
	base_body := inputs.NewLabel("base-body", "")
	base_body.SetSelectable(true)
	base_body.SetVisible(false)
	base_body.Wrap = true
	baseTicket.AddChild(base_body)
	base_custom := inputs.NewLabel("base-custom", "no custom fields")
	base_custom.SetSelectable(true)
	baseTicket.AddChild(base_custom)
}
