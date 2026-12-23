//go:build shots

// dnd_shots.go builds drag-and-drop scenes for visual review. Each scene
// stages a populated Canvas, primes the canvas's drag-over state with a
// fake DragEvent at a fixed cursor position, then paints the canvas
// plus — when the canvas didn't publish PreviewPainted=true on the
// OnDragOver — a cursor-following ghost mirroring what
// dnd.DragController.DrawOverlay paints in production. The two
// affordances are mutually exclusive: inline preview when over a drop
// target, cursor ghost between targets.
package main

import (
	"image"
	"image/color"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/pages"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// dragScene wraps a Canvas plus a fake drag-in-progress state. On Draw
// it primes the canvas's OnDragOver once (so the inline preview widget
// + drop-target ring paint), then paints the canvas. No cursor-side
// overlay — the canvas's inline preview is the only affordance.
type dragScene struct {
	*core.BaseWidget
	canvas      *widgets.Canvas
	cursor      render.Point
	payloadType string // catalog Type carried by the drag (e.g. "NotificationList")
	primed      bool
	// previewPainted captures the most recent OnDragOver's
	// PreviewPainted flag — when false (cursor between containers) the
	// scene paints the cursor-following ghost the same way
	// dnd.DragController.DrawOverlay does in production. When true (an
	// inline preview is in the layout), the cursor ghost is skipped so
	// the user sees one affordance at a time.
	previewPainted bool
	// ghostImg is the rendered widget the cursor follows; built lazily
	// the first time Draw runs so we don't have to track the registry
	// + scene size through every shot factory.
	ghostImg image.Image
	// canvasInset, when > 0, shrinks the canvas inside the scene by
	// that many pixels on each side. Used by the
	// cursor-ghost-over-empty scene so the canvas occupies only part
	// of the scene region and the cursor can land in the surrounding
	// surface fill (where no drop target exists).
	canvasInset int
}

func (s *dragScene) Measure(c render.Constraints) render.Size {
	// Always claim the scene's max dimensions so renderOneInFrame stops
	// centering the canvas at its natural (content) size. Production wraps
	// the Canvas in a splitter that hands it specific bounds; here we want
	// the same fill-the-region semantics so cursor coords are stable.
	return render.Size{W: c.MaxW, H: c.MaxH}
}

func (s *dragScene) Layout(r render.Rect) {
	s.SetBounds(r)
	cr := r
	if s.canvasInset > 0 {
		cr = render.Rect{
			X: r.X + s.canvasInset,
			Y: r.Y + s.canvasInset,
			W: r.W - 2*s.canvasInset,
			H: r.H - 2*s.canvasInset,
		}
	}
	s.canvas.Layout(cr)
}

func (s *dragScene) Draw(screen canvas.Surface) {
	if !s.primed {
		ev := &core.DragEvent{
			Pos:         s.cursor,
			PayloadType: pages.PaletteMime,
			Payload:     s.payloadType,
		}
		s.canvas.OnDragEnter(ev)
		s.canvas.OnDragOver(ev)
		s.previewPainted = ev.PreviewPainted
		s.primed = true
	}
	s.canvas.Draw(screen)
	// Cursor-following ghost — only paints when the canvas didn't
	// publish a PreviewPainted=true on the last OnDragOver. Mirrors
	// dnd.DragController.DrawOverlay (50 % alpha, centered on cursor).
	if !s.previewPainted && s.ghostImg != nil {
		gw, gh := s.ghostImg.Bounds().Dx(), s.ghostImg.Bounds().Dy()
		x, y := s.cursor.X-gw/2, s.cursor.Y-gh/2
		// White tint at 50% alpha reproduces the old ColorScale.ScaleAlpha(0.5).
		screen.DrawImageRectTinted(s.ghostImg, image.Rect(x, y, x+gw, y+gh), color.RGBA{0xff, 0xff, 0xff, 0x80})
	}
}

// dndBaseDoc returns a freshly built Document whose root container holds
// the widgets named in childTypes — used as the "existing canvas content"
// backdrop for each DnD scene. IDs are derived from index + type to keep
// them readable in failures. Uses the default Vertical layout.
func dndBaseDoc(childTypes []string) *models.Document {
	return dndLayoutDoc("Vertical", 0, childTypes)
}

// dndLayoutDoc is the layout-aware variant: caller picks the root
// container's layout engine ("Vertical"/"Horizontal"/"Grid"/"Wrap")
// and, for Grid, the column count via cols (0 → catalog default of 2).
// Anything else `models.New()` defaults stays untouched.
func dndLayoutDoc(layoutKind string, cols int, childTypes []string) *models.Document {
	doc := models.New()
	if layoutKind != "" {
		doc.Root.Props["layout"] = layoutKind
	}
	if cols > 0 {
		doc.Root.Props["cols"] = cols
	}
	for i, t := range childTypes {
		id := letterID(i) + "_" + t
		doc.AddChild("root", models.NodeJSON{Type: t, ID: id})
	}
	return doc
}

func letterID(i int) string {
	return string(rune('a' + i))
}

// newDragScene constructs a populated Canvas + dragScene wrapper. cursor
// is in scene-local pixels; payloadType is the catalog Type being
// dragged. The Canvas's registry is a freshly populated `catalog.New()`
// — fine for glimmer-shipped widgets (they're available via glimcat at
// init); project widgets would need projectwidgets.RegisterAll.
func newDragScene(childTypes []string, payloadType string, cursor render.Point) core.Widget {
	return newLayoutDragScene("Vertical", 0, childTypes, payloadType, cursor)
}

// newLayoutDragScene is the layout-aware variant. layoutKind picks the
// root container's layout engine; cols sets the Grid column count (0 to
// keep the catalog default of 2). Everything else mirrors newDragScene.
//
// A Vertical layout (AlignStretch on cross-axis) is installed on the
// Canvas BaseWidget itself so the root CanvasNode is stretched to fill
// the scene horizontally and vertically. Without it, the canvas's
// default top-left stacking would shrink the root container to its
// content's natural width — Horizontal / Wrap containers would
// then pack at the top-left corner of the scene and the cursor coords
// would depend on the doc contents rather than the scene dimensions.
func newLayoutDragScene(layoutKind string, cols int, childTypes []string, payloadType string, cursor render.Point) core.Widget {
	reg := catalog.New()
	doc := dndLayoutDoc(layoutKind, cols, childTypes)
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &dragScene{
		BaseWidget:  core.NewBaseWidget("dnd_scene"),
		canvas:      canvas,
		cursor:      cursor,
		payloadType: payloadType,
		ghostImg:    renderShotGhost(reg, payloadType),
	}
}

// renderShotGhost mirrors the production designer's renderWidgetGhost
// helper: construct a fresh widget of `typ` via sourcetrip, lay it out
// at a sensible natural size, and rasterize to an off-screen image.
// Used so the cursor-following ghost in shot scenes matches what the
// designer paints under the user's hand during a real palette drag.
func renderShotGhost(reg *catalog.Registry, typ string) image.Image {
	entry := reg.Get(typ)
	if entry == nil {
		return nil
	}
	w := sourcetrip.Construct(entry.ConstructKey(), "ghost-"+typ, reg.DefaultProps(typ))
	if w == nil {
		return nil
	}
	const maxW, maxH = 240, 160
	sz := w.Measure(render.Constraints{MaxW: maxW, MaxH: maxH})
	if sz.W <= 0 {
		sz.W = 120
	}
	if sz.H <= 0 {
		sz.H = 36
	}
	w.Layout(render.Rect{W: sz.W, H: sz.H})
	surf := canvas.NewCPUSurface(sz.W, sz.H)
	w.Draw(surf)
	return surf.Image()
}

// buildDndAlertBetweenInputs drops an Alert into the gap between two
// existing TextInputs. The cursor lands in the second input's
// top-fuzz zone so computeDropIndex returns 1. Expected: the Alert
// preview is inserted at index 1, splitting the two TextInputs.
func buildDndAlertBetweenInputs() core.Widget {
	return newDragScene([]string{"TextInput", "TextInput"}, "NotificationList", render.Point{X: 270, Y: 70})
}

// buildDndAlertAfterInputs drops an Alert past both TextInputs into the
// container's trailing whitespace — the append-end case. Expected:
// the two TextInputs stay at the top of the container, Alert preview
// at the bottom.
func buildDndAlertAfterInputs() core.Widget {
	return newDragScene([]string{"TextInput", "TextInput"}, "NotificationList", render.Point{X: 270, Y: 170})
}

// buildDndButtonOverEmpty drops a Button onto an empty Container —
// exercises the empty-parent path (index 0, no siblings to shift).
// Expected: tinted Button preview rendered inside the container.
func buildDndButtonOverEmpty() core.Widget {
	return newDragScene(nil, "Button", render.Point{X: 270, Y: 90})
}

// ── Horizontal layout ───────────────────────────────────────────────────
//
// Horizontal / Wrap containers don't stretch their content area —
// they pack children at their natural widths starting from the left.
// The cursor coords below were dialled in by inspecting prior shot
// runs; if you resize a scene you'll need to retune.
//
// Widget choices lean on Button / NumberInput / TextInput / Card —
// these all have a visible default rendering. Switch / Checkbox /
// Chip / Slider construct empty (no label, no range) and read as tiny
// boxes, so they're avoided here.

// buildDndHorizontalNumberBetweenButtons stages a row of two Buttons in
// a Horizontal Container and drops a NumberInput between them.
// Cursor lands in the second Button's left-fuzz zone. Expected:
// NumberInput preview at index 1, the two Buttons split around it.
func buildDndHorizontalNumberBetweenButtons() core.Widget {
	return newLayoutDragScene("Horizontal", 0,
		[]string{"Button", "Button"}, "NumberInput",
		render.Point{X: 105, Y: 60})
}

// buildDndHorizontalCardAfterRow drops a Container past the trailing edge
// of [Button, NumberInput, TextInput] in a Horizontal Container.
// Exercises the append-end path on the X axis and renders a Container
// preview — variety beyond the input widgets.
func buildDndHorizontalCardAfterRow() core.Widget {
	return newLayoutDragScene("Horizontal", 0,
		[]string{"Button", "NumberInput", "TextInput"}, "Container",
		render.Point{X: 360, Y: 60})
}

// ── Wrap layout ──────────────────────────────────────────────

// buildDndWrapTextInputBetween drops a TextInput between two
// existing widgets in a Wrap container. Wrap uses the
// horizontal-axis computeDropIndex path (per Canvas.parentLayoutVertical),
// so cursor X picks the insert position. The scene is sized tall so
// the wrapped TextInput is fully visible — TextInput's natural width
// forces a wrap in this container width.
func buildDndWrapTextInputBetween() core.Widget {
	return newLayoutDragScene("Wrap", 0,
		[]string{"NumberInput", "Button"}, "TextInput",
		render.Point{X: 230, Y: 60})
}

// buildDndWrapButtonWrap stages a Wrap container with
// [Button, TextInput] and drops a Button between them. The preview
// goes at index 1, and the existing TextInput wraps to row 2 because
// Button + Button_preview already consume the row width. Exercises
// the wrap-on-insert path that distinguishes Wrap from Horizontal.
func buildDndWrapButtonWrap() core.Widget {
	return newLayoutDragScene("Wrap", 0,
		[]string{"Button", "TextInput"}, "Button",
		render.Point{X: 220, Y: 60})
}

// buildDndWrapManyWrap stages a Wrap container with eight
// existing children of varied widths and drops a TextInput between
// them. The wrap layout has to spread the row across multiple lines —
// useful for catching layouts that pack everything into one row or
// fail to wrap when the natural total exceeds the container width.
// Cursor lands roughly in row 2 so the preview pushes the second-row
// trailing widgets onto a third row.
func buildDndWrapManyWrap() core.Widget {
	return newLayoutDragScene("Wrap", 0,
		[]string{
			"Button", "NumberInput", "Button",
			"NumberInput", "Button", "Button",
			"NumberInput", "Button",
		}, "TextInput",
		render.Point{X: 320, Y: 110})
}

// ── Spacer scenes ───────────────────────────────────────────────────────
//
// Spacer renders nothing at runtime (Draw is a no-op when
// InDesigner=false). The canvas sets InDesigner=true via
// installDesignerHooks for materialized Spacers and via
// applyPreviewDesignerHooks for the inline preview — both paths render
// the dashed-border placeholder with directional arrows.

// buildDndHorizontalDropAroundHSpacer stages a Horizontal Container
// holding [Button, HSpacer, Button]. The HSpacer (with StretchH=1)
// pushes the two Buttons to opposite ends of the row. Cursor lands
// in the Spacer's right zone — exercises dropping past a stretching
// spacer that's already in the layout.
func buildDndHorizontalDropAroundHSpacer() core.Widget {
	return newLayoutDragScene("Horizontal", 0,
		[]string{"Button", "HSpacer", "Button"}, "NumberInput",
		render.Point{X: 350, Y: 60})
}

// buildDndVerticalSpacerAsPreview stages a Vertical Container with
// two TextInputs and drops a VSpacer between them. The preview is
// the Spacer itself — renders as a dashed-border placeholder with
// vertical arrows (the VSpacer flavour), tinted by the drop-indicator
// overlay. Exercises the buildPreviewWidget → applyPreviewDesignerHooks
// path that lets the user see "this is what you're dropping" for
// invisible-at-runtime widgets.
func buildDndVerticalSpacerAsPreview() core.Widget {
	return newLayoutDragScene("Vertical", 0,
		[]string{"TextInput", "TextInput"}, "VSpacer",
		render.Point{X: 270, Y: 115})
}

// buildDndHorizontalHSpacerAsPreview stages a Horizontal Container
// with two Buttons and drops an HSpacer between them. The preview
// renders as a dashed-border placeholder with horizontal arrows —
// the spec for HSpacer authoring (push siblings to opposite ends of
// the row).
func buildDndHorizontalHSpacerAsPreview() core.Widget {
	return newLayoutDragScene("Horizontal", 0,
		[]string{"Button", "Button"}, "HSpacer",
		render.Point{X: 105, Y: 60})
}

// ── Grid layout ─────────────────────────────────────────────────────────
//
// GridLayout fills cells row-major across `cols` columns. computeDropIndex
// has a Grid branch (gridDropIndex) that maps BOTH cursor axes to a cell —
// the row by Y, the column by X — so the drop slot follows the cell under
// the cursor, and escalateForEdgeDrop skips Grid targets so a hover never
// bounces out of the grid. These scenes exercise empty / row-start / append /
// second-row / interior-column drops.
//
// Cursor coords were dialled in against the rendered shots; retune if you
// resize a scene. Widgets are visually distinct (Button / NumberInput /
// TextInput / Card) so each cell is identifiable.

// buildDndGridIntoEmpty drops a Button into an empty 3-column Grid. The
// empty-parent path returns idx 0 — the preview fills the first cell
// (row 0, col 0). Exercises that a Grid container materialized from a doc
// now renders + accepts a drop at all (the GridLayout children fallback).
func buildDndGridIntoEmpty() core.Widget {
	return newLayoutDragScene("Grid", 3, nil, "Button",
		render.Point{X: 110, Y: 70})
}

// buildDndGridDropAtRowStart stages a 3-column Grid holding [Button,
// NumberInput, TextInput] (one row) and parks the cursor in the upper band
// of row 0. computeDropIndex returns 0, so the preview takes cell 0 and the
// three existing cells shift one slot right — TextInput wraps to row 1.
func buildDndGridDropAtRowStart() core.Widget {
	return newLayoutDragScene("Grid", 3,
		[]string{"Button", "NumberInput", "TextInput"}, "NotificationList",
		render.Point{X: 110, Y: 24})
}

// buildDndGridAppend stages the same 3-column Grid but parks the cursor
// BELOW row 0. The cursor clears every cell's Y band, so computeDropIndex
// returns 3 (append) and the preview lands in a freshly-opened cell at row
// 1, col 0 — the "creates a new column/cell" outcome.
func buildDndGridAppend() core.Widget {
	return newLayoutDragScene("Grid", 3,
		[]string{"Button", "NumberInput", "TextInput"}, "NotificationList",
		render.Point{X: 110, Y: 120})
}

// buildDndGridSecondRow stages a 2-column Grid holding four cells [Button,
// NumberInput, TextInput, Container] — two full rows. The cursor sits in the
// upper band of row 1 (the second row). computeDropIndex skips past both
// row-0 cells (same Y) and returns 2, so the preview takes the row-1, col-0
// slot and TextInput/Container shift down. Targeting a row start works; targeting
// a column within the row does not.
func buildDndGridSecondRow() core.Widget {
	return newLayoutDragScene("Grid", 2,
		[]string{"Button", "NumberInput", "TextInput", "Container"}, "NotificationList",
		render.Point{X: 110, Y: 96})
}

// buildDndGridIntoColumn parks the cursor over the MIDDLE cell of row 0
// (NumberInput, x∈[138,222], y∈[40,80]) — well inside the row, not above it.
// The 2D grid drop logic maps X→column and Y→row, so the preview lands in
// that column (index 1, between the Button and the NumberInput): it follows
// the cursor's cell instead of collapsing to the row start. This is the case
// that used to be broken — the column was ignored and every row-0 hover
// resolved to cell 0. Compare garnish-dnd-horizontal-number-between-buttons.
func buildDndGridIntoColumn() core.Widget {
	return newLayoutDragScene("Grid", 3,
		[]string{"Button", "NumberInput", "TextInput"}, "Button",
		render.Point{X: 160, Y: 60})
}

// ── Nested-container scenes ─────────────────────────────────────────────

// buildDndAlertAboveNestedRow stages a Vertical root container holding
// a Horizontal "form row" (Group ID + From ticket ID + To ticket ID
// TextInputs) and drops an Alert with the cursor at the TOP edge of
// the horizontal row. Without Canvas.escalateForEdgeDrop, the
// innermost-container-wins target detection would land the Alert
// INSIDE the horizontal row (between the TextInputs); with the
// escape, the target bubbles up to the Vertical root so the Alert
// becomes a sibling of the row.
//
// This is the user-reported "I want the alert above the row, not in
// the row" case from the ticket-links page.
func buildDndAlertAboveNestedRow() core.Widget {
	const W, H = 720, 200
	reg := catalog.New()
	doc := models.New()
	// Root is Vertical (models.New() default), holding one Horizontal
	// sub-container with three TextInputs.
	doc.AddChild("root", models.NodeJSON{
		Type: "Container",
		ID:   "row",
		Props: map[string]interface{}{
			"layout":  "Horizontal",
			"spacing": 8,
		},
	})
	for _, label := range []string{"Group ID", "From ticket ID", "To ticket ID"} {
		id := "input_" + label
		doc.AddChild("row", models.NodeJSON{
			Type: "TextInput",
			ID:   id,
			Props: map[string]interface{}{
				"label": label,
			},
		})
	}
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &dragScene{
		BaseWidget:  core.NewBaseWidget("dnd_scene"),
		canvas:      canvas,
		cursor:      render.Point{X: 360, Y: 38}, // top edge of the row
		payloadType: "NotificationList",
		ghostImg:    renderShotGhost(reg, "NotificationList"),
	}
}

// buildDndAlertIntoNestedRow uses the same nested layout but places
// the cursor in the MIDDLE of the horizontal row (vertically centered
// on the inputs). This is the "drop into the row" intent — escape
// shouldn't fire, the row stays the target.
func buildDndAlertIntoNestedRow() core.Widget {
	const W, H = 720, 200
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Container",
		ID:   "row",
		Props: map[string]interface{}{
			"layout":  "Horizontal",
			"spacing": 8,
		},
	})
	for _, label := range []string{"Group ID", "From ticket ID", "To ticket ID"} {
		id := "input_" + label
		doc.AddChild("row", models.NodeJSON{
			Type: "TextInput",
			ID:   id,
			Props: map[string]interface{}{
				"label": label,
			},
		})
	}
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &dragScene{
		BaseWidget:  core.NewBaseWidget("dnd_scene"),
		canvas:      canvas,
		cursor:      render.Point{X: 200, Y: 60}, // middle of the row
		payloadType: "NotificationList",
		ghostImg:    renderShotGhost(reg, "NotificationList"),
	}
}

