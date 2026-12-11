// Fixture: an AvatarGroup with bound names round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (avatarGroupFixture *AvatarGroupFixture) Build() {
	avatarGroupFixture.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	ag := inputs.NewAvatarGroup("ag")
	ag.SetNames("Ada Byron, Cy Dee, Ed Fu")
	ag.SetMax(3)
	avatarGroupFixture.AddChild(ag)
}
