//go:build !js

package docpage

import "github.com/ricochet2200/glimmer/slides"

// newSpeaker is nil: nothing reads aloud outside a browser, and a deck then has no
// button for it.
func newSpeaker(func(func())) slides.Speaker { return nil }
