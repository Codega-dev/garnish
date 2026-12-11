# Designer drag-and-drop — drop-region behavior (design / requirements)

**Status:** describes the implemented frame model. This document maps, for the
designer canvas, **which region of the surface produces which drop placement**.
Every figure is a *heatmap of the real decision function* — not a hand-drawn
mock — so it shows what the code actually does, against the actual rendered
widgets, mid-drag (with the drop frames inflated).

The companion [`dnd-verification.md`](verification.md) is the screenshot
evidence file for individual committed states. This file is the exhaustive
region spec.

---

## 1. How the figures are made

Each figure builds a populated `Canvas`, lays it out, **enters a drag** (so the
drop frames inflate — see §2), renders the real widgets, then samples
[`Canvas.ProbeDrop`](../../../../widgets/canvas_dropprobe.go) on a 4 px grid across the
whole surface and paints a **translucent color per resolved drop action** on
top. `ProbeDrop` is the read-only twin of the live drop path — both share
`resolveDrop` / `computeDropIndex`, and `TestProbeDrop_MatchesOnDragOver` pins
them in lockstep — so the heatmap is the production behavior, not a
re-description.

Reading a figure:

- **Color = a distinct action.** Two areas share a color iff they resolve to
  the exact same `(parent container, slot index)`. The right-hand **legend**
  spells each color out in words ("into `<container>`, slot N/M").
- **The number** printed in a region is its **slot index** within the parent.
- The widgets show through the translucent fill so you can see which region
  sits on which widget. The dark outlines are each widget's bounds.

Regenerate after any change to the drop logic:

```sh
cd garnish && go run ./cmd/dnd-region-shots   # writes docs/dnd-regions/*.png
```

---

## 2. The model in one paragraph

A drop resolves in two passes, with **no edge escape** — every level is reached
by a real region of its own. **For the duration of a drag, every droppable
container inflates its padding to at least 16 px** (`dragFramePad`, applied by
`applyDragFrames` on drag start, reverted on drop/cancel — it never touches the
document). That insets each child and exposes a **frame** around it that belongs
to the parent. **Pass 1 — which container:** the innermost droppable container
whose bounds contain the cursor; because of the frames, each nesting level owns
a hittable band, so the plain geometric hit-test resolves which level the drop
lands in. **Pass 2 — which slot:** scan that container's children on its layout
axis (Grid maps in 2D), splitting at each child's **midpoint** — leading half
before, trailing half after.

**The open document's root always gets a frame**, whatever its type. A page's
receiver type is registered twice over: once as the document root, and once by
`projectwidgets.RegisterAll` as an embeddable project widget — where it is an
opaque atom (`AcceptsChildren=false`). `RegisterRootType` keeps whichever entry
landed first, so a real page inherited the atom's answer, `isDropTarget` said
no, and `applyDragFrames` skipped it. A page whose children covered it edge to
edge then had **no region meaning "drop at page level"** — the only landing spot
was the canvas gutter outside the page. `isDropTarget` now answers for the root
directly: `materializeNode` builds it as a child-hosting shell regardless of its
type, so it hosts children by construction.

A **managed container** holds fixed slots rather than free siblings. A tab host
(`TabView` / `SidebarTabs`, whose children are pages) is *not* a direct drop
target at all: drops fall through it to a page or an ancestor, which keeps it
from spawning a stray tab. A `Stepper` is the same shape and answers the same
way — a drop inside it lands in the `Container` of the **step being shown**, and
nowhere else. It used to take drops directly and insert a step at whichever rail
slot the cursor picked; a rail slot is a couple of dozen pixels wide and names a
step that is not the one on screen, so the two end slots were reachable and the
middle ones were not. Its rail band therefore falls through to the parent, and
steps are added, removed and renamed from the inspector's header gear — the same
single entry point the other collection widgets use. A `RadioButton` is managed
too: a drop lands in the option `Container` of the card under the cursor, and a
Ring / Segmented radio hosts nothing at all (it answers `core.ChildAcceptor`).
A `Splitter` is a drop target only while a pane is
still empty — its two panes are slots you aim at like any other container's
children (§3.5) — and drops out as a target once both are filled, so it can
never gain a forbidden third child.

