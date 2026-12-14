// Edit this file visually:
//
//	GARNISH_OPEN=cards/signal_binder.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (signalBinder *SignalBinder) Build() {
	signalBinder.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	signalBinder.SetStretch(1, 0)
	section := inputs.NewContainer(signalBinder.ID() + "-section")
	catalog.ApplyVariant(section, "Container", "Outlined")
	section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	section.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(1)}})
	section.SetStretch(1, 0)
	hdr := inputs.NewLabel(signalBinder.ID()+"-hdr", "")
	hdr.Typography = theme.UITextStyleCaption
	section.AddChild(hdr)
	rows := inputs.NewContainer(signalBinder.ID() + "-rows")
	rows.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	rows.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	rows.SetStretch(1, 0)
	grid := inputs.NewPropertyGrid(signalBinder.ID() + "-grid")
	grid.SetStretch(1, 0)
	rows.AddChild(grid)
	add := inputs.NewComboBox(signalBinder.ID()+"-add", []string{})
	add.SetComboVariant(inputs.ComboAutocomplete)
	add.SetPlaceholder("Add handler…")
	rows.AddChild(add)
	section.AddChild(rows)
	signalBinder.AddChild(section)

	// Wires
	grid.SubscribeEdited(func(v inputs.PropertyEdited) { signalBinder.OnRowsEdited(v) })
	grid.SubscribeAction(func(v inputs.PropertyActionEvent) { signalBinder.OnRowsAction(v) })
}
