package cards

import (
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// The buttons stamp through Container.SetSource over the specs (see
// SetSpecs): Build declares the host, the binding stamps one icon
// button per spec in spec order.
func (ruleActionCell *RuleActionCell) Build() {
	ruleActionCell.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
}
