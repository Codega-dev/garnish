# Designer "hidden widget" affordance — visual verification

Widgets whose runtime visibility is gated by an `Open` bool (Alert, Drawer,
BottomSheet, Snackbar) collapse to nothing when closed. At runtime that's
correct; on the design surface it would make the node unselectable and
impossible to re-open. The designer therefore **force-reveals** a closed
widget so it keeps a real, selectable slot, and overlays a "hidden" marker.

The reveal is a live-only override (`Canvas.revealHiddenForDesigner` →
`sourcetrip.ApplyProps(w, {"Open": true})`), mirroring the `Resizable=false`
override in `instantiate`/`materializeNode`. The doc prop stays `Open=false`,
so **save, codegen, and the inspector all keep showing the user's choice** —
only the on-canvas rendering changes. The affordance itself
(`drawHiddenAffordance` in `widgets/canvas.go`) is derived from the doc prop,
not from live state.

### garnish-hidden-alert

![garnish-hidden-alert](shots/garnish-hidden-alert.png)

**Config:** Root Container (Vertical) with three children: a visible
`TextInput` ("Email"), an `Alert` closed via `Open=false`
(Severity Success, Variant Filled, Body "Saved!"), and a visible `Button`
("Submit").

**Expect:** The middle Alert is still rendered and recognisable (green filled
success banner with checkmark and "Saved!") but **dimmed by a light scrim**,
**framed by a dashed muted outline** (distinct from the solid selection /
drop-target rings), and **stamped with an eye-off badge** in the top-right
corner. The TextInput above and the Button below render normally with no
overlay. The Alert occupies a real slot between them — it can be clicked,
selected, and re-opened from the inspector.

> The scrim is built with `premultAlpha`: `color.RGBA` is alpha-premultiplied
> (as Ebiten expects), so a translucent tint must scale RGB by the alpha.
> Lowering only `A` on a bright surface token renders as a near-white additive
> wash that erases the content — the bug this guards against.