// buildDndAlertAboveFileExplorer stages a Vertical root containing a
// single FileExplorer widget — the "file_browser.glimmer.go" page the
// user opens when they reach for the file browser. The cursor lands
// in the canvas root's whitespace ABOVE the FileExplorer's bounds
// (Y=4 — well inside the root's top padding band, well above the
// explorer's own top edge).
//
// Expected: the drop preview is the Alert inserted at index 0 of the
// root, ABOVE the FileExplorer. The user-reported regression is that
// the dispatcher captures the drop INTO the FileExplorer instead —
// rendering a target ring around the explorer and dropping the Alert
// as its child rather than its sibling. Re-run after any change to
// canvas.OnDragOver or escalateForEdgeDrop to confirm the regression
// hasn't reappeared.
func buildDndAlertAboveFileExplorer() core.Widget {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "FileExplorer",
		ID:   "browser",
	})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &dragScene{
		BaseWidget:  core.NewBaseWidget("dnd_scene"),
		canvas:      canvas,
		cursor:      render.Point{X: 270, Y: 4},
		payloadType: "NotificationList",
		ghostImg:    renderShotGhost(reg, "NotificationList"),
	}
}

// buildDndStepperIntoContainer is the regression scene for "the Stepper's drag
// preview isn't working". A Stepper's steps are child nodes rather than a scalar
// prop, so a freshly-constructed one used to hold no steps, measure 0x0, and be
// rejected as an inline preview — the drag showed a bare outline with nothing in
// it. Expected: a real three-step rail rendered at the drop site, with the
// sitting label pushed out of the way.
func buildDndStepperIntoContainer() core.Widget {
	return newDragScene([]string{"Label"}, "Stepper", render.Point{X: 270, Y: 70})
}