Single resolution in [`widgets/canvas.go`](../../../../widgets/canvas.go): `resolveDrop`
(+ `isDropTarget`, `applyDragFrames`, `hittableForDrop`); `dragFramePad = 16`, move drag threshold
`> 8` px (the shared `dnd.PastThreshold` 8 px Chebyshev rule).

---

## 3. Scenario catalog

### 3.1 Flat layouts, populated

#### Vertical
![vertical](index.assets/01-vertical-three-inputs.png)

Three inputs stacked at the top; the rest of the container is empty. With the
midpoint rule the slot boundaries now **bisect each input** (slot 0/1 splits at
A's midpoint, etc.), so "insert between A and B" is the bottom half of A / top
half of B — a balanced target at any widget size. **Slot 3 (append) still
swallows the entire lower half** of the container; that's the live question in
§5 Q2, visualized below.

#### Horizontal
![horizontal](index.assets/02-horizontal-three-buttons.png)

Same story rotated: the boundary bisects each button, and append (slot 3) takes
all the trailing whitespace.

#### Wrap
![wrap](index.assets/03-wrap-many.png)

Wrap flows children across rows; the slot scan still runs along X within the
flow, so each row reads like the Horizontal case and append claims the trailing
space of the last row.

#### Grid
![grid](index.assets/04-grid-3col.png)

Grid is the only 2D case: the **row is chosen by Y, the column by X**
(`gridDropIndex`). Each cell splits left-half = before it, right-half = next.
A hover anywhere over the grid stays in it (its cells are leaves); to drop
beside the grid you aim at the grid's own frame or leave its bounds. (Confirm
the cell math: cell 0–2 on row 0, 3–5 on row 1, with the empty 6th cell
resolving to append.)

#### None (free layout)
![none](index.assets/05-none-free.png)

A container with no layout engine. The slot scan falls back to the vertical
path, so drops resolve by Y like a Vertical container.

### 3.2 Stretch hints

> *What happens when a child has stretch set?* A stretched container fills its
> parent. Because the parent inflates a drop frame around it during the drag,
> you can still drop a sibling beside it (in the frame) — the stretch doesn't
> swallow the sibling target.

#### Stretched middle container (Vertical, `stretchV=1`)
![stretch-v](index.assets/06-vertical-stretch-middle.png)

The empty middle container grows to fill the column. Its **frame** (the root's
padding above/below it, `1*`-style bands) is reachable, so a sibling lands
*between* the two buttons at the root level, while the centre is "drop *into*
the middle container."

#### Stretched spacer (Horizontal, `stretchH=1`)
![stretch-h](index.assets/07-horizontal-spacer-middle.png)

The horizontal analogue: the root's left/right frame around the stretched
container is reachable for a root-level sibling drop; the centre nests into the
spacer.

#### One tall fixed child
![tall](index.assets/08-vertical-one-tall-child.png)

With the midpoint rule a tall child splits cleanly in half: the top half inserts
before it, the bottom half after — no tiny sliver regardless of height.

### 3.3 Empty containers

#### Empty container among siblings
![empty-among](index.assets/09-empty-container-among-siblings.png)

The empty container's **interior (`0`) fills it** (drop as child 0); the frame
its parent inflates around it lets a sibling land beside it. Empty and populated
containers behave the same.

#### Empty root
![empty-root](index.assets/10-empty-root.png)

Nothing to escape to and nothing to scan: the entire surface resolves to "into
root, slot 0."

### 3.4 Nested containers

#### Row inside a column
![row-in-col](index.assets/11-row-in-column.png)

