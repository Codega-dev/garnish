// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/draft_detail.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (draftDetail *DraftDetail) Build() {
	draftDetail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	draftDetail.SetStretch(1, 0)
	wiki_drafts_name := inputs.NewLabel("wiki-drafts-name", "")
	wiki_drafts_name.Typography = theme.UITextStyleTitle
	wiki_drafts_name.Wrap = true
	draftDetail.AddChild(wiki_drafts_name)
	wiki_drafts_who := inputs.NewLabel("wiki-drafts-who", "")
	wiki_drafts_who.Typography = theme.UITextStyleCaption
	wiki_drafts_who.Wrap = true
	draftDetail.AddChild(wiki_drafts_who)
	wiki_drafts_pages_caption := inputs.NewLabel("wiki-drafts-pages-caption", "Pages")
	wiki_drafts_pages_caption.Typography = theme.UITextStyleOverline
	draftDetail.AddChild(wiki_drafts_pages_caption)
	wiki_drafts_pages := inputs.NewLabel("wiki-drafts-pages", "")
	wiki_drafts_pages.Wrap = true
	draftDetail.AddChild(wiki_drafts_pages)
	wiki_drafts_check_error := inputs.NewLabel("wiki-drafts-check-error", "")
	wiki_drafts_check_error.TextColor = theme.ColorValue{Token: "Error"}
	wiki_drafts_check_error.Wrap = true
	draftDetail.AddChild(wiki_drafts_check_error)
	wiki_drafts_comments_caption := inputs.NewLabel("wiki-drafts-comments-caption", "Comments")
	wiki_drafts_comments_caption.Typography = theme.UITextStyleOverline
	draftDetail.AddChild(wiki_drafts_comments_caption)
	wiki_drafts_comments := inputs.NewLabel("wiki-drafts-comments", "")
	wiki_drafts_comments.Wrap = true
	draftDetail.AddChild(wiki_drafts_comments)
	wiki_drafts_actions := inputs.NewContainer("wiki-drafts-actions")
	catalog.ApplyVariant(wiki_drafts_actions, "Container", "Plain")
	wiki_drafts_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_drafts_publish := inputs.NewButton("wiki-drafts-publish", "Publish")
	catalog.ApplyVariant(wiki_drafts_publish, "Button", "Outlined")
	wiki_drafts_actions.AddChild(wiki_drafts_publish)
	wiki_drafts_discard := inputs.NewButton("wiki-drafts-discard", "Discard")
	catalog.ApplyVariant(wiki_drafts_discard, "Button", "Text")
	wiki_drafts_actions.AddChild(wiki_drafts_discard)
	draftDetail.AddChild(wiki_drafts_actions)

	// Wires
	wiki_drafts_publish.SubscribeClicked(func() { draftDetail.run("draft.publish") })
	wiki_drafts_discard.SubscribeClicked(func() { draftDetail.run("draft.discard") })
}
