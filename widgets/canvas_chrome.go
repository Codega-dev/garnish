package widgets

import (
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build installs the canvas's base chrome. This is deliberately NOT a
// .glimmer.go scaffold: the styling reads live theme tokens, which the
// designer round-trip would flatten into literals on save. Canvas is the
// designer surface itself — its constructor takes runtime arguments, so
// it can never be palette-dropped or visually edited anyway.
func (c *Canvas) Build() {
	tok := theme.Active().Tokens
	c.Base().SetStretch(1, 1)
	// Use SurfaceDim (darker than Surface chrome) so the root widget
	// stands out visually against the canvas chrome.
	bg := tok.SurfaceDim
	c.Base().SetStyle(&render.Style{
		BackgroundColor: &bg,
		BorderRadius:    radiusMd,
		Padding:         render.Box{Left: tok.Space(4), Top: tok.Space(4), Right: tok.Space(4), Bottom: tok.Space(4)},
	})
	c.Base().SetLayout(layout.NewVerticalLayout(tok.Space(3)))
}
