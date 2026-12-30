// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/answer_source.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (answerSource *AnswerSource) Build() {
	answerSource.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	answerSource.SetLayoutCrossAlign(core.AlignCenter)
	answerSource.SetStretch(1, 0)
	wiki_source_use := inputs.NewCheckbox("wiki-source-use", []string{""})
	answerSource.AddChild(wiki_source_use)
	wiki_source_title := inputs.NewLink("wiki-source-title", "")
	wiki_source_title.Wrap = true
	wiki_source_title.SetStretch(1, 0)
	answerSource.AddChild(wiki_source_title)
	wiki_source_cited := inputs.NewLabel("wiki-source-cited", "cited")
	wiki_source_cited.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	wiki_source_cited.Typography = theme.UITextStyleCaption
	answerSource.AddChild(wiki_source_cited)

	// Wires
	wiki_source_use.SubscribeChanged(func(_ []int) { answerSource.toggled() })
	wiki_source_title.SubscribeClicked(func() { answerSource.open() })
}
