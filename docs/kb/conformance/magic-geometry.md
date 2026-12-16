# magic-geometry

A corner radius or stroke width must never be a bare non-zero pixel literal
(`magic-geometry`).

**Severity:** Blocking.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckMagicGeometry` in [geometry.go](../../../conformance/geometry.go).

## Why

A corner radius must come from `theme.ShapeRadius(role, w, h)`: the widget
picks a shape role and the radius derives from its own size. Any other painted
dimension comes from `theme.Space(mult)` or a named `*Unit` multiple, and a bare
pixel literal is the "magic number". The matcher is kept deliberately narrow,
to rounded-rect radius and stroke, the highest-signal cases. The spacing rules
are described in [spacing.md](spacing.md).

## What the check flags

- An integer literal other than `0` or `1` as the radius argument of
  `render.DrawRoundedFilled`, or as the radius or stroke argument of
  `render.DrawRoundedOutline`.
- An integer literal other than `0` or `1` in the `BorderRadius` field of a
  `render.Style` composite literal.

## Fixing a finding

Resolve the radius through `theme.ShapeRadius` with the widget's shape role
(or `SetShape`), and any other dimension through `theme.Space(mult)`.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list, and this rule has no entry in
  it: none.
- The list only shrinks: a new entry is never added.
- The check skips generated `*.glimmer.go` files; their literals are the code
  generator's to fix.
