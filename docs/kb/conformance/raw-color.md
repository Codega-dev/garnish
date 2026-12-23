# raw-color

Widget code must never hardcode a colour: a colour is a token, a derivation of
one, or a variant-controlled `ColorValue` field (`raw-color`).

**Severity:** Blocking.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckRawColors` in [colors.go](../../../conformance/colors.go).

## Why

A colour has to be changeable without editing code (CLAUDE.md §5). The check is
a single AST walk, so it catches positional and decimal channels, `NRGBA`,
multi-line literals, types elided inside a slice or map and an aliased import,
and does not trip on a comment. Generated `.glimmer.go` files stay in scope:
the designer emits colour as a `ColorValue`, so a bare literal there is always
a bug. See [framework-discipline.md](framework-discipline.md).

## What the check flags

- In a file that imports `image/color`, `color.Black`, `color.White`,
  `color.Transparent` or `color.Opaque`.
- A composite literal of `RGBA`, `NRGBA`, `RGBA64`, `NRGBA64`, `Gray`,
  `Gray16`, `Alpha`, `Alpha16`, `CMYK` or `YCbCr`, named or elided inside a
  typed slice, array or map, when every channel is a literal constant and at
  least one is non-zero.
- Not flagged: a literal with any non-constant channel (a tint of a token), the
  zero and transparent sentinels `color.RGBA{}` and `color.RGBA{A: 0}`, and a
  literal in an authoring position (the payload of `theme.LiteralColor` or
  `theme.ColorValue{Literal: …}`, or the right-hand side of an assignment to a
  `theme.ColorValue` field) unless it flows into a `render.Draw*` call.

## Fixing a finding

Pull the colour from `theme.Active().Tokens.*`, derive it from a token, or put
it on the widget as a `theme.ColorValue` field.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list: the `raw-color` entry
  (`ruleRawColor`) in `defaultExemptions` in `conformance/config_default.go`,
  which lists `../glimmer/inputs/colorutil.go`.
- The list only shrinks: a new entry is never added.
