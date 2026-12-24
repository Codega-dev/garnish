package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/render"
)

// measuresZeroWhenDropped lists the catalog types that legitimately measure to
// a zero inline size when freshly constructed from DefaultProps: the empty base
// type, plus overlays / popups / deferred hosts that only take up space once
// triggered (opened, shown, populated) rather than the instant they land on the
// canvas. They never render a static inline drop preview, so the "a dropped
// widget must have a non-zero footprint" requirement below exempts them.
//
// Everything NOT in this map must measure non-zero — otherwise its palette drag
// ghost, its inline drop preview, and the dropped node all render blank (all
// three go through Canvas.constructAsDropped → Measure/Draw). That is exactly
// how Alert regressed: constructed body-less it measured 0×0.
//
// Adding a widget here is a deliberate statement that it has no inline
// appearance when dropped. If a new widget lands blank because it needs seed
// content, fix catalog.DefaultProps (like Alert/Checkbox/ButtonGroup) — or,
// when the content is child nodes rather than a scalar prop,
// catalog.DefaultChildren (like Stepper) — instead of exempting it here.
var measuresZeroWhenDropped = map[string]string{
	"BaseWidget":     "the empty base type — nothing to render",
	"Dialog":         "modal overlay; its body paints in an overlay pass, not inline",
	"Drawer":         "slide-out panel; hidden until Open",
	"ImageDialog":    "modal overlay; Editor.OpenImageDialog opens it bound to one image embed, and it paints only while shown",
	"LinkDialog":     "modal overlay; Editor.OpenLinkDialog opens it on the editor's selection, and it paints only while shown",
	"Menu":           "popup; paints only while open",
	"MenuBar":        "menu-bar host; empty (0 width) until menus are added via API — no scalar prop to seed",
	"OpenFileDialog": "modal overlay",
	"PickerPanels":   "the color picker's tab body — a child-hosting composite that shows one panel at a time; empty (0×0) until populated, not a standalone palette widget",
	"Spacer":         "runtime no-op; the canvas paints its designer placeholder via InDesigner hooks, not Measure",
	"Timeline":       "empty feed; rows render from events via SetEvents/AppendEvent/SetSource, none of which a palette drop provides — populate to preview",
	"ToolTip":        "popup; paints only on hover",
}

// TestDropPreviewIsVisible is the requirement lock for the drag-and-drop ghost.
// A widget dropped from the palette must have a visible footprint: its cursor
// ghost, inline drop preview, and the dropped node itself are all produced by
// the same construction — default props plus default children — followed by
// Measure/Draw, so a type that measures to 0×0 there is invisible on all three
// surfaces. A zero-sized preview also never becomes the *inline* preview:
// insertGhostAt only keeps a ghost that picked up real bounds, so the drag
// degrades to a bare outline floating at the cursor.
//
// The reproduced regressions were Alert (constructed body-less it measured 0×0)
// and Stepper (constructed step-less, same). Alert seeds Body through
// catalog.DefaultProps; Stepper's steps are child nodes, so they seed through
// catalog.DefaultChildren. This test fails if either — or any other non-exempt
// widget — regresses to a zero-sized construction, and it fails "closed": a
// brand-new blank widget must either get seed content or be explicitly
// justified in measuresZeroWhenDropped.
func TestDropPreviewIsVisible(t *testing.T) {
	c := newTestCanvas(t)
	reg := catalog.New()
	for _, typ := range reg.Types() {
		entry := reg.Get(typ)
		if entry == nil {
			continue
		}
		_, exempt := measuresZeroWhenDropped[typ]

		w := c.constructAsDropped(typ, "preview-"+typ)
		if w == nil {
			if !exempt {
				t.Errorf("%s: constructAsDropped returned nil — no widget to preview under the cursor", typ)
			}
			continue
		}

		sz := w.Measure(render.Constraints{MaxW: 240, MaxH: 160})
		if (sz.W <= 0 || sz.H <= 0) && !exempt {
			t.Errorf("%s: constructed as it would be dropped it measures %dx%d — it would drop as an invisible ghost/preview. "+
				"Seed content in catalog.DefaultProps (see the Alert/Checkbox/ButtonGroup cases) or, when the content is "+
				"child nodes rather than a scalar prop, in catalog.DefaultChildren (see Stepper), "+
				"or, if it genuinely has no inline appearance, add it to measuresZeroWhenDropped with a reason.",
				typ, sz.W, sz.H)
		}
	}
}
