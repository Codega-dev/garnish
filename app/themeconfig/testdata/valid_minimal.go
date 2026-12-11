//go:build ignore

package theme

import (
	"image/color"

	"github.com/ricochet2200/glimmer/theme"
)

var Tokens = theme.Tokens{
	Primary:     color.RGBA{0xd0, 0xbc, 0xff, 0xff},
	SurfaceDim:  color.RGBA{0x1c, 0x1b, 0x1f, 0xff},
	SpacingBase: 4,
}
