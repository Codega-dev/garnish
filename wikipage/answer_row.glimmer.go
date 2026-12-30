// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/answer_row.glimmer.go go run ./cmd/garnish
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
func (answerRow *AnswerRow) Build() {
	answerRow.SetLayout(layout.NewVerticalLayout(0))
	answerRow.SetStretch(1, 0)
	wiki_row := inputs.NewContainer("wiki-row")
	catalog.ApplyVariant(wiki_row, "Container", "Plain")
	wiki_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	wiki_row.BorderColor = theme.ColorValue{Token: "OutlineVariant"}
	wiki_row.BorderWidth = theme.DimValue{Literal: 1}
	wiki_row.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.InsetUnitMd), Right: theme.Active().Tokens.Space(theme.InsetUnitMd), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_row.SetStretch(1, 0)
	wiki_row_asks := inputs.NewContainer("wiki-row-asks")
	catalog.ApplyVariant(wiki_row_asks, "Container", "Plain")
	wiki_row_asks.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_row_asks.SetStretch(2, 0)
	wiki_row_question := inputs.NewTextInput("wiki-row-question")
	wiki_row_question.Multiline = true
	wiki_row_question.SubmitOnEnter = true
	wiki_row_question.SetLabel("Question")
	wiki_row_question.SetStretch(1, 0)
	wiki_row_asks.AddChild(wiki_row_question)
	wiki_row_how := inputs.NewTextInput("wiki-row-how")
	wiki_row_how.Multiline = true
	wiki_row_how.SubmitOnEnter = true
	wiki_row_how.SetLabel("Instructions for this row")
	wiki_row_how.SetStretch(1, 0)
	wiki_row_asks.AddChild(wiki_row_how)
	wiki_row_tools := inputs.NewContainer("wiki-row-tools")
	catalog.ApplyVariant(wiki_row_tools, "Container", "Plain")
	wiki_row_tools.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	wiki_row_tools.SetLayoutCrossAlign(core.AlignCenter)
	wiki_row_tools.SetStretch(1, 0)
	wiki_row_run := inputs.NewButton("wiki-row-run", "Answer")
	catalog.ApplyVariant(wiki_row_run, "Button", "Outlined")
	wiki_row_tools.AddChild(wiki_row_run)
	wiki_row_space := inputs.NewSpacer("wiki-row-space")
	wiki_row_tools.AddChild(wiki_row_space)
	wiki_row_insert := inputs.NewButton("wiki-row-insert", "")
	catalog.ApplyVariant(wiki_row_insert, "Button", "Icon")
	wiki_row_insert.SetIconName("add")
	wiki_row_insert.SetTooltip("Add a question below")
	wiki_row_tools.AddChild(wiki_row_insert)
	wiki_row_delete := inputs.NewButton("wiki-row-delete", "")
	catalog.ApplyVariant(wiki_row_delete, "Button", "Icon")
	wiki_row_delete.SetIconName("delete")
	wiki_row_delete.SetTooltip("Remove this question")
	wiki_row_tools.AddChild(wiki_row_delete)
	wiki_row_asks.AddChild(wiki_row_tools)
	wiki_row.AddChild(wiki_row_asks)
	wiki_row_says := inputs.NewContainer("wiki-row-says")
	catalog.ApplyVariant(wiki_row_says, "Container", "Plain")
	wiki_row_says.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_row_says.SetStretch(3, 0)
	wiki_row_answer := inputs.NewTextInput("wiki-row-answer")
	wiki_row_answer.Multiline = true
	wiki_row_answer.MinRows = 3
	wiki_row_answer.SetLabel("Answer")
	wiki_row_answer.SetStretch(1, 0)
	wiki_row_says.AddChild(wiki_row_answer)
	wiki_row_state := inputs.NewLabel("wiki-row-state", "")
	wiki_row_state.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	wiki_row_state.Typography = theme.UITextStyleCaption
	wiki_row_state.Wrap = true
	wiki_row_says.AddChild(wiki_row_state)
	wiki_row_parts := inputs.NewLabel("wiki-row-parts", "")
	wiki_row_parts.Typography = theme.UITextStyleCaption
	wiki_row_parts.Wrap = true
	wiki_row_says.AddChild(wiki_row_parts)
	wiki_row.AddChild(wiki_row_says)
	wiki_row_from := inputs.NewContainer("wiki-row-from")
	catalog.ApplyVariant(wiki_row_from, "Container", "Plain")
	wiki_row_from.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	wiki_row_from.SetStretch(2, 0)
	wiki_row_from_title := inputs.NewLabel("wiki-row-from-title", "Sources. Untick one to leave it out.")
	wiki_row_from_title.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	wiki_row_from_title.Typography = theme.UITextStyleCaption
	wiki_row_from_title.Wrap = true
	wiki_row_from.AddChild(wiki_row_from_title)
	wiki_row_sources := inputs.NewContainer("wiki-row-sources")
	catalog.ApplyVariant(wiki_row_sources, "Container", "Plain")
	wiki_row_sources.SetLayout(layout.NewVerticalLayout(0))
	wiki_row_sources.SetStretch(1, 0)
	wiki_row_from.AddChild(wiki_row_sources)
	wiki_row.AddChild(wiki_row_from)
	answerRow.AddChild(wiki_row)

	// Wires
	wiki_row_question.SubscribeChanged(func(v string) { answerRow.typed(v) })
	wiki_row_question.SubscribeSubmitted(func() { answerRow.run() })
	wiki_row_how.SubscribeChanged(func(v string) { answerRow.instructed(v) })
	wiki_row_how.SubscribeSubmitted(func() { answerRow.run() })
	wiki_row_run.SubscribeClicked(func() { answerRow.run() })
	wiki_row_insert.SubscribeClicked(func() { answerRow.insert() })
	wiki_row_delete.SubscribeClicked(func() { answerRow.remove() })
	wiki_row_answer.SubscribeChanged(func(v string) { answerRow.rewritten(v) })
}
