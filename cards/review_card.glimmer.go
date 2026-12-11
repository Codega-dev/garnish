package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (reviewCard *ReviewCard) Build() {
	reviewCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	title := inputs.NewLabel("title", "Does this look right?")
	title.Typography = theme.UITextStyleTitle
	reviewCard.AddChild(title)
	summary := inputs.NewLabel("summary", "What this fix changes")
	summary.Wrap = true
	reviewCard.AddChild(summary)
	where := inputs.NewLabel("where", ".../file.go")
	where.Typography = theme.UITextStyleCaption
	reviewCard.AddChild(where)
	compare := inputs.NewButton("compare", "Show me the before (restarts)")
	catalog.ApplyVariant(compare, "Button", "Outlined")
	reviewCard.AddChild(compare)
	separator := inputs.NewSeparator("separator")
	reviewCard.AddChild(separator)
	actions := inputs.NewContainer("actions")
	catalog.ApplyVariant(actions, "Container", "Plain")
	actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	keep := inputs.NewButton("keep", "Keep it")
	catalog.ApplyVariant(keep, "Button", "Filled")
	actions.AddChild(keep)
	drop := inputs.NewButton("drop", "Put it back")
	catalog.ApplyVariant(drop, "Button", "Text")
	actions.AddChild(drop)
	reviewCard.AddChild(actions)
}