// buildDndButtonIntoStepperStep aims a drag at a populated Stepper's body — the
// Container of the step being shown. Expected: the preview lands inside that
// step, not on the rail. A Stepper is a managed container: it takes no drop
// itself, so a drag can never put a widget on a step nobody is looking at, and
// dropping never adds a step (that is the inspector's header gear).
func buildDndButtonIntoStepperStep() core.Widget {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Stepper",
		ID:   "wizard",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Account"}},
			{Type: "Container", ID: "s1", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Address"}},
			{Type: "Container", ID: "s2", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Review"}},
		},
	})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &dragScene{
		BaseWidget:  core.NewBaseWidget("dnd_scene"),
		canvas:      canvas,
		cursor:      render.Point{X: 250, Y: 90},
		payloadType: "Button",
		ghostImg:    renderShotGhost(reg, "Button"),
	}
}

// buildDndStepperIntoDialog drops a Stepper into a Dialog page — the "author a
// modal" surface. It covers two fixes at once: the Dialog routes an indexed
// insert and a removal to its internal body (so the preview lands there and is
// taken back out again), and the Stepper arrives with steps to show.
func buildDndStepperIntoDialog() core.Widget {
	reg := catalog.New()
	doc := models.NewDialog()
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &dragScene{
		BaseWidget:  core.NewBaseWidget("dnd_scene"),
		canvas:      canvas,
		cursor:      render.Point{X: 300, Y: 120},
		payloadType: "Stepper",
		ghostImg:    renderShotGhost(reg, "Stepper"),
	}
}

