// Edit this file visually:
//
//	GARNISH_OPEN=chatpanel/panel.glimmer.go go run ./cmd/garnish
package chatpanel

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (panel *Panel) Build() {
	panel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	panel.SetStretch(1, 1)
	_chat := inputs.NewChat(panel.ID() + ".chat")
	_chat.SetStretch(1, 1)
	panel.AddChild(_chat)

	// Wires
	_chat.SubscribeLinkActivated(func(v0 string, v1 core.LinkTarget) { panel.follow(v1) })
}
