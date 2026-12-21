package pages

import (
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// openWikiChat toggles the Wiki page's "Ask the wiki" sheet. The first time
// the sheet opens it scopes the chat to "wiki" and starts it, so simply
// opening the Wiki page starts no chat traffic; tabs opened afterwards are
// restored under that scope.
func (w *Wiki) openWikiChat() {
	sheet, _ := core.FindByID(w, "wiki-chat-sheet").(*inputs.Drawer)
	if sheet == nil {
		return
	}
	sheet.Toggle()
	if !sheet.Open {
		return
	}
	chat, _ := core.FindByID(w, "wiki-chat").(*cards.ChatTabsPanel)
	if chat == nil || chat.Scope() != "" {
		return
	}
	chat.SetScope("wiki")
	chat.Start()
}
