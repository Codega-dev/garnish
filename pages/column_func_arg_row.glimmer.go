package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (columnFuncArgRow *ColumnFuncArgRow) Build() {
	columnFuncArgRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	name := inputs.NewLabel(columnFuncArgRow.ID()+"-name", "")
	columnFuncArgRow.AddChild(name)
	pick := inputs.NewComboBox(columnFuncArgRow.ID()+"-pick", []string{})
	columnFuncArgRow.AddChild(pick)
}