The inner Horizontal row sits in the Vertical root. Inside the row, slots follow
X (`0/1/2` before each input, `3` = after). The root's **frame above the row**
(`0`) drops a sibling above it in the column, and the root's frame below the row
(`1`) drops below — every region is a clean "into `<container>`", no escape.

#### Column inside a row
![col-in-row](index.assets/12-column-in-row.png)

The mirror image: the root's left/right frame around the inner column drops a
sibling beside it in the horizontal root; the column's interior scans by Y.

#### Three levels deep
![three-levels](index.assets/13-three-levels.png)

`inner (Horizontal) ⊂ mid (Vertical) ⊂ root (Vertical)`. Each container inflates
its own frame, so the three levels stack as **concentric, individually-hittable
bands**: the inner row's interior, `mid`'s frame around it, and `root`'s frame
around `mid` — reach any level in one drop by aiming at its frame. (This is the
case that drove the whole redesign — see the model history in §4/§5.)

#### Two sibling containers
![two-siblings](index.assets/14-two-sibling-containers.png)

Two populated containers stacked in the root. Each has its own interior (drop
inside that box) and the root's frames between/around them hold the root-level
slots, so "drop a new sibling between A and B at the root" is reachable.

#### Single container fills the root
![fills-root](index.assets/15-single-container-fills-root.png)

The `file_browser.glimmer.go` shape: one container fills the page. The root's
**top frame (`0`) and bottom frame (`1`) are reachable**, so you can drop a
sibling above/below it at the root — the regression case from
`dnd-verification.md`, now handled by the frame rather than a special rim. The
interior is dominated by append; inserting before the existing children is the
top frame of the inner container.

### 3.5 Special containers

#### Splitter

A `Splitter`'s two panes are **slots**, and the rule is the same as any other
container's: *the cursor's side of the boundary picks the slot.* The difference
is what the scan runs over. A flow container bisects its children; a splitter's
slots exist whether or not they hold a widget, so the scan runs over the **pane
rects** (`Splitter.PaneRects`) — on an empty or half-filled splitter the children
carry no bounds to bisect, yet both halves are there to aim at.

Which regions exist depends on how full it is:

| | |
|---|---|
| ![splitter-empty](index.assets/19-splitter-empty.png) | ![splitter-half](index.assets/20-splitter-half-filled.png) |
| **Empty** — one region. The document addresses panes positionally (`children[0]` is First), so a filled Second over an empty First isn't expressible: every aim resolves to slot 0, and the preview shows the widget landing in the leading pane rather than promising one the drop can't deliver. | **Half-filled** — two regions, one per pane. The leading half **inserts before** the sitting pane and pushes it across; the trailing half fills the open slot. Same insert-before semantics as a flow container's leading half. |

![splitter](index.assets/16-splitter.png)

**Full** — the splitter drops out as a target entirely (`isDropTarget` returns
false once both panes are filled), so a drop over a pane resolves into that pane
and a drop on the divider falls through to the splitter's parent. No region
resolves to "into split", so the divider can't insert a forbidden third child
(the old §4.1 bug — see the bug highlight there).

Two consequences worth stating, because they were bugs:

- **An under-filled splitter holds the empty pane's half open.** Auto sizing
  (`Ratio == 0`) derives the split from the *children's* preferred sizes, and
  with one child there is nothing to derive from — so it falls back to an even
  split instead of letting the lone pane swallow the area. Without that the
  second slot is zero-wide: invisible, and impossible to aim at.
- **A splitter can't be squeezed past two aimable panes.** It carries its own
  `Hints.Min` on the split axis — `2 x Space(MinPaneMult) + Space(HandleMult)`, 48dp a
  pane by default (the M3 minimum target size) — set in the **constructor**, not
  from `Measure`: a stretch child is sized from the space its parent hands out
  and never gets measured, so a Measure-time floor is invisible to the layout
  deciding how far to shrink it. Beside two greedy siblings the panes used to
  collapse to slivers, and a drag aimed at one missed and landed at page level.
  `CanvasNode.mirrorIntrinsicMin` carries a widget's floor onto the canvas
  wrapper the layouts actually arrange.