// buildDndAlertAboveSplitterPage mirrors the real files.glimmer.go
// layout: a Vertical root holds a Splitter; the splitter's right slot
// is a Vertical Container with a header label + a TabView. Cursor
// lands at the TOP of the right slot — the natural place the user
// aims when they want a banner above the whole page.
//
// Expected: edge-escape recognises that Splitter only holds two
// children (left/right) and recurses past it, so the Alert preview
// lands at index 0 of the canvas ROOT (above the splitter) and spans
// the full canvas width. Before the multi-level-past-Splitter fix
// the escalation stopped AT the splitter, inserting a third sibling
// into a fixed-arity container — the preview rendered in nonsense
// bounds (a tiny strip / piled on top of an existing widget).
func buildDndAlertAboveSplitterPage() core.Widget {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Splitter",
		ID:   "page-split",
		Props: map[string]interface{}{
			"Orientation": "SplitterVertical",
			"Ratio":       0.25,
		},
	})
	doc.AddChild("page-split", models.NodeJSON{
		Type: "Container",
		ID:   "left-slot",
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 0,
		},
	})
	doc.AddChild("left-slot", models.NodeJSON{
		Type: "Label",
		ID:   "left-title",
		Props: map[string]interface{}{
			"text": "Files",
		},
	})
	doc.AddChild("page-split", models.NodeJSON{
		Type: "Container",
		ID:   "right-slot",
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 0,
		},
	})
	doc.AddChild("right-slot", models.NodeJSON{
		Type: "Label",
		ID:   "right-title",
		Props: map[string]interface{}{
			"text": "Double-click a file in the explorer to open it",
		},
	})
	doc.AddChild("right-slot", models.NodeJSON{
		Type: "TabView",
		ID:   "right-tabs",
	})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &dragScene{
		BaseWidget: core.NewBaseWidget("dnd_scene"),
		canvas:     canvas,
		// Y=14 — inside the right slot's top edge band. Without
		// multi-level escape this lands "inside the splitter" at an
		// undefined position; with the fix the escalation walks
		// past the splitter to the canvas root.
		cursor:      render.Point{X: 360, Y: 14},
		payloadType: "NotificationList",
		ghostImg:    renderShotGhost(reg, "NotificationList"),
	}
}

