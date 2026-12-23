# children-draw-pairing

An exported widget type that defines `Children()` must also define `Draw()`
(`children-draw-pairing`).

**Severity:** Blocking.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckChildrenDrawPairing` in [overrides.go](../../../conformance/overrides.go).

## Why

Overriding `Children()` without `Draw()` silently breaks child paint. Go has no
virtual dispatch on the embedded `BaseWidget.Draw`, so the base paint walks the
base child list, not the override's.

## What the check flags

- An exported receiver type with a `Children` method and no `Draw` method.
  Methods are aggregated per package directory, so a type may split its
  methods across files; the finding sits at the `Children` declaration.

## Fixing a finding

Give the type its own `Draw()` that paints the children `Children()` returns,
or stop overriding `Children()`.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list: the `children-draw-pairing` entry
  (`ruleChildrenDraw`) in `defaultExemptions` in
  `conformance/config_default.go`, which lists `../glimmer/editors/node.go`.
- The list only shrinks: a new entry is never added.
