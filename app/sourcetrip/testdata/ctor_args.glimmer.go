package testdata

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

type CtorArgs struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (ctorArgs *CtorArgs) Build() {
	ctorArgs.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	check := inputs.NewCheckbox("check", []string{"Agree", "Disagree"})
	ctorArgs.AddChild(check)
	notice := inputs.NewNotice("notice", "Watch out")
	ctorArgs.AddChild(notice)
}
