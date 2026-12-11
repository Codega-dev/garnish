// Package material re-exports the Material Symbols icon set from glimmer so
// garnish call sites that import "example.com/garnish/pkg/icons/material"
// continue to compile without changes. The SVG assets and rasterization logic
// now live in glimmer/icons/material.
package material

import (
	"image"

	"github.com/ricochet2200/glimmer/icons"
	gmat "github.com/ricochet2200/glimmer/icons/material"
)

// Set is the singleton IconSet for Material Symbols, delegating to glimmer.
var Set icons.IconSet = gmat.Set

// Get returns the icon rasterised at the requested pixel size.
func Get(name string, sizePx int) image.Image { return gmat.Get(name, sizePx) }

// Register installs a user-supplied SVG under name in the Material set.
func Register(name string, svg []byte) error { return gmat.Register(name, svg) }

// Names returns the sorted list of icon names available in this set.
func Names() []string { return gmat.Names() }
