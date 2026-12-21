package pages

import (
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (wiki *Wiki) Build() {
	wiki.SetLayout(layout.NewHorizontalLayout(0))
	wiki.SetStretch(1, 1)
	SidebarScroll := inputs.NewContainer("SidebarScroll")
	SidebarScroll.SetLayout(layout.NewVerticalLayout(0))
	SidebarScroll.OverflowY = inputs.OverflowAuto
	SidebarScroll.SetFixedSize(240, 0)
	SidebarScroll.SetStretch(0, 1)
	wiki_ask := inputs.NewButton("wiki-ask", "Ask the wiki")
	catalog.ApplyVariant(wiki_ask, "Button", "Outlined")
	wiki_ask.SetIconName("comment")
	SidebarScroll.AddChild(wiki_ask)
	wikiTree := inputs.NewTree("wikiTree")
	wikiTree.SuppressHeader = true
	wikiTree.HideRoot = true
	wikiTree.MinimalChrome = true
	wikiTree.FlatHeader = true
	wikiTree.SetStretch(1, 0)
	SidebarScroll.AddChild(wikiTree)
	wiki.AddChild(SidebarScroll)
	Container1 := inputs.NewContainer("Container1")
	Container1.SetLayout(layout.NewVerticalLayout(0))
	Container1.SetLayoutCrossAlign(core.AlignCenter)
	Container1.OverflowX = inputs.OverflowAuto
	Container1.OverflowY = inputs.OverflowAuto
	Container1.SetStretch(1, 1)
	wiki_viewer := editors.NewEditor("wiki-viewer", nil)
	wiki_viewer.Fill = theme.ColorValue{Token: "SurfaceHighest"}
	wiki_viewer.SetEditable(true)
	wiki_viewer.SetFixedSize(760, 0)
	wiki_viewer.SetStretch(0, 1)
	Container1.AddChild(wiki_viewer)
	wiki.AddChild(Container1)
	wiki_chat_sheet := inputs.NewDrawer("wiki-chat-sheet")
	catalog.ApplyVariant(wiki_chat_sheet, "Drawer", "Persistent")
	wiki_chat_sheet.Anchor = inputs.DrawerRight
	wiki_chat_sheet.Size = 420
	wiki_chat := cards.NewChatTabsPanel("wiki-chat")
	catalog.ApplyVariant(wiki_chat, "ChatTabsPanel", "Wiki")
	wiki_chat_sheet.AddChild(wiki_chat)
	wiki.AddChild(wiki_chat_sheet)

	// Wires
	wiki_ask.SubscribeClicked(func() { wiki.openWikiChat() })
}
