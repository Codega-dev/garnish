# composed-cell

A custom Tree cell must be composed from a Label, an Image and a Container,
never hand-painted by an unexported type with its own `Draw` and `Measure`
(`composed-cell`).

**Severity:** Blocking.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckComposedCell` in [cellcompose.go](../../../conformance/cellcompose.go).

## Why

A composed Label (with `IconName` for the glyph), Image and Container keeps
ellipsis, tint and state handling that manual text layout reimplements.
Exported painters (Tree itself, labels, overlays) are legitimate renderers and
out of scope. The rule reads the cell trio exactly, so a decorative painter
sharing a file with a tree can still trip it; the real tree carries no findings, so it is Blocking. See
[go-built-cells.md](go-built-cells.md) for the related rule on cells built in
Go.

## What the check flags

- In a file that calls `SetCellFor`, an unexported type that declares both
  `Draw` and `Measure`: one finding at its `Draw` method.

## Fixing a finding

Replace the painted cell with a composed Label (`IconName` for the glyph), an
Image and a Container, and delete the type's `Draw` and `Measure`.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list, and this rule has no entry in
  it: none.
- The list only shrinks: a new entry is never added.
