// Fixture: a BadgeOverlay with a nil-ctor default and a host added as a
// child round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (badgeOverlayFixture *BadgeOverlayFixture) Build() {
	badgeOverlayFixture.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	Notifs := inputs.NewBadgeOverlay("Notifs", nil, nil)
	Notifs.SetCount(3)
	Bell := inputs.NewButton("Bell", "")
	catalog.ApplyVariant(Bell, "Button", "Icon")
	Bell.SetIconName("notifications")
	Bell.SetTooltip("Notifications")
	Notifs.AddChild(Bell)
	badgeOverlayFixture.AddChild(Notifs)
}
