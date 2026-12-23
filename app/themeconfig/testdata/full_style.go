//go:build ignore

package theme

import (
	"image/color"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

var Tokens = theme.Tokens{
	Primary: color.RGBA{0x11, 0x22, 0x33, 0xff},
}

var Overrides = map[string]render.Style{
	"ScrollArea.Track": {
		BackgroundColor: &color.RGBA{R: 1, G: 2, B: 3, A: 4},
		BackgroundGradient: &render.Gradient{
			Start:     color.RGBA{5, 6, 7, 8},
			End:       color.RGBA{9, 10, 11, 12},
			Direction: "horizontal",
			Stops: []render.GradientStop{
				{Offset: 0.25, Color: color.RGBA{13, 14, 15, 16}},
				{Offset: 0.75, Color: color.RGBA{17, 18, 19, 20}},
			},
			Angle: 45,
		},
		BackgroundImageFit:   2,
		TextColor:            &color.RGBA{21, 22, 23, 24},
		StackedLabelColor:    &color.RGBA{25, 26, 27, 28},
		Padding:              render.Box{Left: 31, Top: 32, Right: 33, Bottom: 34},
		Margin:               render.Box{Left: 41, Top: 42, Right: 43, Bottom: 44},
		BorderWidth:          51,
		BorderColor:          &color.RGBA{52, 53, 54, 55},
		BorderRadius:         61,
		BorderRadiusTL:       62,
		BorderRadiusTR:       63,
		BorderRadiusBL:       64,
		BorderRadiusBR:       65,
		Elevation:            66,
		BackgroundColorToken: "token:Surface",
		TextColorToken:       "token:OnSurface",
		BorderColorToken:     "token:Outline",
		GradientStartToken:   "space:1",
		GradientEndToken:     "space:2",
		PaddingTokens:        render.BoxTokens{Left: "pl", Top: "pt", Right: "pr", Bottom: "pb"},
		MarginTokens:         render.BoxTokens{Left: "ml", Top: "mt", Right: "mr", Bottom: "mb"},
	},
}
