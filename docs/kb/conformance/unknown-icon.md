# unknown-icon: an icon name the icon set does not have

An icon name is a free string. `b.IconName = "no_such_icon_xyz"` compiles,
round-trips byte-identically (the reader records no drop for it) and shows
the missing-icon glyph. Reference-page builders shipped unknown names and
found out by looking at a render; the icon set has about 149 glyphs, so a
builder reaching for `inbox`, `reply`, `credit_card` or `compress` is common.
Names that arrive at run time — from a record, a sample row, or a
host-registered provider — are invisible to this static rule; the live page
rule `icon-unresolved` ([live icons and glyphs](live-icons-and-glyphs.md))
catches those on the built page.

Rule names: `unknown-icon`.

The rule flags a non-empty string literal that is not in `material.Names()`
when it appears as:

- an assignment to a catalog `FieldIcon` field (`x.IconName = "lit"`), with
  the field-name set derived from `catalog.All()` at check time instead of
  hard-coded — today `IconName`, `Icon`, `LeadingIcon`, `TrailingIcon`,
  `EndIcon` and `EndIconName` — so the rule moves with the widgets;
- the icon argument (always the last one) of `x.Set<Name>("lit")` for the
  same names, plus `SetStartIcon`, `SetEndIcon`, `SetLeadingIcon`,
  `SetTrailingIcon`, `SetIconName`, `SetTabIcon`, `SetTabIconByName` and
  `SetStepIcon`;
- the keyed `Icon`-family element of a `Row` / `ValueIcon` / `TreeNode`
  composite literal, including the type-elided elements of a slice or map of
  those.

Anything that is not a non-empty string literal is never flagged: a variable
may carry any value at run time, and only a literal can be checked statically.
The finding message quotes the unknown and lists up to three set members
sharing a word or a prefix with it (`nearest: ...`, `(none)` when nothing is
near), so the fix has somewhere to go without opening the icon set. The known
set is read once per run from the process-global material set, so a
host-registered glyph (`pages/board.go`'s `view_kanban`, present in any binary
that imports `pages`) is known wherever the host is linked.

The rule is registered Blocking (RLWeight 0.10), runs over every garnish root
and file including `*.glimmer.go`, skips every Framework-tier file, and
honours `// conformance:ignore unknown-icon <reason>` — the escape hatch for
a host that registers project-local icons at startup. Glimmer's own sources
are covered by glimmer's `TestIconNameConformance`
(polish2-p2b-icon-name-gate), which scans glimmer's tree; this rule skips
those files, so no literal is reported by both.

## Gate

`go build ./... && go vet ./... && go test -short ./...`, then
`go test ./conformance/... ./pages/...` once without `-short`. The rule is
Blocking with an empty backlog: a scan of the tracked garnish tree finds
exactly one hit (`pages/variants_mock.glimmer.go`'s `"list"`, fixed to
`"view_list"`), and the live tree is clean after it.
