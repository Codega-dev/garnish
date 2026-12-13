package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (inspectorTabBadgeRow *InspectorTabBadgeRow) Build() {
	inspectorTabBadgeRow.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	label := inputs.NewLabel(inspectorTabBadgeRow.ID()+"-label", "Badge count")
	inspectorTabBadgeRow.AddChild(label)
	badgeCell := NewInspectorBindIntCell(inspectorTabBadgeRow.ID() + "-cell")
	inspectorTabBadgeRow.AddChild(badgeCell)
}
