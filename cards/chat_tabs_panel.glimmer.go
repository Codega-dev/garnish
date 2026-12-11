package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (chatTabsPanel *ChatTabsPanel) Build() {
	chatTabsPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	chatTabsPanel.SetStretch(1, 1)
	chatTabsPanel.SetMinSize(theme.Active().Tokens.Space(60), theme.Active().Tokens.Space(60))
	_tabs := inputs.NewChatTabs(chatTabsPanel.ID() + ".tabs")
	_tabs.SetStretch(1, 1)
	chatTabsPanel.AddChild(_tabs)

	// Wires
	_tabs.SubscribeNewSession(func(v *inputs.Chat) { chatTabsPanel.onNewSession(v) })
	_tabs.SubscribeSessionClosed(func(v inputs.ChatTabsClosed) { chatTabsPanel.onSessionClosed(v) })
	_tabs.SubscribeActiveChanged(func(v *inputs.Chat) { chatTabsPanel.onActiveChanged(v) })
	_tabs.SubscribeRenameRequested(func(v *inputs.Chat) { chatTabsPanel.openRenameDialog(v) })
}
