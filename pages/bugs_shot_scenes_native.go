//go:build !js

package pages

import (
	// scenes is a registry that the widget-shots packages fill from their
	// own init. Linking them all is what lets Lookup resolve a finding's shot
	// name; without this import, every shot-package scene is a miss. The
	// browser build leaves the widget-shots scenes out (about 1.9 MB), so
	// there scenes.Lookup misses and a scene finding shows its source lines
	// or its facts.
	_ "github.com/ricochet2200/glimmer/scenes/all"
)
