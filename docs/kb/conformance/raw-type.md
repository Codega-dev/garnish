# raw-type: font sizes and weights come from the theme, not from literals

A colour must be a token; the `raw-type` conformance rule holds type to the
same bar. A page that calls `SetFontSizeRem(2.5)` or `SetFontWeight(700)`
passes every other rule while pinning a size no theme token governs and no
variant can change — the same class of violation as `color.RGBA{...}`. The
rule lives in `conformance/rawtype.go` (registered `raw-type`, Advisory, RL
weight 0.0); it runs over every root (both tiers) and over `.glimmer.go`
files too. It is covered by the RL-weight bijection
(`TestRLWeightsCoverEveryRule`) and the rule-name declaration test
(`TestRuleNamesAreDeclaredOnce`).

## What is flagged

- A call `<x>.SetFontSizeRem(a)`, `<x>.SetFontSizePx(a)` or
  `<x>.SetFontWeight(a)` whose single argument is a *constant*.
- A keyed element `FontSize: a`, `Weight: a` or `EmPx: a` inside a composite
  literal whose type is `TextAttr` (`render.TextAttr` or `glimmer.TextAttr`).
  Assignments to a `TextAttr` field made later (`a.FontSize = 20`) are out of
  scope: the rule does not chase data flow.

- In garnish's own roots (Consumer tier) only: a call to one of glimmer's
  scaled-text APIs — `render.DrawUITextScaled`, `DrawUITextBoldScaled`,
  `MeasureUITextScaled`, `UICaretOffsets`, `UILineHeightAtScale`,
  `UIBaselineAtScale`, `MainLineHeightAtScale`, `MainBaselineAtScale`,
  `MeasureTextWidthScaled` — or `render.BaseEm()`, whatever the arguments
  (so `render.DrawFontPreview(..., render.BaseEm())` is flagged at the
  `BaseEm` call). The message is "text size is a role:
  Typography = theme.UITextStyle…, or theme.UIText for text you paint". The
  role-reading calls (`render.DrawUIText`, `render.UIEm()`,
  `theme.UIText(theme.UITextStyleBody)`) are not flagged. glimmer's widget
  code (Framework tier) is skipped for this check: glimmer's own
  `TestUITextReadsARole` covers it, so it is not reported twice. `cmd/` is
  not a root (see `conformance/config_default.go`), as for every garnish
  rule.

What counts as constant: a numeric literal (optionally signed,
parenthesised, a conversion `float64(...)`/`int(...)` of one, or `+ - * /`
of constants), a selector `render.Weight<Name>`, or an identifier declared
by a `const` in the same file whose initialiser is a numeric literal. A
variable, a call result, a struct field or a function parameter is not
constant: the argument is chosen at run time (the font card's spinners), so
it is not flagged.

Not flagged: `Typography = theme.UITextStyle...` (the compliant home),
`render.TextAttr{Bold: true}` (not a size key), a call in a `_test.go` file.

An intentionally pinned value opts out with a line-level override, the same
grammar as the other rules:

```go
l.SetFontSizeRem(0.8) // conformance:ignore raw-type — <reason>
```

A trailing directive covers its own line; a standalone directive covers the
next line.

## The roles every size reads

Every text size now reads a role: a widget sets
`Typography = theme.UITextStyle...`, and text a widget paints itself takes
its face and metrics from `theme.UIText(style)`. The unit model (the UI em,
the base em, what a role resolves to) is glimmer's
[`../glimmer/docs/kb/text-units.md`](../../../../glimmer/docs/kb/text-units.md). The
dialog title reads the Title role, and the font card's chrome reads
Label, Overline and Caption, so no constant size is left in the live tree.

## Backlog and what retires it

The rule lands Advisory with a shrink-only backlog
(`conformance/rawtype_backlog.go`, `file → count`), and what remains in it
is weights only — "constant weights: the type scale has no bold role at
these sizes (owner decision)": `cards/font_card.go` (1, the overline
preview's 600), `pages/theme_page.go` (1, a 600 group header),
`../glimmer/inputs/notice.go` (1, a `render.WeightBold` emphasis). The font card's
header-name, pill and badge weights (600, 600, 500) are also constant, but
each carries a `wire-config` ignore whose reason text names `raw-type`, and
`ignoredOnLine` reads any `raw-type` word after the directive as a rule
name, so those three are not counted. A file's findings stay Advisory while
their count is at or under its entry; findings in a file with no entry, or
beyond its entry, are re-stamped Blocking with an `above the raw-type
backlog` prefix — new code picks a text style from the start. A scaled-text
call counts like any other finding. Never add an entry.

No compliant alternative exists for these weights today, and this rule adds
none: the type scale has no bold role at these sizes. What makes the rule
fully Blocking is the owner landing a bold role: then that work converts
these sites to `Typography` and deletes the backlog map and the escalation.

## Gate

`go test ./conformance/ -run 'TestRawType|TestCheckRawType'` covers the
flagged shapes, the scaled-call check (`TestRawTypeFlagsScaledTextCalls`),
the runtime-choice exclusions, and the escalation with and without a
backlog entry. `TestRawTypeBacklogShrinkOnly` logs entries whose
count fell (prune them) and fails on an entry whose file no longer exists.
The full-tier `go test ./conformance/...` run proves the live tree has no
finding outside the backlog.
