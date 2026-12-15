package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (stepHeaderSection *StepHeaderSection) Build() {
	stepHeaderSection.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_stephdr_hdr := inputs.NewLabel("ip-stephdr-hdr", "Step")
	ip_stephdr_hdr.Typography = theme.UITextStyleOverline
	stepHeaderSection.AddChild(ip_stephdr_hdr)
	ed_stephdr_label := inputs.NewTextInput("ed_stephdr_label")
	ed_stephdr_label.SetLabel("Label")
	ed_stephdr_label.SetSize(theme.TextInputSizeSmall)
	stepHeaderSection.AddChild(ed_stephdr_label)
}
