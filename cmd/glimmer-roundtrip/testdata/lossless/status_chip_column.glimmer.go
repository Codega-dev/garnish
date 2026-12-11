// Fixture: a table whose Status column renders as chips (ValueStyle, ValueIcon
// Label and Tone, one entry without an Icon, a Choice editor) and whose Data
// section carries the design-time Values notes round-trips byte-identically.
package lossless

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (statusChipColumn *StatusChipColumn) Build() {
	statusChipColumn.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	issues := inputs.NewTree("issues")
	catalog.ApplyVariant(issues, "Tree", "Table")
	issues.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Status", Field: "status", ValueStyle: inputs.ValueStyleChip, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "open", Icon: "circle", Label: "Open", Tone: inputs.ToneInfo}, inputs.ValueIcon{Value: "in_review", Icon: "eye", Label: "In review", Tone: inputs.ToneWarning}, inputs.ValueIcon{Value: "blocked", Icon: "", Label: "Blocked", Tone: inputs.ToneError}, inputs.ValueIcon{Value: "done", Icon: "check", Label: "Done", Tone: inputs.ToneSuccess}}, Editor: inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"open", "in_review", "blocked", "done"}}}, inputs.TreeColumn{Title: "Priority", Field: "priority", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "high", Icon: "arrow-up"}, inputs.ValueIcon{Value: "low", Icon: "arrow-down"}}, Editor: inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"high", "medium", "low"}}}})
	statusChipColumn.AddChild(issues)

	// Data
	statusChipColumn.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var StatusChipColumnIssuesDataset = models.Dataset{
	Name:    "issues",
	Target:  "issues",
	Op:      ops.TableQuery{Field: "issues"},
	Columns: []models.ColumnBinding{{Field: "status", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"open", "in_review", "blocked", "done"}}, Values: &models.ColumnValues{Source: "schema"}}, {Field: "priority", Values: &models.ColumnValues{Source: "data", At: "2026-11-27", Rows: 3}}},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (page *StatusChipColumn) bindData() {
}
