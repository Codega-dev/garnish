// Edit this file visually:
//
//	GARNISH_OPEN=docpage/prose_tab_pane.glimmer.go go run ./cmd/garnish
package docpage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (proseTabPane *ProseTabPane) Build() {
	proseTabPane.SetLayout(layout.NewVerticalLayout(0))
	proseTabPane.SetStretch(1, 1)
	bar := inputs.NewContainer(proseTabPane.ID() + "-bar")
	catalog.ApplyVariant(bar, "Container", "Plain")
	bar.SetLayout(layout.NewHorizontalLayout(0))
	bar.SetLayoutCrossAlign(core.AlignCenter)
	bar.SetShape(render.Sharp)
	bar.Fill = theme.ColorValue{Token: "Surface"}
	bar.SetStyle(&render.Style{Padding: render.Box{Right: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	toolbar := editors.NewUnboundEditorToolbar(proseTabPane.ID() + "-toolbar")
	toolbar.SetStretch(1, 0)
	bar.AddChild(toolbar)
	show_comments := inputs.NewButton(proseTabPane.ID()+"-show-comments", "")
	catalog.ApplyVariant(show_comments, "Button", "Icon")
	show_comments.SetVisible(false)
	show_comments.SetIconName("comment")
	show_comments.SetSize(theme.ButtonSizeSmall)
	show_comments.SetTooltip("Comments")
	show_comments.SetIconSize(theme.Active().Tokens.Space(theme.IconUnitMd))
	show_comments.SetFixedSize(theme.Active().Tokens.Space(7), theme.Active().Tokens.Space(7))
	bar.AddChild(show_comments)
	proseTabPane.AddChild(bar)
	bar_rule := inputs.NewSeparator(proseTabPane.ID() + "-bar-rule")
	proseTabPane.AddChild(bar_rule)
	suggest := inputs.NewContainer(proseTabPane.ID() + "-suggest")
	catalog.ApplyVariant(suggest, "Container", "Plain")
	suggest.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	suggest.SetLayoutCrossAlign(core.AlignCenter)
	suggest.SetVisible(false)
	suggest.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.GapUnitTight), Right: theme.Active().Tokens.Space(theme.InsetUnitMd), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	suggest_count := inputs.NewLabel(proseTabPane.ID()+"-suggest-count", "")
	suggest_count.Typography = theme.UITextStyleLabel
	suggest.AddChild(suggest_count)
	suggest_previous := inputs.NewButton(proseTabPane.ID()+"-suggest-previous", "")
	catalog.ApplyVariant(suggest_previous, "Button", "Icon")
	suggest_previous.SetIconName("keyboard_arrow_up")
	suggest_previous.SetTooltip("Previous suggestion")
	suggest.AddChild(suggest_previous)
	suggest_next := inputs.NewButton(proseTabPane.ID()+"-suggest-next", "")
	catalog.ApplyVariant(suggest_next, "Button", "Icon")
	suggest_next.SetIconName("keyboard_arrow_down")
	suggest_next.SetTooltip("Next suggestion")
	suggest.AddChild(suggest_next)
	suggest_accept := inputs.NewButton(proseTabPane.ID()+"-suggest-accept", "")
	catalog.ApplyVariant(suggest_accept, "Button", "Icon")
	suggest_accept.SetIconName("check")
	suggest_accept.SetTooltip("Accept the suggestion at the caret")
	suggest.AddChild(suggest_accept)
	suggest_reject := inputs.NewButton(proseTabPane.ID()+"-suggest-reject", "")
	catalog.ApplyVariant(suggest_reject, "Button", "Icon")
	suggest_reject.SetIconName("close")
	suggest_reject.SetTooltip("Reject the suggestion at the caret")
	suggest.AddChild(suggest_reject)
	suggest_spacer := inputs.NewSpacer(proseTabPane.ID() + "-suggest-spacer")
	suggest.AddChild(suggest_spacer)
	suggest_accept_all := inputs.NewButton(proseTabPane.ID()+"-suggest-accept-all", "Accept all…")
	catalog.ApplyVariant(suggest_accept_all, "Button", "Text")
	suggest.AddChild(suggest_accept_all)
	suggest_reject_all := inputs.NewButton(proseTabPane.ID()+"-suggest-reject-all", "Reject all…")
	catalog.ApplyVariant(suggest_reject_all, "Button", "Text")
	suggest.AddChild(suggest_reject_all)
	proseTabPane.AddChild(suggest)
	suggest_note := inputs.NewNotice(proseTabPane.ID()+"-suggest-note", "Suggesting: changes to words and their formatting wait until somebody accepts them. Headings, lists, quotes, tables, code, images and line breaks cannot be suggested and change at once.")
	suggest_note.SetVisible(false)
	proseTabPane.AddChild(suggest_note)
	row := core.NewBaseWidget(proseTabPane.ID() + "-row")
	row.SetLayout(layout.NewHorizontalLayout(0))
	row.SetStretch(1, 1)
	canvas := inputs.NewContainer(proseTabPane.ID() + "-canvas")
	canvas.SetLayout(layout.NewVerticalLayout(0))
	canvas.Fill = theme.ColorValue{Token: "SurfaceDim"}
	canvas.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg)}})
	canvas.SetStretch(1, 1)
	meta := editors.NewMetaPanel(proseTabPane.ID() + "-meta")
	meta.SetVisible(false)
	canvas.AddChild(meta)
	meta_rule := inputs.NewSeparator(proseTabPane.ID() + "-meta-rule")
	meta_rule.SetVisible(false)
	canvas.AddChild(meta_rule)
	doc := editors.NewEditor(proseTabPane.ID()+"-doc", nil)
	doc.Fill = theme.ColorValue{Token: "Surface"}
	doc.SetStretch(1, 1)
	canvas.AddChild(doc)
	row.AddChild(canvas)
	comments := inputs.NewDiscussion(proseTabPane.ID() + "-comments")
	comments.SetStretch(0, 1)
	comments.SetFixedSize(theme.Active().Tokens.Space(80), 0)
	row.AddChild(comments)
	proseTabPane.AddChild(row)

	// Wires
	show_comments.SubscribeClicked(func() { proseTabPane.toggleComments() })
	suggest_previous.SubscribeClicked(func() { proseTabPane.previousSuggestion() })
	suggest_next.SubscribeClicked(func() { proseTabPane.nextSuggestion() })
	suggest_accept.SubscribeClicked(func() { proseTabPane.settleHere(true) })
	suggest_reject.SubscribeClicked(func() { proseTabPane.settleHere(false) })
	suggest_accept_all.SubscribeClicked(func() { proseTabPane.settleAll(true) })
	suggest_reject_all.SubscribeClicked(func() { proseTabPane.settleAll(false) })
	doc.SubscribeLinkActivated(func(v core.LinkTarget) { proseTabPane.followLink(v) })
}
