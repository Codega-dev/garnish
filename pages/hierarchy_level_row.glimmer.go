package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// Children take receiver-id ids (id+"-pos", …); the template that stamps
// the row sets each child's options, value, and change route.
func (hierarchyLevelRow *HierarchyLevelRow) Build() {
	hierarchyLevelRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	hierarchyLevelRow.SetLayoutCrossAlign(core.AlignCenter)
	pos := inputs.NewLabel(hierarchyLevelRow.ID()+"-pos", "1")
	pos.Typography = theme.UITextStyleOverline
	hierarchyLevelRow.AddChild(pos)
	table := inputs.NewComboBox(hierarchyLevelRow.ID()+"-table", []string{})
	table.SetLabel("Table")
	table.SetPlaceholder("Select table")
	hierarchyLevelRow.AddChild(table)
	parent := inputs.NewComboBox(hierarchyLevelRow.ID()+"-parent", []string{})
	parent.SetLabel("Parent field")
	parent.SetPlaceholder("FK to parent")
	hierarchyLevelRow.AddChild(parent)
	label := inputs.NewComboBox(hierarchyLevelRow.ID()+"-label", []string{})
	label.SetLabel("Label")
	label.SetPlaceholder("Row label")
	hierarchyLevelRow.AddChild(label)
	columns := inputs.NewComboBox(hierarchyLevelRow.ID()+"-columns", []string{})
	columns.Multiple = true
	columns.SetLabel("Columns")
	columns.SetPlaceholder("Label only")
	hierarchyLevelRow.AddChild(columns)
	readonly := inputs.NewCheckbox(hierarchyLevelRow.ID()+"-readonly", []string{"Read-only"})
	hierarchyLevelRow.AddChild(readonly)
	remove := inputs.NewButton(hierarchyLevelRow.ID()+"-remove", "Remove")
	catalog.ApplyVariant(remove, "Button", "Text")
	hierarchyLevelRow.AddChild(remove)
}
