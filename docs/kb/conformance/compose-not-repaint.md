# compose-not-repaint

A clickable image or label must be composed as a Button, never built as a
bare `inputs.Image` or `inputs.Label` with a click handler
(`compose-not-repaint`).

**Severity:** Advisory.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckComposeDontRepaint` in [compose.go](../../../conformance/compose.go).

## Why

A bare `inputs.Image` or `inputs.Label` with a click handler assigned is a
hand-rolled button: it loses the ripple, the focus ring and theme reactivity a
Button carries.

## What the check flags

- In a file that imports glimmer `inputs`, a variable initialised from
  `inputs.NewImage(...)` or `inputs.NewLabel(...)` that later has
  `OnMouseDown`, `OnMouseUp`, `OnClick` or `OnPress` assigned in the same
  file: one finding at the assignment.

## Fixing a finding

Compose a Button instead, with the Icon variant for an icon-only button.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list, and this rule has no entry in
  it: none.
- The list only shrinks: a new entry is never added.
