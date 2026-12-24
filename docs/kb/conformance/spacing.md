# spacing: raw pixels are blocking, bare unit counts name their role

Two rules keep spacing on the theme's spacing scale. `custom-spacing` is
the Blocking gate: no raw-pixel spacing, neither as a literal nor behind
a name. `named-spacing` is the Advisory ratchet: where a bare unit count
sits in a gap or an inset, it names the role the count means, so the next
reader sees the job, not the number.

The scale itself lives in glimmer's `theme` package next to `IconUnit*`
and `RowUnit*`. Values are grid units; px are at the default
`SpacingBase`, which stays the single theme lever. Go writes
`tok.Space(theme.InsetUnitSm)` (or
`theme.Active().Tokens.Space(theme.InsetUnitSm)` in a `.glimmer.go` file).
A widget with a per-instance setting keeps its own field and defaults it
to the name (as `Tree.CellPad` does).

## The role table

Pick the name for the job, not for the number: a 4px gap between toolbar
items is `GapUnitTight`, but a 4px inset has no role and stays `Space(1)`.
A plain unit count is only for geometry private to the widget (a size, an
offset that belongs to one drawing).

| name | units | px | job |
|---|---|---|---|
| `InsetUnitSm` | 2 | 8 | compact surfaces: popover and filter forms, menus, kanban lanes, pills, plain tooltip, chip content pad, toolbar outer pad |
| `InsetUnitMd` | 3 | 12 | panels, mid cards, field vertical padding, table cell padding |
| `InsetUnitLg` | 4 | 16 | default container padding: Container/Card, Notice, rich tooltip horizontal, field horizontal padding, accordion header horizontal |
| `InsetUnitXL` | 6 | 24 | dialog padding |
| `GapUnitTight` | 1 | 4 | dense stacks and inline items: chat messages and cards, notification stack, kanban tiles, inline chips, toolbar item gap, accordion panels, compact timeline |
| `GapUnitDefault` | 2 | 8 | standard stack, form fields, action buttons (dialog action gap), card slots, kanban lanes, default timeline |
| `GapUnitLoose` | 3 | 12 | thread and column breathing room: discussion timeline, filter panel columns |
| `ScreenMarginUnits` | 4 | 16 | minimum distance from the screen edge |

## `custom-spacing`: no raw pixels (Blocking)

`CheckCustomSpacing` (`conformance/spacing.go`) flags two shapes of raw
pixels, both Blocking:

- **Bare literals**: a non-zero int in a `render.Box` composite literal, a
  `BorderWidth` other than 0/1, a layout gap other than 0/1 at the
  `layoutGapArgs` positions. Allowed literals: 0 (the no-spacing sentinel)
  everywhere, and 1 on `BorderWidth` (a 1px hairline stroke).
- **Named constants**: an int `const`, `var`, `:=` local or keyed
  composite-literal field whose name contains pad, gap, inset, margin,
  gutter or spacing (any case) and whose value is a non-zero integer
  literal. `const fitPadding = 40` is no more themeable than a bare 40, so
  it flags the same way.

A name ending in `Mult`, `Multiple` or `Units` already speaks in Space
multiples (`annotationNotePadMult = 2` resolves through `tk.Space`) and is
carved out. Generated `*.glimmer.go` files are skipped wholesale — the
designer's generator emits their literals, so the fix belongs in the
generator (`gowrite`), never in its output. Tracked reference screens under
`cards/refscreens/` are scanned like any other Go code.

An intentionally fixed value opts out at the line:

```go
// conformance:ignore custom-spacing <reason>
render.Box{Left: 10} // conformance:ignore custom-spacing — optical alignment
```

A trailing directive covers its own line; a standalone directive covers the
next line. Prefer the token; the directive is for the exception, with the
reason in the comment.

## `named-spacing`: bare counts name their role (Advisory + ceiling)

`CheckNamedSpacing` (`conformance/namedspacing.go`) flags `Space(<int>)`
— any receiver, one integer argument — where the count is a role value:

- in a layout gap argument (the `layoutGapArgs` positions) with 1, 2 or 3
  units: the gap roles `GapUnitTight`, `GapUnitDefault`, `GapUnitLoose`;
- assigned to a `Gap`/`*Gap` field with 1, 2 or 3 units;
- in a `render.Box` side (keyed or positional) with 2, 3, 4 or 6 units, or
  assigned to `Padding` with 2, 3, 4 or 6 units: the inset roles
  `InsetUnitSm`, `InsetUnitMd`, `InsetUnitLg`, `InsetUnitXL`.

The finding names the role the count means, so the fix is mechanical:
`Space(2)` for a box side becomes `tk.Space(theme.InsetUnitSm)`.

Not flagged: floats (`Space(1.5)` is not a whole multiple of the base),
`Space(0)` (the no-spacing sentinel), `Space(1)` in a Box side (a 1-unit
inset has no role), a role constant (`Space(theme.GapUnitTight)` already
names its job), and any other integer (a Fixed size, a column count —
not a role value). Unlike `custom-spacing`, generated `.glimmer.go` files
stay in scope: a bare count in generated output is still a role the
generator should have named. Tracked reference screens under `cards/refscreens/`
are in scope and listed in the exact backlog, and
`// conformance:ignore named-spacing <reason>` (on the line or above)
skips a finding that must stay a count.

Severity is Advisory, with the per-file ceiling in
`conformance/namedspacing_backlog.go`: findings in a file absent from the
map, or beyond its entry, are Blocking — new code names its roles from
the start. At or under the entry they stay Advisory. A file leaves the map
by naming its roles. Never add an entry.

## Deliberate exceptions

Some fixed values must not scale with the theme: hairline and divider
offsets, half-pixel stroke alignment, optical nudges, hit slop and drag
thresholds, dash and dot patterns, print margins, sizes that are not
spacing (a glyph box, a scrollbar width), and anything a code comment or
commit message says must not scale.

Each value a rule flags is either converted to the role name or a `Space`
multiple, or kept as a documented exception: a named constant in the
widget with a comment saying it is deliberately fixed and why, or
`// conformance:ignore <rule> <reason>` at the line. The owner reviews the
kept list later and changes any they disagree with; there is no owner
gate.

## Gate

`conformance/namedspacing_backlog.go` holds the shrink-only `file → count`
map of bare-count sites (`TestNamedSpacingBacklogShrinkOnly` fails on a
file with findings and no entry, on a count above its entry, on an entry
above the count, and on an entry whose file is clean or missing — the map
must match the tree exactly, so a migration prunes its entry in the same
change). `TestConformance` reports the full stream; Blocking findings fail.
The rule is excluded from `advisory_baseline.go` (`advisoryOwnCeiling`):
the backlog is its ceiling, so the baseline would double-count it.
