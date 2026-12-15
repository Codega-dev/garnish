# literal-shape-role

A corner radius's shape role must come from the widget, never from a
hardcoded `render` role constant passed to `theme.ShapeRadius`
(`literal-shape-role`).

**Severity:** Advisory.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckLiteralShapeRole` in [shaperole.go](../../../conformance/shaperole.go).

## Why

A radius resolved from the widget's own shape,
`theme.ShapeRadius(w.Shape(), w, h)`, stays overridable (`SetShape` or a
variant shape field), and a related surface, such as a control and the popup
it owns, can be made to match it. Hardcoding the role is why a ComboBox popup
renders a different corner radius than its trigger; it is the companion to
`magic-geometry`, which catches a literal radius number where this rule catches
a literal radius role. It is Advisory because an internal decoration that legitimately
picks a fixed role is a false positive, not a build break.

## What the check flags

- In a file that imports glimmer `theme` and `render`, a call
  `theme.ShapeRadius(render.<Role>, …)` whose first argument is
  `render.Sharp`, `render.Soft`, `render.Pill` or `render.ShapeInherit`.

## Fixing a finding

Pass the widget's role, `w.Shape()` or a variant shape field, as the first
argument so that the role lives on the widget.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list: `advisoryBaseline` in
  `conformance/advisory_baseline.go`, the per-file count of Advisory findings
  measured when the ratchet landed.
- The list only shrinks: an entry is never added and a count is never raised.
- The check skips generated `*.glimmer.go` files.
