package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// PluginFieldRow is one schema field's row shell: the per-field
// template a schema-driven config form stamps beside every field. The
// static shell (plain container, vertical gap) lives in
// plugin_field_row.glimmer.go Build(); the caller binds the row's
// widgets (title caption, value cell, doc caption — each nil when the
// field needs none) through BindPluginFieldRow; per-field variability
// rides those arguments, so the form carries no composition exemption
// for its rows.
type PluginFieldRow struct {
	*inputs.Container
}

// NewPluginFieldRow builds an empty row shell. Call BindPluginFieldRow
// to fill it; the shell itself carries no rows.
func NewPluginFieldRow(id string) *PluginFieldRow {
	r := &PluginFieldRow{Container: inputs.NewContainer(id)}
	r.Build()
	// Build declares the shell for the designer (applied to the card);
	// re-apply to the embedded container so the runtime keeps the plain
	// chrome the form relied on.
	catalog.ApplyVariant(r.Container, "Container", "Plain")
	return r
}
