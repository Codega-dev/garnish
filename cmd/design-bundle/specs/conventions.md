# glimmer design conventions

These rules bind every design produced in this project. They mirror the rules
the glimmer codebase enforces in CI, so a design that follows them can be
implemented directly; one that ignores them cannot be built as drawn.

## Tokens, never literals

- Every color in a design references a token role by name (`Primary`,
  `SurfaceHigh`, `OutlineVariant`, …) — see the Colors card. Hex
  values are theme-resolved output, not design input. A design that needs a
  color no role covers proposes a **new token**, not a literal.
- Every dimension — padding, gaps, icon size, row height, stroke width,
  animation duration — references a metric token (see Spacing & metrics).
  If no token fits, the design proposes a new one with a name and value.

## Shape roles, not radii

Corner rounding is authored as one of three semantic roles — **Sharp, Soft,
Pill** — never as a pixel radius. Each role names one curve: Soft is the
same radius on every widget (Pill on a square aspect is a circle). Specify
which corners round and which role; never write "8px radius".

## Variants are named and finite

Widgets ship named variants inspired by Material 3 / MUI (Button:
Filled / Tonal / Outlined / Elevated / Text / Icon; Container: Default /
Filled / Elevated / Outlined; …). A design picks a variant by name. If no
variant fits, propose a new named variant with its token-derived style —
never a one-off "default plus overrides".

## Interaction states come from state layers

Hover / focus / pressed / disabled are uniform state-layer overlays driven by
opacity tokens, not per-widget custom colors. A design shows states by
applying the standard layer, and only calls out a state explicitly when it
deviates (which should be rare and justified).

## No dead controls

Controls that cannot function in the current state are **hidden**, not shown
disabled. Never design a permanently-disabled affordance or a no-op button.
Every visible control must have a purpose in the state being shown.

## Compose, don't invent

If a widget in the inventory (see `specs/primitives.md`) covers a use case,
the design uses it — never a hand-drawn lookalike. Chips inside table or
tree cells use the Small chip size. Repeated elements follow the
component-first rule in `specs/process.md`.

## Density and sizing

Widgets own their minimum legible size; layouts may stretch them but never
crush them below it. Per-instance sizing is either **Fixed** (pins both min
and max per axis) or a **Stretch** weight — there are no per-instance
min/max/preferred overrides.

## Aesthetic north star

Material 3 (m3.material.io) and MUI (mui.com) are the reference vocabulary
for variants, sizing, state layers, and motion — inspiration, not a spec to
reproduce pixel-for-pixel. Where they disagree, pick what reads better in
glimmer's token system. All curved edges are anti-aliased; designs should
assume smooth, vector-quality corners and arcs.
