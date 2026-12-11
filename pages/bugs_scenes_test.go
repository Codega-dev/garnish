package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/scenes"
)

// The bug review stages a widget finding by resolving its shot name through
// glimmer/scenes, and that registry holds only the scenes of the shot packages
// the binary links. "combobox-disabled" is registered by a widget-shots
// package, not by scenes itself, so it resolves only if pages links
// glimmer/scenes/all. Without the link the review falls back to the facts face
// for nearly every widget finding, and nothing else fails.
func TestBugShot_SceneRegistryLinksTheShotPackages(t *testing.T) {
	if _, ok := scenes.Lookup("combobox-disabled"); !ok {
		t.Fatalf("scenes.Lookup(%q) missed; %d scenes registered — pages must blank-import glimmer/scenes/all",
			"combobox-disabled", len(scenes.All()))
	}
}
