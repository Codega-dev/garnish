// Fixture: a Tree column carrying TextParts round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (textParts *TextParts) Build() {
	textParts.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	inbox := inputs.NewTree("inbox")
	catalog.ApplyVariant(inbox, "Tree", "Table")
	inbox.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "From", Field: "from"}, inputs.TreeColumn{Title: "Message", Field: "subject", TextParts: []inputs.TextPart{{Field: "subject", Style: inputs.TextPartStrong}, {Field: "snippet", Style: inputs.TextPartMuted, Separator: " - "}}}})
	textParts.AddChild(inbox)
}
