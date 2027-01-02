// Edit this file visually:
//
//	GARNISH_OPEN=servedhost/page.glimmer.go go run ./cmd/garnish
package servedhost

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (page *Page) Build() {
	page.SetLayout(layout.NewVerticalLayout(0))
	page.SetStretch(1, 1)
	served_page := inputs.NewContainer("served-page")
	catalog.ApplyVariant(served_page, "Container", "Plain")
	served_page.SetLayout(layout.NewVerticalLayout(0))
	served_page.SetStretch(1, 1)
	page.AddChild(served_page)
	served_ask := dialogs.NewDialog("served-ask")
	served_ask.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	served_ask.MaxWidthVariant = dialogs.DialogMaxWidthSM
	served_ask_text := inputs.NewLabel("served-ask-text", "")
	served_ask_text.Wrap = true
	served_ask.AddChild(served_ask_text)
	served_ask_actions := inputs.NewContainer("served-ask-actions")
	catalog.ApplyVariant(served_ask_actions, "Container", "Plain")
	served_ask_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	served_ask_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	served_ask_spacer := inputs.NewSpacer("served-ask-spacer")
	served_ask_actions.AddChild(served_ask_spacer)
	served_ask_cancel := inputs.NewButton("served-ask-cancel", "Cancel")
	catalog.ApplyVariant(served_ask_cancel, "Button", "Text")
	served_ask_actions.AddChild(served_ask_cancel)
	served_ask_ok := inputs.NewButton("served-ask-ok", "OK")
	catalog.ApplyVariant(served_ask_ok, "Button", "Filled")
	served_ask_actions.AddChild(served_ask_ok)
	served_ask.AddChild(served_ask_actions)
	page.AddChild(served_ask)

	// Wires
	served_ask_cancel.SubscribeClicked(func() { page.refuse() })
	served_ask_ok.SubscribeClicked(func() { page.agree() })
}