// ── Canvas-move commit scenes ───────────────────────────────────────────
//
// Unlike the palette-drop scenes above (which only prime OnDragOver and paint
// the preview), these drive a FULL canvas-move drag through a real
// dnd.DragController — press an existing node, drag it into another container,
// release — then render the AFTER-commit state. They exercise the half the
// preview scenes can't: that the drop actually lands.
//
// The scenario is the user-reported "I drag container B (a sibling) up into
// container A and the ghost shows, but it never drops in." The canvas captures
// the mouse for a node-move; the inline-ghost reflow (B collapses as it's
// pulled out, A grows) was drifting the controller's hit-test off the canvas,
// firing a spurious OnDragLeave that cancelled the drop. The fix makes the
// DragController honor mouse capture, so the captured canvas stays the drop
// target. The rendered shot must show B nested INSIDE A — if B still sits as a
// separate sibling below A, the commit was lost.

type moveCommitScene struct {
	*core.BaseWidget
	canvas *widgets.Canvas
	dragID string // node to move
	intoID string // container to drop it into
	ran    bool
}

func (s *moveCommitScene) Measure(c render.Constraints) render.Size {
	return render.Size{W: c.MaxW, H: c.MaxH}
}

func (s *moveCommitScene) Layout(r render.Rect) {
	s.SetBounds(r)
	s.canvas.Layout(r)
}

