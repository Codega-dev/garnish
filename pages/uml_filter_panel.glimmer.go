package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// The page fills the checkbox's options and selection through SetGroups
// once an import derives the groups, and the wire below routes every
// change to the page's OnSelection callback.
func (umlFilterPanel *UmlFilterPanel) Build() {
	umlFilterPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	uml_filter_title := inputs.NewLabel("uml-filter-title", "Groups")
	umlFilterPanel.AddChild(uml_filter_title)
	uml_filter_checks := inputs.NewCheckbox("uml-filter-checks", []string{})
	umlFilterPanel.AddChild(uml_filter_checks)

	// Wires
	uml_filter_checks.SubscribeChanged(func(v []int) { umlFilterPanel.selectionChanged(v) })
}
