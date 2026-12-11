package testdata

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

type NamedSpacing struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (namedSpacing *NamedSpacing) Build() {
	namedSpacing.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	hbox := inputs.NewContainer("hbox")
	hbox.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	namedSpacing.AddChild(hbox)
	grid := inputs.NewContainer("grid")
	grid.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(theme.GapUnitLoose), theme.Active().Tokens.Space(theme.GapUnitLoose)))
	namedSpacing.AddChild(grid)
	wrap := inputs.NewContainer("wrap")
	wrap.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.ScreenMarginUnits), theme.Active().Tokens.Space(theme.ScreenMarginUnits)))
	namedSpacing.AddChild(wrap)
	pad := inputs.NewContainer("pad")
	pad.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(2), Right: 3, Bottom: 0}, Margin: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: 6}})
	namedSpacing.AddChild(pad)
	sized := inputs.NewContainer("sized")
	sized.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	sized.SetMinSize(theme.Active().Tokens.Space(theme.RowUnitDefault), 480)
	namedSpacing.AddChild(sized)
	plain := inputs.NewContainer("plain")
	plain.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	namedSpacing.AddChild(plain)
}