func (s *moveCommitScene) Draw(screen canvas.Surface) {
	if !s.ran {
		s.ran = true
		s.runMove()
		s.canvas.Layout(s.Bounds()) // re-layout the tree moveNode rebuilt
	}
	s.canvas.Draw(screen)
}

// runMove presses the drag node and drags it into the target container,
// releasing inside the target's lower interior. It drives a real
// dnd.DragController and takes mouse capture the way the live canvas does for a
// node-move, so the drop resolves through the same path as production.
func (s *moveCommitScene) runMove() {
	drag := s.canvas.FindCanvasNode(s.dragID)
	into := s.canvas.FindCanvasNode(s.intoID)
	if drag == nil || into == nil {
		return
	}
	db := drag.Bounds()
	ib := into.Bounds()
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)
	dc := dnd.NewController()
	now := time.Now()
	press := render.Point{X: db.X + db.W/2, Y: db.Y + db.H/2}
	dc.OnMouseDown(drag, press)
	// Cross the drag threshold → activates the drag + inline ghost.
	dc.OnMouseMove(s.canvas, render.Point{X: press.X + 12, Y: press.Y - 12}, now)
	// The live canvas captures the mouse for a node-move; replicate it so the
	// drop target stays the canvas even as the inline-ghost reflow shifts the
	// hit-test (DragController.resolveTarget honors capture).
	dispatch.CaptureMouse(s.canvas)
	// Aim at the target container's lower interior (its last-child slot).
	rel := render.Point{X: ib.X + ib.W/2, Y: ib.Y + ib.H - 12}
	dc.OnMouseMove(s.canvas, rel, now)
	dc.OnMouseUp(rel, now)
}

