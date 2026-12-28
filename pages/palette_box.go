package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// PaletteBox is the command palette dialog's content: a box of a set size
// that a longer command list scrolls inside, so the palette keeps still while
// the filter changes the row count.
//
// **invariant:** it holds exactly one CommandPalette, declared in Build.
type PaletteBox struct {
	*inputs.Container
}

// newPaletteBox builds the box at w x h pixels.
func newPaletteBox(id string, w, h int) *PaletteBox {
	b := &PaletteBox{Container: inputs.NewContainer(id)}
	b.SetSelf(b)
	b.Build()
	b.SetFixedSize(w, h)
	return b
}

// palette returns the declared command palette.
func (b *PaletteBox) palette() *inputs.CommandPalette {
	p, _ := core.FindByID(b, "palette").(*inputs.CommandPalette)
	return p
}
