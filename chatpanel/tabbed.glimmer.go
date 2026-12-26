package chatpanel

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tabbed *Tabbed) Build() {
	tabbed.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	tabbed.SetStretch(1, 1)
	tabbed.SetMinSize(theme.Active().Tokens.Space(60), theme.Active().Tokens.Space(60))
	_tabs := inputs.NewChatTabs(tabbed.ID() + ".tabs")
	_tabs.SetStretch(1, 1)
	tabbed.AddChild(_tabs)

	// Wires
	_tabs.SubscribeNewSession(func(v *inputs.Chat) { tabbed.onNewSession(v) })
	_tabs.SubscribeSessionClosed(func(v inputs.ChatTabsClosed) { tabbed.onSessionClosed(v) })
	_tabs.SubscribeActiveChanged(func(v *inputs.Chat) { tabbed.onActiveChanged(v) })
	_tabs.SubscribeRenameRequested(func(v *inputs.Chat) { tabbed.AskTitle(v) })
}
