# Designer drag-and-drop — visual verification

Each section pairs a PNG in `docs/kb/designer/drag-and-drop/index.assets/` with the state the scene claims to
demonstrate. Skim every section and flag any whose **Expect** does not
match the rendered image. Scenes are produced by `cmd/widget-shots`
(`dnd_shots.go` — run with `go run -tags shots ./cmd/widget-shots …`; shot
fixtures build only under the `shots` tag); each `dragScene` wrapper builds a populated `Canvas`,
fires a single `OnDragEnter` + `OnDragOver` with a fake `DragEvent`, then
paints the canvas. **No cursor-following ghost is drawn** — palette
drops set `Payload.SuppressCursorGhost` so the drop target's preview is
the single affordance.

The drop affordance is a single transient placeholder: the Canvas
constructs a fresh instance of the dragged widget type via
`sourcetrip.Construct` and inserts it into the live layout at the
computed drop index. Existing siblings physically shift to make room.
The inline placeholder draws the actual widget, then overlays a faint
`Tokens.DropIndicator` tint and a **dashed** `Tokens.DropIndicator`
border (`drawDropHighlight`) — so it reads as "this is the widget I'm
adding, not yet committed," sitting exactly where it will land. There
is **no ring around the host container**: a container-wide box only
added a second highlight in the wrong spot. The dashed border also
distinguishes the placeholder from the solid Primary selection ring,
so the two never read as the same thing.

When the cursor is over empty canvas with no live container to host the
placeholder, the Canvas falls back to `drawDropGhost` — a translucent
fill plus the same dashed border at the computed slot — so a drop still
shows where it will land.

`Spacer` widgets render nothing at runtime; the canvas sets
`InDesigner=true` on both materialized Spacers (via
`installDesignerHooks`) and on inline preview Spacers (via
`applyPreviewDesignerHooks`), so the dashed-border placeholder with
directional arrows shows up in both roles. When a Spacer is the inline
preview, `dragGhostWidget.Draw` skips the placeholder's dashed border
(consulted via `previewPaintsOwnBorder`) so the Spacer's own dashed
border isn't painted over at the edges.

Each scene's wrapper installs a `VerticalLayout(0)` on the `Canvas`
itself so the root container fills the scene region — without it, the
canvas's default top-left stacking would shrink the root container to
its packed content width and the cursor coords would depend on the doc
contents rather than the scene dimensions.

