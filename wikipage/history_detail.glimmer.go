// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/history_detail.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (historyDetail *HistoryDetail) Build() {
	historyDetail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	historyDetail.SetStretch(1, 0)
	wiki_history_message := inputs.NewLabel("wiki-history-message", "")
	wiki_history_message.Wrap = true
	historyDetail.AddChild(wiki_history_message)
	wiki_history_diff := editors.NewEditor("wiki-history-diff", nil)
	wiki_history_diff.SetEditable(false)
	wiki_history_diff.SetStretch(1, 0)
	wiki_history_diff.SetFixedSize(0, theme.Active().Tokens.Space(100))
	historyDetail.AddChild(wiki_history_diff)
}
