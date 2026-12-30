// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/answer_sheet.glimmer.go go run ./cmd/garnish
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
func (answerSheet *AnswerSheet) Build() {
	answerSheet.SetLayout(layout.NewVerticalLayout(0))
	answerSheet.SetStretch(1, 1)
	wiki_sheet_head := inputs.NewContainer("wiki-sheet-head")
	catalog.ApplyVariant(wiki_sheet_head, "Container", "Plain")
	wiki_sheet_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_sheet_head.SetLayoutCrossAlign(core.AlignCenter)
	wiki_sheet_head.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	wiki_sheet_head.SetStretch(1, 0)
	wiki_sheet_back := inputs.NewButton("wiki-sheet-back", "")
	catalog.ApplyVariant(wiki_sheet_back, "Button", "Icon")
	wiki_sheet_back.SetIconName("arrow_back")
	wiki_sheet_back.SetTooltip("Back to the search")
	wiki_sheet_head.AddChild(wiki_sheet_back)
	wiki_sheet_title := inputs.NewLabel("wiki-sheet-title", "Answer a list of questions")
	wiki_sheet_title.Typography = theme.UITextStyleHeadline
	wiki_sheet_title.Wrap = true
	wiki_sheet_title.SetStretch(1, 0)
	wiki_sheet_head.AddChild(wiki_sheet_title)
	answerSheet.AddChild(wiki_sheet_head)
	wiki_sheet_tools := inputs.NewContainer("wiki-sheet-tools")
	catalog.ApplyVariant(wiki_sheet_tools, "Container", "Plain")
	wiki_sheet_tools.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitDefault), theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_sheet_tools.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_sheet_tools.SetStretch(1, 0)
	wiki_sheet_upload := inputs.NewButton("wiki-sheet-upload", "Open a CSV…")
	catalog.ApplyVariant(wiki_sheet_upload, "Button", "Outlined")
	wiki_sheet_upload.SetIconName("upload_file")
	wiki_sheet_tools.AddChild(wiki_sheet_upload)
	wiki_sheet_download := inputs.NewButton("wiki-sheet-download", "Save as CSV")
	catalog.ApplyVariant(wiki_sheet_download, "Button", "Text")
	wiki_sheet_download.SetIconName("download")
	wiki_sheet_tools.AddChild(wiki_sheet_download)
	wiki_sheet_how := inputs.NewButton("wiki-sheet-how", "How to answer")
	catalog.ApplyVariant(wiki_sheet_how, "Button", "Text")
	wiki_sheet_how.SetIconName("tune")
	wiki_sheet_tools.AddChild(wiki_sheet_how)
	wiki_sheet_clear := inputs.NewButton("wiki-sheet-clear", "Clear")
	catalog.ApplyVariant(wiki_sheet_clear, "Button", "Text")
	wiki_sheet_clear.SetIconName("delete")
	wiki_sheet_tools.AddChild(wiki_sheet_clear)
	wiki_sheet_scope := inputs.NewComboBox("wiki-sheet-scope", []string{})
	wiki_sheet_scope.SetVisible(false)
	wiki_sheet_scope.Multiple = true
	wiki_sheet_scope.SortOptions = false
	wiki_sheet_scope.SetPlaceholder("From all pages")
	wiki_sheet_tools.AddChild(wiki_sheet_scope)
	answerSheet.AddChild(wiki_sheet_tools)
	wiki_sheet_style := inputs.NewContainer("wiki-sheet-style")
	catalog.ApplyVariant(wiki_sheet_style, "Container", "Plain")
	wiki_sheet_style.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_sheet_style.SetVisible(false)
	wiki_sheet_style.Fill = theme.ColorValue{Token: "SurfaceDim"}
	wiki_sheet_style.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_sheet_style.SetStretch(1, 0)
	wiki_sheet_style_text := inputs.NewTextInput("wiki-sheet-style-text")
	wiki_sheet_style_text.Multiline = true
	wiki_sheet_style_text.MinRows = 3
	wiki_sheet_style_text.MaxRows = 8
	wiki_sheet_style_text.SetLabel("Instructions for all rows")
	wiki_sheet_style_text.SetStretch(1, 0)
	wiki_sheet_style.AddChild(wiki_sheet_style_text)
	wiki_sheet_style_rules := inputs.NewLabel("wiki-sheet-style-rules", "")
	wiki_sheet_style_rules.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	wiki_sheet_style_rules.Typography = theme.UITextStyleCaption
	wiki_sheet_style_rules.Wrap = true
	wiki_sheet_style.AddChild(wiki_sheet_style_rules)
	wiki_sheet_style_actions := inputs.NewContainer("wiki-sheet-style-actions")
	catalog.ApplyVariant(wiki_sheet_style_actions, "Container", "Plain")
	wiki_sheet_style_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_sheet_style_apply := inputs.NewButton("wiki-sheet-style-apply", "Apply")
	catalog.ApplyVariant(wiki_sheet_style_apply, "Button", "Filled")
	wiki_sheet_style_actions.AddChild(wiki_sheet_style_apply)
	wiki_sheet_style_reset := inputs.NewButton("wiki-sheet-style-reset", "Back to the usual")
	catalog.ApplyVariant(wiki_sheet_style_reset, "Button", "Text")
	wiki_sheet_style_actions.AddChild(wiki_sheet_style_reset)
	wiki_sheet_style.AddChild(wiki_sheet_style_actions)
	answerSheet.AddChild(wiki_sheet_style)
	wiki_sheet_state := inputs.NewContainer("wiki-sheet-state")
	catalog.ApplyVariant(wiki_sheet_state, "Container", "Plain")
	wiki_sheet_state.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_sheet_state.SetLayoutCrossAlign(core.AlignCenter)
	wiki_sheet_state.SetVisible(false)
	wiki_sheet_state.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	wiki_sheet_state.SetStretch(1, 0)
	wiki_sheet_progress := inputs.NewLabel("wiki-sheet-progress", "")
	wiki_sheet_progress.Wrap = true
	wiki_sheet_progress.SetStretch(1, 0)
	wiki_sheet_state.AddChild(wiki_sheet_progress)
	wiki_sheet_stop := inputs.NewButton("wiki-sheet-stop", "Stop")
	catalog.ApplyVariant(wiki_sheet_stop, "Button", "Text")
	wiki_sheet_state.AddChild(wiki_sheet_stop)
	wiki_sheet_again := inputs.NewButton("wiki-sheet-again", "Answer them again")
	catalog.ApplyVariant(wiki_sheet_again, "Button", "Text")
	wiki_sheet_state.AddChild(wiki_sheet_again)
	answerSheet.AddChild(wiki_sheet_state)
	wiki_sheet_rule := inputs.NewSeparator("wiki-sheet-rule")
	answerSheet.AddChild(wiki_sheet_rule)
	wiki_sheet_scroll := inputs.NewContainer("wiki-sheet-scroll")
	catalog.ApplyVariant(wiki_sheet_scroll, "Container", "Plain")
	wiki_sheet_scroll.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	wiki_sheet_scroll.OverflowY = inputs.OverflowAuto
	wiki_sheet_scroll.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg)}})
	wiki_sheet_scroll.SetStretch(1, 1)
	wiki_sheet_rows := inputs.NewContainer("wiki-sheet-rows")
	catalog.ApplyVariant(wiki_sheet_rows, "Container", "Plain")
	wiki_sheet_rows.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	wiki_sheet_rows.SetStretch(1, 0)
	wiki_sheet_scroll.AddChild(wiki_sheet_rows)
	wiki_sheet_add := inputs.NewButton("wiki-sheet-add", "Add a question")
	catalog.ApplyVariant(wiki_sheet_add, "Button", "Text")
	wiki_sheet_add.SetIconName("add")
	wiki_sheet_scroll.AddChild(wiki_sheet_add)
	answerSheet.AddChild(wiki_sheet_scroll)

	// Wires
	wiki_sheet_back.SubscribeClicked(func() { answerSheet.back() })
	wiki_sheet_upload.SubscribeClicked(func() { answerSheet.upload() })
	wiki_sheet_download.SubscribeClicked(func() { answerSheet.download() })
	wiki_sheet_how.SubscribeClicked(func() { answerSheet.toggleStyle() })
	wiki_sheet_clear.SubscribeClicked(func() { answerSheet.clear() })
	wiki_sheet_scope.SubscribeMultiChanged(func(v []string) { answerSheet.scopeChanged(v) })
	wiki_sheet_style_text.SubscribeChanged(func(_ string) { answerSheet.styleTyped() })
	wiki_sheet_style_apply.SubscribeClicked(func() { answerSheet.applyStyle() })
	wiki_sheet_style_reset.SubscribeClicked(func() { answerSheet.resetStyle() })
	wiki_sheet_stop.SubscribeClicked(func() { answerSheet.stop() })
	wiki_sheet_again.SubscribeClicked(func() { answerSheet.again() })
	wiki_sheet_add.SubscribeClicked(func() { answerSheet.add() })
}
