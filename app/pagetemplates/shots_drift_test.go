package pagetemplates

import "testing"

const regenCmd = "go generate ./app/pagetemplates/"

// TestShotsMatchRegistry is the thumbnail drift gate. It compares template
// hashes rather than pixels: the picker's cards must show the template as it
// is defined today, but a render's exact bytes depend on the platform's font
// rasteriser, so pixel equality is not something CI can hold anyone to.
func TestShotsMatchRegistry(t *testing.T) {
	for _, tmpl := range All() {
		shot, ok := Shot(tmpl.ID)
		if !ok {
			t.Errorf("template %q has no thumbnail; run: %s", tmpl.ID, regenCmd)
			continue
		}
		if got, want := shot.SpecHash, SpecHash(tmpl); got != want {
			t.Errorf("thumbnail for %q was rendered from an older version of the template; run: %s",
				tmpl.ID, regenCmd)
		}
		if shot.Width != ShotWidth || shot.Height != ShotHeight {
			t.Errorf("thumbnail for %q is %dx%d, want %dx%d; run: %s",
				tmpl.ID, shot.Width, shot.Height, ShotWidth, ShotHeight, regenCmd)
		}
		if png, ok := Thumbnail(tmpl.ID); !ok || len(png) == 0 {
			t.Errorf("template %q has a manifest entry but no image; run: %s", tmpl.ID, regenCmd)
		}
	}

	// An entry left behind by a renamed or deleted template would ship in the
	// binary forever, since the embed globs the whole directory.
	for _, e := range Shots() {
		if _, ok := Get(e.ID); !ok {
			t.Errorf("thumbnail %q belongs to no registered template; run: %s", e.ID, regenCmd)
		}
	}
}