- **A splitter gets no drag frame.** `applyDragFrames` skips it, because
  `Splitter.Layout` arranges its panes straight from its own bounds and never
  insets by padding — a frame there would be invisible bookkeeping. Its slots
  are the panes; the level above it is reached through *that* parent's frame.

#### TabView
![tabview](index.assets/17-tabview.png)

A tab host's children are *pages*, not flow siblings, so it is **not a direct
drop target** (`isDropTarget` excludes it): a drop over the page body lands
**into the active page**, never spawning a tab (use the rail `+`). The heatmap
confirms: no region targets the TabView itself; the content area resolves to
`into page1`.

Cross-tab moves need no special region: dwelling ~400ms on an inactive
header opens that tab (a glimmer-level `DragHoverObserver` on the `TabView`
itself, so it works for palette drags via the `DragController` and for
canvas move-drags via the canvas's own fan-out in `moveDragOverAt`), and the
content area then resolves against the newly active page. Locked by
`TestCanvas_PaletteDragHoverOpensTabAndDropsIntoIt` and
`TestCanvas_MoveDragHoverOpensTabAndMovesIntoIt`.

#### Empty grid
![grid-empty](index.assets/18-grid-empty.png)

An empty grid resolves entirely to "into root, slot 0" — the first cell.

---

## 4. Design history — how the model got here

The current frame model replaced an earlier **edge-escape rim** scheme. The
heatmaps drove each step; the record:

- **Slot boundary → midpoint.** A fixed 12 px trailing "after" band didn't
  scale to small widgets; the boundary is now each child's midpoint
  (`computeDropIndex`, locked by `TestComputeDropIndex_Midpoint`).
- **Append claims trailing whitespace — accepted.** The category view made the
  footprint obvious; keeping append-claims-all was a deliberate call.

  | Vertical | Single container fills root |
  |---|---|
  | ![v-cat](index.assets/01-vertical-three-inputs-category.png) | ![fills-cat](index.assets/15-single-container-fills-root-category.png) |

  Orange = **append**, blue = **between**. Append owns the empty lower region.
- **Splitter divider third-child bug — fixed.** The old rim recursion let a
  drop on a splitter gutter resolve to "into split, slot 0/2" — a forbidden
  third child. The bug highlight (red = the buggy region) is now **all grey**
  under the frame model, because a `Splitter` is no longer a direct drop target.

  ![splitter-bug](index.assets/16-splitter-bug.png)

- **Reaching any depth — the redesign.** The rim escape was single-hop, so deep
  ancestors were unreachable in one drop and the rims stacked into thin,
  overlapping bands. The fix was the **frame model** (§2): inflate parent
  padding during a drag so each level owns a hittable frame, and drop the rim
  escape entirely. This subsumed the stretch-container and empty-container
  reachability cases too — every scenario in §3 is now escape-free.

---

## 5. Status & follow-ups

**Implemented** (this is the live model): drag-time padding frames
(`applyDragFrames`), the single `resolveDrop` hit-test, the one visibility
rule (`hittableForDrop` — reachable through `Children()`, visible, inside
every scrolling ancestor's viewport), tab hosts / Steppers / StackedWidgets
excluded as direct drop targets, collapsed Accordions excluded while closed,
the `Splitter`'s pane slots (§3.5), and the midpoint slot boundary. Tests: `TestCanvas_FrameDropBeside*`,
`TestCanvas_FrameDropNestedRow`, `TestProbeDrop_MatchesOnDragOver`,
`TestComputeDropIndex_Midpoint`, the splitter suite in
[`canvas_splitter_dnd_test.go`](../../../../widgets/canvas_splitter_dnd_test.go), and
the cross-widget matrix in
[`canvas_dnd_matrix_test.go`](../../../../widgets/canvas_dnd_matrix_test.go).

**The five promises every drop owes**, re-run by `TestCanvasDnDMatrix`
against every catalog type that accepts children, in every stageable state:

1. **A drag in flight always shows a cue** — the inline preview at the landing
   slot, or the preview parked at the slot rect when no container in the live
   tree will render it.
2. **The resolved target is hittable and the preview is under it** — reachable
   via `Children()`, non-empty bounds inside the viewport.
3. **A drop lands exactly where the preview showed** (`ProbeDrop` ==
   committed `(parent, index)`) in a node that is rendered afterwards — never
   an invisible host.
4. **The drag is transient** — an aborted drag (leave, Esc, release over
   nothing) leaves document, live tree, bounds and scroll offsets
   byte-identical, and every container's authored padding is restored.
5. **No silent gaps** — a type that fails to materialise, or a state that
   cannot be staged for it, is a failure with the reason, not a skip — or a
   shrink-only `dndMatrixBacklog` entry with a reason, kept honest by
   `TestDndMatrixBacklogStale`.

The matrix states are `default`, `nested` (host inside a managed host —
TabView page, Stepper step, RadioButton card, Accordion body, Dialog body),
`scrolled` (host wrapped in an `OverflowAuto` Container scrolled past one
child), `inactive` (hidden page), and `collapsed` (Accordion toggled closed,
StackedWidget / TabView after leaving a tab, Stepper on a non-first step).
Payloads are a leaf (`Button`), a container (`Container`), a seeded composite
(`Stepper`), and `Alert` (stretching). Gestures are palette drags through a
real `dnd.DragController` and canvas moves, both driven through the real
dispatcher by the shared gesture harness.

**`indexedInsertParent` asks the widget.** Whether a document index maps 1:1
to the live tree is answered by `core.ChildHost`: a container that keeps
children in its own slots says whether its `InsertChild` lands at the
requested slot or appends regardless (a TabView's rail and a DockArea's split
tree append; a Splitter's panes, a Dialog's body and a Stepper's rail honour
the slot). A widget that is not a `ChildHost` keeps its children in
`BaseWidget`'s ordered list, which honours an index — so `Card` and `Dialog`
(`HonorsChildIndex() == true`) take the cursor's slot like any other
container. This used to be a hardcoded list of concrete types, which meant a
new container silently got the wrong answer — the document recording a slot
the live tree never used.

**Open / parked:**

- **Frame visibility (discoverability).** The frames are functional but not yet
  *painted* — a subtle tint/outline on each container's drop frame during a drag
  would make the zones visible instead of implied. (Was Q6.)
- **Reflow feel.** Frames inflate all droppable containers on drag start. If the
  jolt is distracting in the live app, options are to animate the inflation or
  inflate only the cursor's ancestor chain.
- **Tiny containers.** A container smaller than `2 × dragFramePad` has its
  interior squeezed by the frames during a drag. Rare; revisit if it bites.

---

## 6. Heatmap coverage

The matrix in [`cmd/dnd-region-shots`](../../../../cmd/dnd-region-shots/main.go)
covers the base scenes (§3) plus the matrix states: `21-scrolled-list` (an
`OverflowAuto` container scrolled past one child), `22-collapsed-accordion`
(toggled closed after a layout), and `23-tabview-inactive-page` (visited then
left — the heatmap must show no region resolving into the hidden page).
Every scene with a child also renders a canvas-move column (`-move.png`): the
same surface sampled through `ProbeMoveDrop` with the first root child
excluded, so palette and move resolutions sit side by side. Regenerate after
any change to the drop logic (`go run ./cmd/dnd-region-shots`).

Not yet covered, on request:

- Different **payload types** in the figures (each heatmap drags `Alert`; the
  `TestCanvasDnDMatrix` gesture matrix already covers `Button`, `Container`,
  `Stepper` and `Alert` per scene).
- **Cross-align** variants (Start/Center/End instead of the default Stretch).
