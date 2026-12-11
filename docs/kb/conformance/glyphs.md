# glyphs: UI text must only use glyphs the bundled font draws

Glimmer draws UI text with Geist and never falls back to another font within
a run, so a rune Geist lacks renders as a missing-glyph box. The gate lives
in `conformance/glyph_test.go`: `TestGarnishGlyphConformance` calls glimmer's
exported `testutil.UnsupportedGlyphLiterals` over the garnish tree and fails
for any non-test Go string literal carrying a rune with no glyph in the
bundled UI font. It skips under `-short` with the rest of the slow gates.

## What is scanned, and what is skipped

Every non-test `.go` file under the garnish root is scanned, except the
`garnishGlyphSkipDirs` directories: `docs`, `testdata`, `cmd`
(terminal output, never drawn), `conformance` (its vocabulary keys name
glyphs rather than rendering them), `design-bundle`, `research_notes`,
`reports`, `web`, `.git`, and `C:` — plus any directory whose name contains
a colon. Shot files (`*_shot.go`) are in scope: they are non-test sources.

## How to fix a hit

A hit reads `<path>:<line>: U+XXXX <rune> in "<literal>" has no glyph in the
bundled UI font`. Fix the literal with words, an ASCII character, or a
covered glyph — never a new icon decision (which widget or glyph a status
mark should use is a design choice for the owner, not a drive-by fix):

- `"Δ"` became `"Change"` (the Training column titles).
- `"✕"` became `"×"` (U+00D7, covered).
- `" ⚠ destructive"` became `" (destructive)"`.
- The `"───"` icon-picker divider became one shared `iconDivider` constant of
  three em dashes (`"———"`), which the font draws.
- `"│"` became `"|"`.

## The backlog

`garnishGlyphBacklog` (keyed `path:U+XXXX` with a reason) is the only
exemption, and it is shrink-only: `TestGarnishGlyphBacklogEntriesAreLive`
fails on an entry whose file is gone or whose rune the scan no longer flags.
The map is currently empty: the roster's disabled-status dot
(`pages/plugins.go:U+2296`, `"⊖"`) left with the roster marks, which are icons
now. `cards/bind_row.glimmer.go` needed no entry: its `▾`
was already gone when the gate landed.

Names and runes that arrive at run time — from a record, a sample row, or a
host-registered provider — are invisible to this static gate; the live page
rules `icon-unresolved` and `undrawable-text`
([live icons and glyphs](live-icons-and-glyphs.md)) catch those on the built
page.
