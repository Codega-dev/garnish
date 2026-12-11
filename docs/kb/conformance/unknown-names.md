# unknown-names: a colour token or a variant that does not exist

Two conformance rules reject names that compile, render, and then misbehave
without a single finding anywhere. Both are registered Blocking (RLWeight
0.10) and both honour `// conformance:ignore <rule> <reason>`.
`unknown-color-token` covers every root and every file including
`*.glimmer.go`; `unknown-variant` covers the same but leaves out
`cards/refscreens/` (untracked owner scratch), which no rule reads.

Rule names: `unknown-color-token`, `unknown-variant`.

## unknown-color-token

`theme.ColorValue{Token: "Tertiary"}` is legal Go — `Token` is a plain string
— and `ColorToken.Resolve` answers `(zero, false)` for it. The reader keeps
the value as spelled. A designer save used to delete the statement (a
reference page lost its categorical label colours this way); it now refuses
the document instead (see "The designer refuses what the rule flags" below).
A misspelt case (`"primary"`) behaves the same, and the semantic set has no
Secondary or Tertiary, so the typo is easy to make.

The rule flags a string literal that names a colour token not in
`theme.AllColorTokens()` when it appears as:

- the value of the keyed element `Token:` in a composite literal whose type is
  `ColorValue` (`theme.ColorValue` or bare);
- the argument of `theme.TokenColor("...")` / `TokenColor("...")`;
- the argument of a conversion `theme.ColorToken("...")` / `ColorToken("...")`;
- any string literal of the form `"token:Theme/<name>"`, wherever it sits: a
  `render.Style` `BackgroundColorToken` / `TextColorToken` /
  `BorderColorToken` field, a `catalog.Conditional` value, a
  `TokenColor(...).String()` result written out as a literal;
- the literal argument of `theme.ColorRef("...")` / `ColorRefPtr("...")` (or
  bare), which resolves to transparent / nil at run time when it names
  nothing — a non-ref argument such as `ColorRef("Tertiary")` included.

A ref name is valid when it is a token name, a swatch the palette registry
resolves (`theme.SwatchForRef` / `theme.TokenForRef`), or a token's display
spelling (`"token:Theme/Surface Dim"` for `SurfaceDim`, the role
palette's swatch names; accepted without a loaded theme, so the check stays
static). One literal yields one finding even when two forms see it. A retired
name (`theme.LegacyColorToken`, the ground's name before the 2026-11 rename
to `SurfaceDim`) is still unknown here, and its finding carries the hint
"renamed to SurfaceDim"; the designer's reader rewrites it on read.

Anything that is not a string literal is never flagged: `Token: tok` or
`ColorRef(ref)` may carry any value at run time, and only a literal can be
checked statically. Non-literal values remain runtime-only: `Resolve` stays
silent for them, and the designer's save check (below) is what catches one
that reaches a document. The finding message lists the valid tokens (built
from `theme.AllColorTokens()` at run time, so the rule cannot drift from the
theme), and a test asserts the listed set equals `theme.AllColorTokens()`
exactly. `TestUnknownTokenRefStrings` pins the ref forms.

### The designer refuses what the rule flags

`sourcetrip.InvalidValues` is the save path's single check: it walks the
fields the emitter writes and reports an unknown ColorValue token, an enum
spelling no option names, an unresolvable `ColorRef` / render-style token
string and an unparsable TreeColumn ValueIcon colour, each with the widget
id, field, value and valid names. `gowrite.Save` / `EmitFile` /
`EmitBuildFuncInPackage` refuse a document it reports on (`gowrite: widget
"x" field TextColor: unknown colour token "token:Theme/Tertiary" (valid: …) —
fix it before saving`) and leave the file untouched; a variant save
(`variantio.EmitChecked`) refuses an unknown token the same way.
`TestUnknownTokenRefusedByDesigner` pins the pairing: the rule flags the
Tertiary probe and `gowrite.Save` refuses it. The rule stays as the static
early warning — it reports the literal before anyone opens the file.

## unknown-variant

`catalog.ApplyVariant(btn, "Button", "NoSuchVariant")` returns an error that
every `.glimmer.go` discards (the emitted form is a bare statement), so the
widget keeps its defaults and nothing says so: the unknown name survives the
round trip untouched and unreported.

The rule flags a call `<pkg>.ApplyVariant(w, "<Base>", "<Name>")` — the
`catalog` package resolved to its local import name, glimmer's catalog import
path only — where both string arguments are literals and
`catalog.LookupVariant(Base, Name)` reports not-found. The finding message
names the base and the variants that do exist (`catalog.Variants(Base)`), so
the fix has somewhere to go without opening the catalog. A call whose
arguments are not both literals is never flagged: it may resolve at run time.

The check reads the init-time registry only. A variant registered only at run
time by the app (a designer-authored custom variant) cannot be known
statically: carry it on a `// conformance:ignore unknown-variant <reason>`
line, say why, and say so in the hand-off if the live tree turns one up.
`cards/refscreens/` (untracked owner scratch) is out of scope, and the rule
never reads it.

## Gate

`go build ./... && go vet ./... && go test -short ./...`, then
`go test ./conformance/...` once (the live tree must produce no finding).
Both rules are Blocking with an empty backlog: a scan of the tracked tree
finds none of either today, the ref forms included (1223 literal `ApplyVariant` calls in garnish and
61 in glimmer all resolve; every literal token resolves).