// buildDndMoveContainerIntoContainer stages a Vertical root with a populated
// container A (the "Settings" box) and a sibling container B below it holding a
// Button. It drags B up into A and renders the result: B must nest inside A as
// its last child.
func buildDndMoveContainerIntoContainer() core.Widget {
	reg := catalog.New()
	doc := models.New() // root Vertical
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "A",
		Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
	})
	doc.AddChild("A", models.NodeJSON{Type: "TextInput", ID: "a_field1"})
	doc.AddChild("A", models.NodeJSON{Type: "TextInput", ID: "a_field2"})
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "B",
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
	})
	doc.AddChild("B", models.NodeJSON{Type: "Button", ID: "b_button"})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &moveCommitScene{
		BaseWidget: core.NewBaseWidget("dnd_move_scene"),
		canvas:     canvas,
		dragID:     "B",
		intoID:     "A",
	}
}

// ── Canvas-move PREVIEW (mid-drag, not committed) ─────────────────────────
//
// Unlike moveCommitScene (which releases and renders the after-commit state),
// this renders the DURING-move state: press an existing node, cross the drag
// threshold (activateMoveDrag builds the inline ghost from the moved widget
// itself), hover over a drop slot, and render WITHOUT releasing. The shot must
// show the moved widget rendered at the drop location (dashed drop-indicator
// border + tint), and NO selection ring lingering at the node's stale source.

