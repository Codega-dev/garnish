package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ResolveSeriesWidget reads one driven filter value off a live widget: a
// ComboBox value, or a Tree row key / row column. Unknown widgets, outputs
// and columns read missing (nil), and the lowering fails open to the whole
// series. Shared by the designer canvas preview, the served renderer, and
// page-level refreshes, so all three resolve exactly what the emitted
// binding resolves.
func ResolveSeriesWidget(w core.Widget, r models.SeriesWidgetRef) any {
	switch w := w.(type) {
	case *inputs.ComboBox:
		if r.Field == "value" && r.Column == "" {
			return w.Value()
		}
	case *inputs.Tree:
		switch r.Field {
		case "selectedRow":
			if r.Column == "" {
				return string(w.SelectedRowKey())
			}
			return w.SelectedRowField(r.Column)
		case "activatedRow":
			if r.Column == "" {
				return string(w.ActivatedRowKey())
			}
			return w.ActivatedRowField(r.Column)
		case "actionRow":
			if r.Column == "" {
				return string(w.ActionRowKey())
			}
			return w.ActionRowField(r.Column)
		}
	}
	return nil
}
