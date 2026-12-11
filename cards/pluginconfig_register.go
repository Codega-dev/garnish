package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers PluginConfig in glimmer's catalog so the host page
// declares the form instead of building it in Go: the page's glimmer file
// calls cards.NewPluginConfig("pluginConfigForm") and the round trip
// resolves it back to this entry. Schema, values and the save hook stay
// runtime state the host sets — the entry carries no fields.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "PluginConfig",
		Summary:     "Schema-driven plugin config form — host seeds schema and values, edits report through OnSave.",
		Category:    "",
		Constructor: "NewPluginConfig",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewPluginConfig(id) },
		Fields:      []catalog.FieldSpec{},
	})
}
