package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (templateTicketPanel *TemplateTicketPanel) Build() {
	templateTicketPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	templateTicketPanel.SetStretch(1, 1)
	template_title := inputs.NewLabel("template-title", "")
	template_title.SetSelectable(true)
	template_title.Typography = theme.UITextStyleTitle
	templateTicketPanel.AddChild(template_title)
	template_kind := inputs.NewLabel("template-kind", "")
	template_kind.SetSelectable(true)
	template_kind.SetVisible(false)
	templateTicketPanel.AddChild(template_kind)
	template_body := inputs.NewLabel("template-body", "")
	template_body.SetSelectable(true)
	template_body.SetVisible(false)
	template_body.Wrap = true
	templateTicketPanel.AddChild(template_body)
	template_fields := inputs.NewLabel("template-fields", "")
	template_fields.SetSelectable(true)
	template_fields.SetVisible(false)
	template_fields.Wrap = true
	templateTicketPanel.AddChild(template_fields)
}
