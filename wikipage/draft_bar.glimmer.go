// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/draft_bar.glimmer.go go run ./cmd/garnish
package wikipage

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
func (draftBar *DraftBar) Build() {
	draftBar.SetLayout(layout.NewVerticalLayout(0))
	draftBar.SetStretch(1, 0)
	wiki_bar := inputs.NewContainer("wiki-bar")
	catalog.ApplyVariant(wiki_bar, "Container", "Plain")
	wiki_bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_bar.SetLayoutCrossAlign(core.AlignCenter)
	wiki_bar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.GapUnitTight), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	wiki_bar.SetStretch(1, 0)
	wiki_draft_pick := inputs.NewComboBox("wiki-draft-pick", []string{})
	wiki_draft_pick.SetFixedSize(220, 0)
	wiki_bar.AddChild(wiki_draft_pick)
	wiki_status := inputs.NewLabel("wiki-status", "")
	wiki_status.Typography = theme.UITextStyleCaption
	wiki_status.Wrap = true
	wiki_status.SetStretch(1, 0)
	wiki_bar.AddChild(wiki_status)
	wiki_problems := editors.NewDiagnosticsPill("wiki-problems")
	wiki_bar.AddChild(wiki_problems)
	wiki_edit := inputs.NewButton("wiki-edit", "Edit")
	catalog.ApplyVariant(wiki_edit, "Button", "Outlined")
	wiki_edit.SetVisible(false)
	wiki_bar.AddChild(wiki_edit)
	wiki_publish := inputs.NewButton("wiki-publish", "Publish")
	catalog.ApplyVariant(wiki_publish, "Button", "Filled")
	wiki_publish.SetVisible(false)
	wiki_bar.AddChild(wiki_publish)
	wiki_ask := inputs.NewButton("wiki-ask", "Ask the wiki")
	catalog.ApplyVariant(wiki_ask, "Button", "Text")
	wiki_ask.SetVisible(false)
	wiki_bar.AddChild(wiki_ask)
	wiki_more := inputs.NewButton("wiki-more", "")
	catalog.ApplyVariant(wiki_more, "Button", "Icon")
	wiki_more.SetIconName("more_vert")
	wiki_more.SetTooltip("More actions")
	wiki_bar.AddChild(wiki_more)
	draftBar.AddChild(wiki_bar)
	wiki_notice := inputs.NewContainer("wiki-notice")
	catalog.ApplyVariant(wiki_notice, "Container", "Plain")
	wiki_notice.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	wiki_notice.SetVisible(false)
	wiki_notice.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitMd), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	wiki_notice.SetStretch(1, 0)
	wiki_notice_text := inputs.NewNotice("wiki-notice-text", "")
	wiki_notice_text.SetStretch(1, 0)
	wiki_notice.AddChild(wiki_notice_text)
	wiki_notice_list := inputs.NewTree("wiki-notice-list")
	wiki_notice_list.SetVisible(false)
	wiki_notice_list.SuppressHierarchy = true
	wiki_notice_list.SuppressHeader = true
	wiki_notice_list.HideRoot = true
	wiki_notice_list.MinimalChrome = true
	wiki_notice_list.SetStretch(1, 0)
	wiki_notice.AddChild(wiki_notice_list)
	wiki_notice_actions := inputs.NewContainer("wiki-notice-actions")
	catalog.ApplyVariant(wiki_notice_actions, "Container", "Plain")
	wiki_notice_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_notice_first := inputs.NewButton("wiki-notice-first", "")
	catalog.ApplyVariant(wiki_notice_first, "Button", "Outlined")
	wiki_notice_actions.AddChild(wiki_notice_first)
	wiki_notice_second := inputs.NewButton("wiki-notice-second", "")
	catalog.ApplyVariant(wiki_notice_second, "Button", "Text")
	wiki_notice_actions.AddChild(wiki_notice_second)
	wiki_notice_third := inputs.NewButton("wiki-notice-third", "")
	catalog.ApplyVariant(wiki_notice_third, "Button", "Text")
	wiki_notice_actions.AddChild(wiki_notice_third)
	wiki_notice.AddChild(wiki_notice_actions)
	draftBar.AddChild(wiki_notice)

	// Wires
	wiki_draft_pick.SubscribeChanged(func(v inputs.ComboChangeEvent) { draftBar.picked(v) })
	wiki_edit.SubscribeClicked(func() { draftBar.edit() })
	wiki_publish.SubscribeClicked(func() { draftBar.publish() })
	wiki_ask.SubscribeClicked(func() { draftBar.ask() })
	wiki_more.SubscribeClicked(func() { draftBar.more() })
	wiki_notice_list.SubscribeRowClicked(func(v inputs.RowActivated) { draftBar.noticeRow(v) })
	wiki_notice_first.SubscribeClicked(func() { draftBar.noticeAction(0) })
	wiki_notice_second.SubscribeClicked(func() { draftBar.noticeAction(1) })
	wiki_notice_third.SubscribeClicked(func() { draftBar.noticeAction(2) })
}
