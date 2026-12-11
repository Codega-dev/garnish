package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (pluginFieldRow *PluginFieldRow) Build() {
	catalog.ApplyVariant(pluginFieldRow, "Container", "Plain")
	pluginFieldRow.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
}

// BindPluginFieldRow fills a row shell with the field's widgets in
// form order: title caption, value cell, doc caption. A nil widget is
// omitted — editable native inputs carry their own label and helper,
// so they render no caption rows.
func BindPluginFieldRow(box *PluginFieldRow, title, cell, doc core.Widget) {
	box.ClearChildren()
	if title != nil {
		box.AddChild(title)
	}
	if cell != nil {
		box.AddChild(cell)
	}
	if doc != nil {
		box.AddChild(doc)
	}
}
