//go:build ignore

package theme

import (
	"image/color"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

var Tokens = theme.Tokens{
	Primary:     color.RGBA{R: 0x65, G: 0x4b, B: 0xa8, A: 0xff},
	SpacingBase: 5,
}

var Overrides = map[string]render.Style{
	"ScrollArea.Track": {
		BackgroundColor: &color.RGBA{0x10, 0x20, 0x30, 0xff},
		BorderRadius:    24,
		Padding:         render.Box{Left: 8, Top: 4, Right: 8, Bottom: 4},
	},
	"Editor.Gutter": {
		BorderWidth: 3,
	},
}
