package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (printSection *PrintSection) Build() {
	ed_print_hdr := inputs.NewLabel("ed_print_hdr", "Print")
	ed_print_hdr.Typography = theme.UITextStyleOverline
	printSection.AddChild(ed_print_hdr)
	ed_print_PrintBreakBefore := inputs.NewCheckbox("ed_print_PrintBreakBefore", []string{"Break before"})
	printSection.AddChild(ed_print_PrintBreakBefore)
	ed_print_PrintBreakAfter := inputs.NewCheckbox("ed_print_PrintBreakAfter", []string{"Break after"})
	printSection.AddChild(ed_print_PrintBreakAfter)
}
