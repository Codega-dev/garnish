//go:build ignore
// +build ignore

// MUI / Material 3 dark scheme.
//
// This file is parsed at runtime by garnish via go/parser; it is NOT
// linked into the binary. The build tag above keeps `go build ./...` from
// pulling it in. Editing this file changes the theme on the next garnish
// launch — no rebuild required.
//
// The contract (enforced by example.com/garnish/app/themeconfig):
//
//   - A top-level `var Tokens = theme.Tokens{...}` keyed composite literal.
//   - Optional `var Overrides = map[string]render.Style{...}`.
//   - Field values are integer/float/string literals or `color.RGBA{R,G,B,A}`
//     composite literals (positional or keyed). Anything else is rejected
//     with a file:line error.
package theme

import (
	"image/color"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

var Tokens = theme.Tokens{
	// Primary
	Primary:   color.RGBA{0xd0, 0xbc, 0xff, 0xff},
	OnPrimary: color.RGBA{0x38, 0x1e, 0x72, 0xff},

	// Error
	Error:   color.RGBA{0xf2, 0xb8, 0xb5, 0xff},
	OnError: color.RGBA{0x60, 0x14, 0x10, 0xff},

	// SurfaceDim (the ground)
	SurfaceDim: color.RGBA{0x1c, 0x1b, 0x1f, 0xff},
	OnSurface:  color.RGBA{0xe6, 0xe0, 0xe9, 0xff},

	// Surface variants & containers
	SurfaceVariant:   color.RGBA{0x49, 0x45, 0x4f, 0xff},
	OnSurfaceVariant: color.RGBA{0xca, 0xc4, 0xd0, 0xff},
	SurfaceLowest:    color.RGBA{0x0f, 0x0d, 0x13, 0xff},
	SurfaceLow:       color.RGBA{0x1d, 0x1b, 0x20, 0xff},
	Surface:          color.RGBA{0x21, 0x1f, 0x26, 0xff},
	SurfaceHigh:      color.RGBA{0x2b, 0x29, 0x30, 0xff},
	SurfaceHighest:   color.RGBA{0x36, 0x34, 0x3b, 0xff},

	// Outline
	Outline:        color.RGBA{0x93, 0x8f, 0x99, 0xff},
	OutlineVariant: color.RGBA{0x49, 0x45, 0x4f, 0xff},

	// Inverse
	InversePrimary:   color.RGBA{0x67, 0x50, 0xa4, 0xff},
	InverseSurface:   color.RGBA{0xe6, 0xe0, 0xe9, 0xff},
	InverseOnSurface: color.RGBA{0x32, 0x2f, 0x35, 0xff},

	// Utility
	Scrim:  color.RGBA{0x00, 0x00, 0x00, 0xff},
	Shadow: color.RGBA{0x00, 0x00, 0x00, 0xff},

	// Semantic severity + aliases
	Accent:      color.RGBA{0xd0, 0xbc, 0xff, 0xff}, // = Primary
	Danger:      color.RGBA{0xf2, 0xb8, 0xb5, 0xff}, // = Error
	Warning:     color.RGBA{0xf2, 0xd5, 0x8a, 0xff},
	Success:     color.RGBA{0x94, 0xd9, 0xa4, 0xff},
	Info:        color.RGBA{0x9e, 0xca, 0xff, 0xff},
	OnInfo:      color.RGBA{0x00, 0x33, 0x5b, 0xff},
	Border:      color.RGBA{0x49, 0x45, 0x4f, 0xff}, // = OutlineVariant
	BorderFocus: color.RGBA{0xd0, 0xbc, 0xff, 0xff}, // = Primary
	Disabled:    color.RGBA{0x36, 0x34, 0x3b, 0xff}, // = SurfaceHighest

	// Spacing (4dp grid)

	// Shape scale
	RadiusXS:   4,
	RadiusSm:   8,
	RadiusMd:   12,
	RadiusLg:   16,
	RadiusXL:   28,
	RadiusFull: 100,

	// Motion (frames @ 60fps)
	MotionDurationShort:  6,  // ~100ms
	MotionDurationMedium: 15, // ~250ms
	MotionDurationLong:   30, // ~500ms

	// Drop indicator
	DropIndicator: color.RGBA{0xef, 0xb8, 0xc8, 0xff}, // = Tertiary
}

// Overrides stamps per-widget style edits on top of the theme returned by
// themes.Build(Tokens). Keys are dotted theme paths (e.g. Button.Hover,
// TextInput.Focused, Container.Default, ButtonVariants[0].Normal). Empty
// by default — themes.Build's derived defaults cover the standard MUI look.
var Overrides = map[string]render.Style{
	// "Button.Hover": {
	//     BackgroundColor: &color.RGBA{0x4f, 0x37, 0x8b, 0xff},
	//     BorderRadius:    20,
	// },
}