> **Grid layouts are covered** in the [Grid layout](#grid-layout) section
> below. A Grid container materialized from a saved document renders its
> children (`GridLayout.activeRows` falls back to the container's
> `Children()`), and `computeDropIndex` has a 2D Grid branch
> (`gridDropIndex`) so a drop follows the cell under the cursor — column by
> X, row by Y — instead of collapsing onto one axis.

## Vertical layout

### garnish-dnd-alert-between-inputs

![garnish-dnd-alert-between-inputs](index.assets/garnish-dnd-alert-between-inputs.png)

**Config:** Root Container (Vertical) with two `TextInput` children.
Palette-drag carries an `Alert` payload; cursor at (270, 70) — inside
the second input's top-fuzz zone. `computeDropIndex` returns 1.

**Expect:** The dashed placeholder marks the drop slot (no container ring). Top to bottom:
first `TextInput`, the Alert preview (the actual Success Alert with
its checkmark icon, full-width, tinted by the `Tokens.DropIndicator`
overlay and framed by the dashed transient placeholder border), second `TextInput`. The
two inputs are visibly split around the in-place Alert preview. The
Alert spans the full row width (the `SetStretch(1,0)` default in
`display.NewAlert`).

### garnish-dnd-alert-after-inputs

![garnish-dnd-alert-after-inputs](index.assets/garnish-dnd-alert-after-inputs.png)

**Config:** Same backdrop. Cursor at (270, 170) — past both inputs in
the container's trailing whitespace. `computeDropIndex` returns 2
(append).

**Expect:** The dashed placeholder marks the drop slot (no container ring). Top to bottom:
first `TextInput`, second `TextInput`, then the Alert preview (with
checkmark, tinted, dashed-framed) — the Alert sits beneath both inputs, the
inputs unchanged at the top of the container.

### garnish-dnd-button-empty

![garnish-dnd-button-empty](index.assets/garnish-dnd-button-empty.png)

**Config:** Root Container (Vertical) with no children. Palette-drag
carries a `Button` payload; cursor at (270, 90). The empty-parent
path returns idx 0.

**Expect:** The dashed placeholder marks the drop slot (no container ring). Inside, a
single full-width `Button` preview (filled-tonal variant with the
label "Button"), tinted with the drop-indicator overlay and framed by
the dashed border. The Button fills the row width — the Container's
`AlignStretch` cross-align stretches the Button horizontally even
though the Button's own `StretchH` is 0.

## Horizontal layout

### garnish-dnd-horizontal-number-between-buttons

![garnish-dnd-horizontal-number-between-buttons](index.assets/garnish-dnd-horizontal-number-between-buttons.png)

**Config:** Root Container (`layout=Horizontal`) holding two `Button`
children. Palette-drag carries a `NumberInput` payload; cursor at
(105, 60) — inside the second Button's left-fuzz zone. X-axis
`computeDropIndex` returns 1.

**Expect:** The dashed placeholder marks the drop slot (no container ring). Left to
right: first `Button` (filled-tonal "Button"), the NumberInput preview
(with the `0` value and up/down arrows, tinted, dashed-framed), second
`Button`. The two Buttons split around the NumberInput in the middle
of the row.

### garnish-dnd-horizontal-card-after-row

![garnish-dnd-horizontal-card-after-row](index.assets/garnish-dnd-horizontal-card-after-row.png)

**Config:** Root Container (`layout=Horizontal`) holding `[Button,
NumberInput, TextInput]`. Palette-drag carries a `Card` payload;
cursor at (360, 60) — past the trailing edge of the TextInput in the
container's trailing whitespace. `computeDropIndex` returns 3.

**Expect:** The dashed placeholder marks the drop slot (no container ring). Left to
right: Button, NumberInput (value field and chevrons centered
vertically in the stretched cell — `NumberInput.layoutAdornment` now
centers its embedded TextInput when the parent hands it more height
than the field needs), TextInput (outlined input), Card preview
(empty rounded panel, tinted, dashed-framed). Card sits at the right end
of the row.

## Reactive (wrap) layout

### garnish-dnd-wrap-textinput-between

![garnish-dnd-wrap-textinput-between](index.assets/garnish-dnd-wrap-textinput-between.png)

**Config:** Root Container (`layout=Reactive`, wrap) holding
`[NumberInput, Button]`. Palette-drag carries a `TextInput` payload;
cursor at (230, 60) — inside the Button's left-fuzz zone. X-axis
`computeDropIndex` returns 1.

**Expect:** The dashed placeholder marks the drop slot (no container ring). The
NumberInput and Button stay on row 1; the TextInput preview is
inserted between them (or wraps to the next row when the row width
won't accommodate it).

### garnish-dnd-wrap-button-wrap

![garnish-dnd-wrap-button-wrap](index.assets/garnish-dnd-wrap-button-wrap.png)

**Config:** Root Container (`layout=Reactive`) holding `[Button,
TextInput]` in a deliberately narrow scene. Palette-drag carries a
`Button` payload; cursor at (220, 60) — inside the TextInput's
left-fuzz zone. `computeDropIndex` returns 1.

**Expect:** The dashed placeholder marks the drop slot (no container ring). Row 1: the
existing filled-tonal Button next to the Button preview (lighter,
tinted, dashed-framed). Row 2: the existing TextInput, pushed onto its own
row because Button + Button preview already consume row 1's width.
Demonstrates that Reactive's wrap layout reflows during the drag
preview.

### garnish-dnd-wrap-many-wrap

![garnish-dnd-wrap-many-wrap](index.assets/garnish-dnd-wrap-many-wrap.png)

**Config:** Root Container (`layout=Reactive`) holding eight existing
children of varied widths — `[Button, NumberInput, Button,
NumberInput, Button, Button, NumberInput, Button]`. Palette-drag
carries a `TextInput` payload; cursor at (320, 110), roughly the
middle row. `computeDropIndex` resolves to an X-axis index inside the
wrapped flow.

**Expect:** The dashed placeholder marks the drop slot (no container ring). The widgets
spread across three rows; the TextInput preview (wide outlined input,
tinted, dashed-framed by the dashed transient placeholder border) lands inside row 2 and
forces the trailing widgets onto a third row. Every NumberInput
renders centered vertically (no chevron-stranded-at-the-top
behaviour). This is the stress scene — it catches layouts that try to
pack everything onto one row or fail to reflow when the natural total
exceeds the container width.

## Grid layout

`layout.GridLayout` fills cells **row-major** across a fixed `cols` count:
child 0 → (row 0, col 0), child 1 → (row 0, col 1), … wrapping to the next
row after every `cols` cells. A Grid container materialized from a saved
document renders its children because `GridLayout.activeRows` reads the
container's `Children()` when no cells were added through the gap-aware
`Add`/`AddAt` API (the designer always adds through `AddChild`).

**Column-aware drops.** `computeDropIndex` has a Grid branch
(`gridDropIndex`) that maps the cursor to a cell in two dimensions — the
**row** by Y, the **column** by X. A cell's left half targets its own slot
(insert before it); the right half falls through to the next cell, and a
cursor below a row falls through to the next row. A hover over the grid
stays in the grid (its cells are leaves) — to drop *beside* the grid you
aim at the grid's own drop frame or leave its bounds. The net effect: the
inline preview follows the cell under the cursor, the way Horizontal/Vertical
drops follow the cursor along their one axis.

### garnish-dnd-grid-into-empty

![garnish-dnd-grid-into-empty](index.assets/garnish-dnd-grid-into-empty.png)

**Config:** Empty 3-column Grid root. Palette-drag carries a `Button`;
cursor at (110, 70). The empty-parent path returns idx 0.

**Expect:** The `Button` preview (filled-tonal, tinted, dashed-framed) fills
the first cell — row 0, col 0. Confirms a Grid materialized from a doc both
renders and accepts a drop.

### garnish-dnd-grid-row-start

![garnish-dnd-grid-row-start](index.assets/garnish-dnd-grid-row-start.png)

**Config:** 3-column Grid holding `[Button, NumberInput, TextInput]` — one
row. Palette-drag carries an `Alert`; cursor at (110, 24), above the row's
cells, so `gridDropIndex` returns 0 (the row start).

**Expect:** The `Alert` preview takes cell 0; the three existing cells each
shift one slot right, so `TextInput` wraps onto row 1. (The `Alert`'s
`StretchH=1` widens column 0 — that's why the preview and the wrapped
`TextInput` share a tall left column.)

### garnish-dnd-grid-append

![garnish-dnd-grid-append](index.assets/garnish-dnd-grid-append.png)

**Config:** Same grid. Cursor at (110, 120) — below row 0, past every cell's
Y band. `gridDropIndex` returns 3 (append).

**Expect:** The `Alert` preview opens a new cell at row 1, col 0; the row-0
cells are untouched. A drop below the last row appends at the next row-major
cell.

### garnish-dnd-grid-second-row

![garnish-dnd-grid-second-row](index.assets/garnish-dnd-grid-second-row.png)

**Config:** 2-column Grid holding `[Button, NumberInput, TextInput, Card]` —
two full rows, so column 0 stacks `Button` over `TextInput`. Palette-drag
carries an `Alert`; cursor at (110, 96), in row 1 over column 0.
`gridDropIndex` returns 2.

**Expect:** The `Alert` preview lands at row 1, col 0 — **between** the two
cells stacked in column 0 (`Button` above; `TextInput` slides to col 1,
pushing `Card` to row 2). The cursor's Y picks the row, its X picks column 0.

### garnish-dnd-grid-into-column

![garnish-dnd-grid-into-column](index.assets/garnish-dnd-grid-into-column.png)

**Config:** 3-column Grid holding `[Button, NumberInput, TextInput]` — one
row. Palette-drag carries a `Button`; cursor at (160, 60) — squarely over the
**middle** cell (`NumberInput`, x∈[138,222], y∈[40,80]), *inside* the row,
not above it. `gridDropIndex` returns 1.

**Expect:** The `Button` preview lands in **column 1**, between the existing
`Button` and the `NumberInput` — the NumberInput slides to col 2 and
`TextInput` wraps to row 1. The drop follows the cursor's column instead of
collapsing to the row start. This is the case that used to be broken (the
column was ignored, so every row-0 hover resolved to cell 0); compare
[`garnish-dnd-horizontal-number-between-buttons`](#garnish-dnd-horizontal-number-between-buttons),
the same intent on a Horizontal row.

## Spacer scenes

### garnish-dnd-horizontal-drop-around-hspacer

![garnish-dnd-horizontal-drop-around-hspacer](index.assets/garnish-dnd-horizontal-drop-around-hspacer.png)

**Config:** Root Container (`layout=Horizontal`) holding `[Button,
HSpacer, Button]`. The HSpacer (`StretchH=1`) pushes the two Buttons
to opposite ends of the row at runtime. Palette-drag carries a
`NumberInput` payload; cursor at (350, 60) — inside the HSpacer's
left-fuzz zone. `computeDropIndex` returns 1.

**Expect:** The dashed placeholder marks the drop slot (no container ring). Left to right:
first Button, NumberInput preview (with `0` + arrows, tinted, dashed-framed),
HSpacer (dashed border with horizontal arrow `↔`, slightly tinted by
the drop-indicator overlay — wait, the spacer itself isn't tinted,
only the NumberInput preview is), second Button. The HSpacer still
consumes the remaining row width, so the rightmost Button stays at
the far right edge.

### garnish-dnd-vertical-spacer-as-preview

![garnish-dnd-vertical-spacer-as-preview](index.assets/garnish-dnd-vertical-spacer-as-preview.png)

**Config:** Root Container (Vertical) holding two `TextInput`
children. Palette-drag carries a `VSpacer` payload; cursor at
(270, 115). `computeDropIndex` resolves to an idx based on the
cursor's Y relative to the existing inputs.

**Expect:** Two `TextInput` rows at top. The VSpacer preview fills
the remaining vertical space below them — rendered as a clear
dashed-border placeholder with a vertical arrow (`↕`), tinted by the
`Tokens.DropIndicator` overlay. The dashed border uses the
`Tokens.Outline` color (not the fainter `OutlineVariant`) so the
placeholder reads clearly against the canvas background.
**No dashed placeholder border** at the Spacer's edges — `dragGhost.Draw`
detects the Spacer preview via `previewPaintsOwnBorder` and skips
the placeholder border so the Spacer's own dashed pattern at the edges isn't overwritten. The
hint-mirroring chain (`newDragGhostWithPreview` copies
`preview.Base().Hints`) lets the VSpacer claim its `StretchV=1` and
actually grow to fill the leftover height.

## Nested containers — reaching every level by frame

A populated container is reached the same way at every depth: **for the
duration of a drag, every droppable container inflates its padding to at
least 16 px** (`dragFramePad`, applied by `applyDragFrames` on drag start,
reverted on drop/cancel — it never touches the document). That insets each
child and exposes a **frame** around it that belongs to the parent, so each
nesting level owns a hittable band and the plain geometric hit-test in
`resolveDrop` resolves which level the drop lands in:

- **Interior** (the centre) — the drop lands *inside* the container as
  a sibling of its existing children. This is "add another widget to
  this layout."
- **Frame** (the inflated padding band at each end) — the drop lands in
  the *parent* as a sibling of the whole container. This is "drop
  above/below (or beside) this whole row, not into it."

The frame is at least 16 px wide so it is reliably reachable with the
mouse. An **empty** container's interior takes the drop as child 0; its
parent's frame around it still takes a sibling drop beside it.

The placeholder position is the zone indicator: it sits *inside the
container* for an interior drop and *as a sibling in the parent* for a
frame drop. See `resolveDrop` in `widgets/canvas.go` and the region spec
in [drop-regions.md](drop-regions.md). The same frames serve canvas-move
drags (`moveDragOver`), not just palette drops.

## Only visible content takes a drop

`resolveDrop`, the hover publisher in `OnMouseMove`, and `applyDragFrames`
all consult one helper — `Canvas.hittableForDrop` in
`widgets/canvas_visibility.go`. A node is hittable for a drop iff it is
reachable from the canvas root through `Children()` (not `AllChildren()`),
every widget on that chain `IsVisible()`, and the cursor lies inside the
intersection of the node's bounds with every scrolling ancestor's
viewport. An inactive TabView page, an inactive StackedWidget page, a
collapsed Accordion body, a Stepper step not shown, and a row scrolled out
of an `OverflowAuto` container are all the same case: hidden content the
hit-test skips, so a drop aimed at it lands in the visible container under
the cursor instead. (The designer force-reveals closed Drawers and
`Open=false` widgets so they stay selectable on the surface — those stay
hittable.) The drop-matrix suite (`TestCanvasDnDMatrix`) pins this for
every child-accepting catalog type: the three regression scenes below are
its named cases.

### garnish-dnd-alert-above-nested-row

![garnish-dnd-alert-above-nested-row](index.assets/garnish-dnd-alert-above-nested-row.png)

**Config:** Vertical root container holding one Horizontal sub-
container (the "form row") with three `TextInput` children (Group ID,
From ticket ID, To ticket ID). Palette-drag carries an `Alert`
payload; cursor at (360, 38) — inside the Horizontal row's bounds but
within the root's inflated top frame band.

**Expect:** The placeholder lands as a sibling in the OUTER (Vertical) root
container. The Alert preview (full-width, with success checkmark)
sits at the top as a sibling of the row; the row of three TextInputs
sits below it, unchanged. The Alert is NOT nested inside the row —
the frame caught the cursor's intent of "above this whole row."

### garnish-dnd-alert-into-nested-row

![garnish-dnd-alert-into-nested-row](index.assets/garnish-dnd-alert-into-nested-row.png)

**Config:** Same nested doc as `alert-above-nested-row`. Cursor at
(200, 60) — vertically centered on the row, well outside any
edge-escape band.

**Expect:** The placeholder lands inside the INNER (Horizontal) row. The
Alert preview is inserted INSIDE the row, between the existing
TextInputs (computeDropIndex resolves an X-axis position), so the row
visibly widens to fit it. Documents that the frame correctly does
NOT fire for "drop inside the row" intent.

### garnish-dnd-alert-above-fileexplorer

![garnish-dnd-alert-above-fileexplorer](index.assets/garnish-dnd-alert-above-fileexplorer.png)

**Config:** A Vertical canvas root holding a single `FileExplorer`
widget — the page the user opens when authoring
`file_browser.glimmer.go`. Cursor at `(270, 4)` — well above the
FileExplorer's top edge, deep inside the canvas root's whitespace
band.

**Expect:** The placeholder lands in the CANVAS ROOT (not the
FileExplorer). The Alert preview is inserted at index 0 of the root,
ABOVE the FileExplorer. Because `Alert.StretchH > 0` and there's no
other sibling competing for horizontal space at that row, the preview
spans the **full canvas width** — a partial-width Alert here means
the inline preview wrapper isn't mirroring the widget's stretch
hints, or the root's layout isn't distributing leftover width to the
new child.

Tracks a user-reported regression where dragging into the empty space
above the only root-level widget captures the drop INTO that widget
(nesting the placeholder inside the FileExplorer instead of above it).
The cursor here is outside the widget's bounds entirely, so the
dispatcher's reverse-order `AcceptsChildren` walk lands on the root —
there is no band to negotiate. If the rendered
shot shows the placeholder nested inside the FileExplorer, the
regression is back.

### garnish-dnd-alert-above-splitter-page

![garnish-dnd-alert-above-splitter-page](index.assets/garnish-dnd-alert-above-splitter-page.png)

**Config:** Mirrors the `pages/files.glimmer.go` shape: a Vertical
root holds a `Splitter`; the splitter's right slot is a Vertical
Container with a header label + a TabView. Cursor at `(360, 14)` —
inside the right slot's top edge band (a few pixels below the page
top).

**Expect:** The frame model walks PAST the Splitter (which can only hold
two children — left/right) and lands at the CANVAS ROOT, inserting
the Alert preview at index 0 above the splitter. The Alert preview
spans the full canvas width because `Alert.StretchH > 0` and the
root has uncontested horizontal space.

A previous bug stopped the resolution at the splitter itself, which
inserted a third sibling into a fixed-arity container — the preview
rendered in nonsense bounds: a narrow strip / icon-sized fragment /
piled on top of the right-slot's label. The fix is in
`isDropTarget`: a full Splitter (both panes filled) is not a direct
drop target, so the drop falls through to a pane or an ancestor and
the splitter never gains a forbidden third child. Any future fixed-arity
container types need the same treatment there.

A second, sibling bug surfaced once the preview started landing in
the right place: the actual drop committed the new widget to the
END of the root's children instead of the requested index 0.
Cause: `instantiate`'s `default` branch called `pw.AddChild(cn)` on
the live parent. For a project-widget page root (materialised as a
plain `*core.BaseWidget` shell), `BaseWidget.AddChild` always
appends and ignores the index that the doc-level `InsertChild`
honoured. Fixed by adding a `*core.BaseWidget` case that calls
`InsertChild(cn, index)` so the live tree stays in sync with the
doc. If a drop here ever ends up at the bottom of the canvas, that
case got skipped.

A third bug surfaced when actual drops started landing right but
the inline preview kept rendering as a narrow icon-sized dashed
box: project-widget roots register with `AcceptsChildren: false`
(by design — they're opaque atoms when placed inside ANOTHER page).
For a page whose own root is a project widget (every page in
`pages/*.glimmer.go`), the `OnDragOver` hit-test loop skipped the
root, target ended up `""`, `insertGhostAt("")` silently no-op'd,
and the canvas fell back to the natural-size `computeDropGhost`
dashed rect. `OnDrop` already defaulted parentID to the canvas
root, which is why the actual drop landed correctly — only the
preview was wrong. Fixed in `OnDragOver` by falling back to the
canvas root NodeID whenever the hit-test loop finds nothing, so
the inline preview path runs against the same parent as the
real drop and the dragGhost picks up the root's layout (full
width via the page's `VerticalLayout` + `AlignStretch`). If the
preview ever renders narrow again, this fallback got reverted.

![garnish-dnd-horizontal-hspacer-as-preview](index.assets/garnish-dnd-horizontal-hspacer-as-preview.png)

**Config:** Root Container (`layout=Horizontal`) holding two `Button`
children. Palette-drag carries an `HSpacer` payload; cursor at
(105, 60) — inside the second Button's left-fuzz zone.
`computeDropIndex` returns 1.

**Expect:** Left to right: first Button, the HSpacer preview
(dashed border with horizontal arrow `↔` in `Tokens.Outline`, tinted
by the drop-indicator overlay, claiming the remaining row width
because the wrapper mirrored the Spacer's `StretchH=1`), second
Button at the far right edge. Again no placeholder border at the Spacer's
edges. Demonstrates the HSpacer's "push siblings apart" intent before
it's actually dropped.

## Canvas-move commit (drag an existing node, not a palette drop)

Every scene above primes a single `OnDragOver` and renders the *preview*.
This section is different: it drives a **full canvas-move drag** through a
real `dnd.DragController` — press an existing node, drag it into another
container, release — and renders the **after-commit** state. It is the half
the preview scenes cannot exercise: that the drop actually *lands*.

A node-move makes the Canvas capture the mouse (`dispatch.CaptureMouse`). The
inline drop preview reflows the live layout while the drag is in flight — the
source container collapses as the node is pulled out of it, the destination
grows to hold the ghost — which can drift the controller's hit-test off the
canvas for a frame. Before the fix that drift flipped the drop target to nil,
firing a spurious `OnDragLeave` that cancelled the move and snapped the node
back ("the ghost shows but it never drops in"). `DragController.resolveTarget`
now honours mouse capture: a widget that captured the mouse for the drag stays
the drop target regardless of the live hit-test, so the release still lands an
`OnDrop`. See the regression test
`dnd.TestDragController_CapturedTargetSurvivesHitTestDrift`.

### garnish-dnd-move-container-into-container

![garnish-dnd-move-container-into-container](index.assets/garnish-dnd-move-container-into-container.png)

**Config:** Vertical root holding a populated container **A** (two
`TextInput` fields — the "Settings" box from the bug report) and, below it,
a sibling container **B** (`layout=Horizontal`) holding a `Button`. The scene
presses B, drags it up into A, and releases in A's lower interior.

**Expect:** B is nested **inside** A as its last child — the rendered shot
shows the two text fields, then the bordered B container (with its `Button`)
sitting inside A's outline. The root no longer holds B as a separate sibling.
If B still renders as its own box *below* A, the move was cancelled mid-drag
(the hit-test-drift regression) and the capture fix has regressed.
