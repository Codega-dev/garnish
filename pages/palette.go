package pages

import (
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// PaletteMime is the drag MIME type used for palette → canvas drops.
const PaletteMime = "application/x-garnish-widget-spec"

// PaletteItem is a draggable palette row representing a catalog entry.
// On a drag past the threshold it ships its widget Type as the payload.
// Embeds *inputs.Label so the entry label actually renders; the wrapper
// just adds the StartDrag method.
//
// ghostFn, when non-nil, is called at drag-start to produce a rendered
// preview of the widget — the cursor-following ghost the DragController
// paints under the user's hand. The canvas suppresses this ghost while
// it's painting its own inline preview (via DragEvent.PreviewPainted),
// so the two stay mutually exclusive: cursor ghost between containers,
// inline preview when over a valid drop site.
type PaletteItem struct {
	*inputs.Label
	Type    string
	ghostFn func() canvas.Surface
}

func NewPaletteItem(typ, label string, ghostFn func() canvas.Surface) *PaletteItem {
	lbl := inputs.NewLabel("palette_"+typ, label)
	tok := theme.Active().Tokens
	fg := tok.OnSurface
	// M3 / MUI list-item: flat row, no persistent background — tonal pill
	// per row created sawtooth gaps when stacked vertically. Hover / press
	// affordances come from the dispatcher overlay, not from a per-item
	// fill that always reads as "selected".
	lbl.SetStyle(&render.Style{
		Padding:   render.Box{Left: tok.Space(4), Top: tok.Space(2), Right: tok.Space(4), Bottom: tok.Space(2)},
		TextColor: &fg,
	})
	lbl.SetMinSize(160, 40)
	return &PaletteItem{Label: lbl, Type: typ, ghostFn: ghostFn}
}

// StartDrag (DragSource) ships the widget type as the payload and, when
// ghostFn is set, a pre-rendered widget image the DragController paints
// under the cursor while the cursor is between drop targets. The canvas
// flips DragEvent.PreviewPainted on once the cursor enters a container
// and its own inline preview is in the layout; DragController honors
// that flag and stops painting the cursor ghost so the user sees one
// affordance at a time.
func (p *PaletteItem) StartDrag(_ render.Point) *dnd.Payload {
	payload := &dnd.Payload{Type: PaletteMime, Data: p.Type}
	if p.ghostFn != nil {
		payload.Ghost = p.ghostFn()
	}
	return payload
}
