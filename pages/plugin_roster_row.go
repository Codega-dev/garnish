package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// PluginRosterRow is one stamped roster row: status dot (shape, not hue
// alone), name button (selects the detail), memory, version·cpu line.
// The row card is stamped per plugin by the roster container's item
// template; per-row content lands through applyRosterRow on delivery.
// Child ids are receiver-id ids (id+"-line", id+"-dot", …) so every
// stamped instance stays unique for FindByID.
type PluginRosterRow struct {
	*inputs.Container
}

// NewPluginRosterRow builds the row card with the id scoping its child ids.
// The status dot's icon size is a token expression the designer's reader
// does not model, so it is set here after Build.
func NewPluginRosterRow(id string) *PluginRosterRow {
	row := &PluginRosterRow{Container: inputs.NewContainer(id)}
	row.Build()
	if dot, ok := core.FindByID(row, id+"-dot").(*inputs.Label); ok {
		dot.IconSize = theme.Active().Tokens.Space(theme.IconUnitSm)
	}
	return row
}
