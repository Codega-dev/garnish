// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/draft_row.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (draftRow *DraftRow) Build() {
	draftRow.SetLayout(layout.NewVerticalLayout(0))
	draftRow.SetStretch(1, 0)
	wiki_draft_rule := inputs.NewSeparator("wiki-draft-rule")
	draftRow.AddChild(wiki_draft_rule)
	wiki_draft_head := inputs.NewContainer("wiki-draft-head")
	catalog.ApplyVariant(wiki_draft_head, "Container", "Plain")
	wiki_draft_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	wiki_draft_head.SetLayoutCrossAlign(core.AlignCenter)
	wiki_draft_head.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitMd), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_draft_head.SetStretch(1, 0)
	wiki_draft_about := inputs.NewContainer("wiki-draft-about")
	catalog.ApplyVariant(wiki_draft_about, "Container", "Plain")
	wiki_draft_about.SetLayout(layout.NewVerticalLayout(0))
	wiki_draft_about.SetStretch(1, 0)
	wiki_draft_name := inputs.NewLink("wiki-draft-name", "")
	wiki_draft_name.TextColor = theme.ColorValue{Token: "OnSurface"}
	wiki_draft_name.Typography = theme.UITextStyleSubtitle
	wiki_draft_name.Truncate = inputs.TruncateEllipsis
	wiki_draft_about.AddChild(wiki_draft_name)
	wiki_draft_who := inputs.NewLabel("wiki-draft-who", "")
	wiki_draft_who.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	wiki_draft_who.Typography = theme.UITextStyleCaption
	wiki_draft_who.Wrap = true
	wiki_draft_about.AddChild(wiki_draft_who)
	wiki_draft_head.AddChild(wiki_draft_about)
	wiki_draft_errors := inputs.NewChip("wiki-draft-errors", "")
	catalog.ApplyVariant(wiki_draft_errors, "Chip", "Soft")
	wiki_draft_errors.SetChipSize(inputs.ChipSizeSmall)
	wiki_draft_errors.Color = inputs.WidgetColorError
	wiki_draft_head.AddChild(wiki_draft_errors)
	wiki_draft_edit := inputs.NewButton("wiki-draft-edit", "")
	catalog.ApplyVariant(wiki_draft_edit, "Button", "Icon")
	wiki_draft_edit.SetIconName("edit")
	wiki_draft_edit.SetTooltip("Edit")
	wiki_draft_head.AddChild(wiki_draft_edit)
	wiki_draft_publish := inputs.NewButton("wiki-draft-publish", "Publish")
	catalog.ApplyVariant(wiki_draft_publish, "Button", "Text")
	wiki_draft_head.AddChild(wiki_draft_publish)
	wiki_draft_discard := inputs.NewButton("wiki-draft-discard", "")
	catalog.ApplyVariant(wiki_draft_discard, "Button", "Icon")
	wiki_draft_discard.SetIconName("delete")
	wiki_draft_discard.SetTooltip("Discard")
	wiki_draft_discard.TextColor = theme.ColorValue{Token: "Error"}
	wiki_draft_head.AddChild(wiki_draft_discard)
	wiki_draft_more := inputs.NewButton("wiki-draft-more", "")
	catalog.ApplyVariant(wiki_draft_more, "Button", "Icon")
	wiki_draft_more.SetIconName("expand_more")
	wiki_draft_more.SetTooltip("Show details")
	wiki_draft_head.AddChild(wiki_draft_more)
	draftRow.AddChild(wiki_draft_head)
	wiki_draft_details := inputs.NewContainer("wiki-draft-details")
	catalog.ApplyVariant(wiki_draft_details, "Container", "Plain")
	wiki_draft_details.SetLayout(layout.NewVerticalLayout(0))
	wiki_draft_details.SetVisible(false)
	wiki_draft_details.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg)}})
	wiki_draft_details.SetStretch(1, 0)
	wiki_draft_note := inputs.NewLabel("wiki-draft-note", "")
	wiki_draft_note.Wrap = true
	wiki_draft_details.AddChild(wiki_draft_note)
	wiki_draft_served := inputs.NewContainer("wiki-draft-served")
	catalog.ApplyVariant(wiki_draft_served, "Container", "Plain")
	wiki_draft_served.SetLayout(layout.NewVerticalLayout(0))
	wiki_draft_served.SetVisible(false)
	wiki_draft_served.SetStretch(1, 0)
	wiki_draft_details.AddChild(wiki_draft_served)
	wiki_draft_own := inputs.NewContainer("wiki-draft-own")
	catalog.ApplyVariant(wiki_draft_own, "Container", "Plain")
	wiki_draft_own.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_draft_own.SetVisible(false)
	wiki_draft_own.SetStretch(1, 0)
	wiki_draft_changed := inputs.NewLabel("wiki-draft-changed", "")
	wiki_draft_changed.Typography = theme.UITextStyleCaption
	wiki_draft_changed.Wrap = true
	wiki_draft_own.AddChild(wiki_draft_changed)
	wiki_draft_pages_caption := inputs.NewLabel("wiki-draft-pages-caption", "Pages")
	wiki_draft_pages_caption.Typography = theme.UITextStyleOverline
	wiki_draft_own.AddChild(wiki_draft_pages_caption)
	wiki_draft_pages := inputs.NewLabel("wiki-draft-pages", "")
	wiki_draft_pages.Wrap = true
	wiki_draft_own.AddChild(wiki_draft_pages)
	wiki_draft_check_error := inputs.NewLabel("wiki-draft-check-error", "")
	wiki_draft_check_error.TextColor = theme.ColorValue{Token: "Error"}
	wiki_draft_check_error.Wrap = true
	wiki_draft_own.AddChild(wiki_draft_check_error)
	wiki_draft_comments_caption := inputs.NewLabel("wiki-draft-comments-caption", "Comments")
	wiki_draft_comments_caption.Typography = theme.UITextStyleOverline
	wiki_draft_own.AddChild(wiki_draft_comments_caption)
	wiki_draft_comments := inputs.NewLabel("wiki-draft-comments", "")
	wiki_draft_comments.Wrap = true
	wiki_draft_own.AddChild(wiki_draft_comments)
	wiki_draft_details.AddChild(wiki_draft_own)
	draftRow.AddChild(wiki_draft_details)

	// Wires
	wiki_draft_name.SubscribeClicked(func() { draftRow.open() })
	wiki_draft_edit.SubscribeClicked(func() { draftRow.open() })
	wiki_draft_publish.SubscribeClicked(func() { draftRow.publish() })
	wiki_draft_discard.SubscribeClicked(func() { draftRow.discard() })
	wiki_draft_more.SubscribeClicked(func() { draftRow.toggle() })
}
