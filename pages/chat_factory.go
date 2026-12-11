package pages

import (
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// registerChatMessageView installs garnish's chat message renderer.
//
// glimmer's editors package already registers a read-only markdown editor
// for chat bodies, which is why an omni-table fence inside a message
// renders as a live table. This replaces that registration with the same
// editor plus a link handler: a search answer's sources section is a list
// of links, and without a subscriber those links are hit-tested, published,
// and dropped — they look clickable and do nothing.
//
// Registration is last-write-wins and only affects rows built afterwards,
// so this runs at startup alongside the fence-embed registration.
func registerChatMessageView() {
	inputs.RegisterChatMessageView(func(id, markdown string) inputs.ChatMessageView {
		e := editors.NewEditorFromSource(id, markdown, editors.MarkdownFlavor{})
		e.SetEditable(false)
		// Page, not the default Field: the Chat bubble already frames the
		// message, so a field box around the body would be a frame inside a
		// frame. Mirrors glimmer's own chat registration.
		e.SetVariant(theme.EditorPage)

		// Match glimmer's own padding for a message body: the bubble
		// already supplies the outer spacing.
		pad := theme.Active().Tokens.Space(1)
		e.SetStyle(&render.Style{Padding: render.Box{
			Left: pad, Right: pad, Top: pad, Bottom: pad,
		}})

		e.SubscribeLinkActivated(func(target core.LinkTarget) {
			// Only external links can be followed from a transcript. A
			// message is not a document in a tree, so a relative href has
			// no base to resolve against; in-document anchors never reach
			// here (the editor scrolls to them itself).
			if target.Kind == core.LinkExternal {
				_ = browser.OpenURL(target.Href)
			}
		})
		return e
	})
}
