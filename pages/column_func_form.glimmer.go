package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (columnFuncForm *ColumnFuncForm) Build() {
	columnFuncForm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	colfunc_fn := inputs.NewComboBox("colfunc-fn", []string{})
	columnFuncForm.AddChild(colfunc_fn)
	colfunc_args := inputs.NewContainer("colfunc-args")
	colfunc_args.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	columnFuncForm.AddChild(colfunc_args)
	colfunc_note := inputs.NewLabel("colfunc-note", "")
	columnFuncForm.AddChild(colfunc_note)
}
