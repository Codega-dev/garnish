# live icons and glyphs: what the built page actually shows

The static gates read source literals: `unknown-icon` (docs/kb/conformance/unknown-icon.md)
scans garnish source for icon names the set does not ship, and
`TestGarnishGlyphConformance` (docs/kb/conformance/glyphs.md) scans string
literals for runes the bundled UI font cannot draw. Neither sees what a
designed page shows at run time: an icon name or a text that arrives from a
record, a sample row, a wizard-configured `ValueIcon`, or a host-registered
icon provider. Since the icon-missing seam, an unresolved name draws the
missing-icon glyph (`indeterminate_question_box`); a rune the UI font lacks
draws the missing-glyph box.

The page checks (`conformance/pagecheck`) already build the real widget tree
with preview or real rows, so that is where the live checks belong:

- `icon-unresolved` flags, on the built page, any Label, Button, Chip, Avatar,
  Badge, Notice, TextInput, Accordion, FAB, Link or RecordButton icon name, an
  EmptyState's icon (`Icon`) and action icon (`ActionIcon`), and a Tree's
  empty-state icon (`EmptyIcon`) that `theme.Active().KnownIcon` rejects (Tree
  row and value icons are Labels among the Tree's children, so the Label case
  covers them).
  A non-empty name the active theme cannot resolve shows the missing-icon
  glyph. When the active theme carries no icon set (the bare zero `Theme` a
  headless gate, sweep or pagegen run starts with), names are judged against
  the shipped Material set instead, which is what the page draws with;
  otherwise every name would read as unknown. Each use of a name is reported
  once: the TextInput's icon adornment, the Accordion's header Label, and the
  EmptyState's icon Label (`<id>-icon`) and action Button (`<id>-action`) copy
  their owner's name, so only the owner reports it. A Tree showing its empty
  state owns an EmptyState (`<id>-empty`) built from its `Empty*` fields; the
  Tree reports `EmptyIcon`, so that EmptyState and its parts are skipped (its
  action icon is always `theme.IconAdd`).
- `undrawable-text` flags Label, Button, Avatar and Notice text, and Tree
  column titles, holding a rune `canvas.MissingUIGlyphs` reports — a rune the
  bundled UI font cannot draw.

Both read fields by concrete type (no reflection) and skip a widget's own
parts exactly as `text-truncation` does, so a Button and its own Label part
never double-report. Both are Blocking: each is a defect a user sees, not a
composition taste. Using `theme.Active().KnownIcon` honours any name a host
registers at run time, which a static scan cannot know.

## How to fix a finding

An `icon-unresolved` finding names the widget and the name:
`<kind> <id> names icon "<n>", which the icon set does not have`. Fix it with
an exact current name from the set (docs/kb/icons.md) — or, when the name
arrives from data, fix the record, sample row or `ValueIcon` that supplies it.

An `undrawable-text` finding names the widget, the text's first 40 runes and
the first missing rune: `<kind> <id> text "<…>" has U+XXXX <rune>, which the
UI font cannot draw`. Fix it with words, an ASCII character, or a covered
glyph — or move the mark into an icon field.

## The backlog

Findings on tracked pages that cannot be fixed at once are recorded in
`conformance/pagecheck/sweep_backlog.go` (`sweepBacklog` for the document
sweep, `liveBacklog` for the live sweep), file → rule → count, under a comment
naming the rule — the same shrink-only contract as every other page rule:
never add or raise an entry; a file leaves the map by fixing the page.

No entries are seeded for these rules: every literal icon name the pages use
is already in the set (the static `unknown-icon` gate is clean with an empty
backlog) and every literal text is already drawable (the glyph gate is clean
once the roster marks became icons), so a finding on a tracked page is fixed
where it stands; if one ever cannot be fixed at once, it is recorded here
under a comment naming the rule.