type movePreviewScene struct {
	*core.BaseWidget
	canvas *widgets.Canvas
	dragID string // node to move
	overID string // container to hover the drop into
	ran    bool
}

func (s *movePreviewScene) Measure(c render.Constraints) render.Size {
	return render.Size{W: c.MaxW, H: c.MaxH}
}

func (s *movePreviewScene) Layout(r render.Rect) {
	s.SetBounds(r)
	s.canvas.Layout(r)
}

func (s *movePreviewScene) Draw(screen canvas.Surface) {
	if !s.ran {
		s.ran = true
		s.runHover()
		s.canvas.Layout(s.Bounds()) // re-layout the tree the inline ghost reflowed
	}
	s.canvas.Draw(screen)
}

// runHover drives the canvas into the mid-move state (via DriveMovePreview,
// the same activateMoveDrag + moveDragOver the live gesture reaches) with the
// cursor over the target pane's lower interior — the target sits ABOVE the
// source, so removing the label doesn't shift it. It then selects the moved
// node so the shot also exercises the ring suppression: a move-active selection
// must NOT paint the stale source ring.
func (s *movePreviewScene) runHover() {
	over := s.canvas.FindCanvasNode(s.overID)
	if s.canvas.FindCanvasNode(s.dragID) == nil || over == nil {
		return
	}
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)
	ob := over.Bounds()
	cursor := render.Point{X: ob.X + ob.W/2, Y: ob.Y + ob.H - 14}
	s.canvas.DriveMovePreview(s.dragID, cursor)
	s.canvas.SelectNode(s.dragID)
}

// buildDndMoveLabelPreview mirrors the user-reported case: a full-width Label
// sits atop a Vertical pane with two fields below it. The Label is move-dragged
// and hovered over the pane's lower interior. Expect: the Label itself rendered
// at the drop slot (framed by the dashed drop-indicator border), and no stale
// selection ring at the Label's original top position.
func buildDndMoveLabelPreview() core.Widget {
	reg := catalog.New()
	doc := models.New() // root Vertical
	// paneA is the drop TARGET and sits on top, so removing the label from the
	// source below doesn't shift it. paneB below holds the label to move.
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "paneA",
		Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
	})
	doc.AddChild("paneA", models.NodeJSON{Type: "TextInput", ID: "f1", Props: map[string]interface{}{"label": "Available fields"}})
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "paneB",
		Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
	})
	doc.AddChild("paneB", models.NodeJSON{
		Type: "Label", ID: "note",
		Props: map[string]interface{}{"text": "Used fields move into the Columns table on the right.", "wrap": true},
	})
	doc.AddChild("paneB", models.NodeJSON{Type: "TextInput", ID: "f2", Props: map[string]interface{}{"label": "Columns"}})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &movePreviewScene{
		BaseWidget: core.NewBaseWidget("dnd_move_preview"),
		canvas:     canvas,
		dragID:     "note",
		overID:     "paneA",
	}
}

// buildDndCursorGhostOverEmptyCanvas demonstrates the cursor-following
// ghost: the rendered widget trails under the user's hand whenever
// the cursor is NOT over a container that would paint its own inline
// preview. The DragController suppresses the cursor ghost when the
// canvas publishes PreviewPainted=true on OnDragOver; here the cursor
// sits outside the canvas's bounds entirely so PreviewPainted stays
// false and the cursor ghost is the only affordance.
//
// The scene wraps the canvas in a fixed-size cell that leaves dead
// space around it, then parks the cursor in that dead space so the
// canvas's target detection never finds an AcceptsChildren node.
func buildDndCursorGhostOverEmptyCanvas() core.Widget {
	const W, H = 540, 280
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "TextInput", ID: "a_TextInput"})
	doc.AddChild("root", models.NodeJSON{Type: "TextInput", ID: "b_TextInput"})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	// Cursor at (380, 240) — to the right of and below the canvas's
	// laid-out bounds (the canvas centers at 380x140 inside the
	// dragScene; see the canvasInset block below). Lands in the
	// scene's surface fill, not on any drop target.
	scene := &dragScene{
		BaseWidget:  core.NewBaseWidget("dnd_scene"),
		canvas:      canvas,
		cursor:      render.Point{X: 380, Y: 240},
		payloadType: "NotificationList",
		ghostImg:    renderShotGhost(reg, "NotificationList"),
		canvasInset: theme.Active().Tokens.Space(15), // shrink the canvas inside the scene so the cursor can land outside it
	}
	return scene
}
