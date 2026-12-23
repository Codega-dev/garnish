---
title: Drag and drop
weight: 10
description: Designer canvas drag-and-drop — drop regions, the on-drag affordance, and its requirements
---

# Drag and drop

How the garnish **designer canvas** handles dragging a widget from the palette
(or moving an existing node) onto the layout: which region of the surface a drop
resolves to, and what the user sees while a drag is in flight.

This page is the entry point. The behavior is split into two companion pages:

- **[Drop-region behavior](drop-regions.md)** — the region spec. For every layout
  (vertical, horizontal, wrap, grid, nested, stretched, empty, and the managed
  `Splitter` / tab-host cases) it maps which part of the surface produces which
  `(container, slot)` placement, illustrated with heatmaps of the real decision
  function.
- **[Visual verification](verification.md)** — the screenshot evidence. Each scene
  pairs a rendered shot with the state it demonstrates, so the on-drag affordance
  can be audited by eye.

## The affordance in one line

While a drag is in flight the surface shows **exactly one** cue: the ghost of what
you're dragging, plus a single inline placeholder where it would land — the real
widget inserted at the computed drop index, tinted and framed by one dashed
`DropIndicator` border, with existing siblings physically shifting to make room.

![The drop placeholder — one dashed landing cue, no per-container frames](index.assets/garnish-dnd-alert-between-inputs.png)

There is **no** dashed frame drawn around every droppable container and **no** ring
around the host: those were tried and removed because they littered a nested page
with dotted lines that drowned out the one cue that matters. The drop *frames* that
let the hit-test reach every nesting level (`applyDragFrames` padding inflation)
remain — they're functional but unpainted.

## How the figures are generated

- Region heatmaps ([drop-regions.md](drop-regions.md)) come from
  [`cmd/dnd-region-shots`](../../../../cmd/dnd-region-shots/main.go).
- Verification shots ([verification.md](verification.md)) come from the `dnd_shots`
  scenes in [`cmd/widget-shots`](../../../../cmd/widget-shots/main.go)
  (run with `go run -tags shots ./cmd/widget-shots …` — shot fixtures build
  only under the `shots` tag).

Both write their PNGs into `docs/kb/designer/drag-and-drop/index.assets/` here, so the wiki copy is the single
source of truth — regenerate after any change to the drop logic and re-run
`kbupload` to push.

## Gates

- `dnd-contract` (conformance, Blocking): a type declaring any of the five
  `DropTarget` methods must declare all five and carry the compile-time proof
  (`var _ dnd.DropTarget = (*T)(nil)`; `StartDrag` ⇒ `DragSource`,
  `OnDragHover` ⇒ `DragHoverObserver`). See
  [`dnd.md`](../../conformance/dnd.md).
- `dnd-dead-target` (conformance, Advisory): every accepted MIME must be
  produced somewhere (a `Payload{Type: …}`, a `NewDraggable` call, or a
  shared const) — a drop target nothing can drop onto is flagged.
- `TestCanvasDnDMatrix` (widgets): every child-accepting catalog type in
  every stageable state (`default`, `nested`, `scrolled`, `inactive`,
  `collapsed`) × every payload (`Button`, `Container`, `Stepper`, `Alert`) ×
  palette and canvas-move gestures, asserting the five drop promises; no
  skips (`TestDndMatrixBacklogStale` keeps the backlog honest).
- The visibility rule (`Canvas.hittableForDrop`): `resolveDrop`, the hover
  publisher and `applyDragFrames` share one helper, pinned by
  `canvas_visibility_test.go` and the matrix regression cases.
- glimmer side: `../glimmer/tests/dnd_widgets_test.go` drives a real gesture
  through `testutil.RunGesture` for every `DragSource`/`DropTarget` widget
  (cue visible every frame, exactly one `OnDrop`); both drag engines share
  the 8 px Chebyshev threshold via `dnd.PastThreshold`.

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/designer/drag-and-drop"}
filter: {"component": {"_in": ["garnish", "garnish/designer", "garnish/designer/drag-and-drop"]}}
```
