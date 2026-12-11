# garnish / designer / grid-layout

A Grid container fits its columns to the width, or keeps a fixed column
count. The designer edits both in the inspector and saves them through the
glimmer file; resizing the canvas frame shows the reflow, because the layout
does it (glimmer `layout.NewAutoGridLayout`), not designer code.

<!-- Repo-side source for the server page garnish/designer/grid-layout.md.
     Edit HERE and push with kbupload. -->

## The two modes

A node with `layout: "Grid"` is in one of two modes, never both:

| Mode | Props | Layout call |
|---|---|---|
| Fit to width (auto-fit) | `minCol` (a `theme.SpaceValue` string, e.g. `"space:55"`), `spacing` | `layout.NewAutoGridLayout(minCol, gap, gap)` |
| Fixed | `cols` (int), `spacing` | `layout.NewGridLayout(cols, gap, gap)` |

`spacing` is the gap for both axes in both modes. A Grid with neither `minCol`
nor `cols` (page-generator output) stays the fixed 2-column grid it always was.

## Inspector rows (a Grid container)

Under a "Grid" section row, after the Layout row:

- **Columns** — a segmented control, "Fit to width" | "Fixed". Fit writes
  `minCol` (the current one or `space:55`) and deletes `cols`; Fixed writes
  `cols` (the live column count, at least 1) and deletes `minCol`.
- **Min column width** (Fit) — a SpaceField. Its helper text reads
  "<n> columns at <w> px" from the live grid (column count and the container's
  inner width).
- **Column count** (Fixed) — a number input, 1..12, bound to `cols`.
- **Gap** — a SpaceField bound to `spacing`, in both modes.

Picking Grid in the Layout combo on a node with neither `minCol` nor `cols`
seeds `minCol: "space:55"` and, when `spacing` is absent, `spacing: "space:4"`,
so a new grid fits its width.

**Whole-unit conversion.** A Custom px value that is a whole number of base
units is stored as units (220 at base 4 is `space:55`) so the file stays
theme-following; any other px stays raw (`"218"`), the escape hatch, as for
gaps.

## Span (a child of an auto-fit grid)

The Size section shows a **Span** segmented control: "1" .. "k" and "Full",
where k = max(2, live columns − 1, the authored span). It reads and writes
`hints.span` (an int; `-1` is Full; unset selects "1" and picking "1" deletes
the key). Fixed Width and Stretch H are not offered, because the track decides
the width; Fixed Height and Stretch V stay. A child of a fixed grid shows
today's rows and no Span (a fixed grid ignores it). The inspector learns the
parent through the host lookup `SetGridParentFor`, wired in
`pages/designer_wiring.go`.

On the canvas an auto-fit grid child has no width resize handle, only height.
Drops keep using sibling geometry.

## The file form

```go
kpi_grid.SetLayout(layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), theme.Active().Tokens.Space(4), theme.Active().Tokens.Space(4)))
chart.SetGridSpan(core.SpanFull)
card.SetGridSpan(2)
```

Reading: a three-argument `NewAutoGridLayout` whose first argument reads as a
spacing value (a `Space(n)` call, a named unit, or an integer literal) and
whose gaps are equal becomes `layout: "Grid"`, `minCol`, `spacing`; anything
else stays a carried drop. `SetGridSpan(n)` and `SetGridSpan(core.SpanFull)`
read into `hints.span`; they are emitted after `SetStretch`. The fixture is
`app/sourcetrip/testdata/autogrid.glimmer.go`.

## No breakpoints in files

There is no breakpoint switcher and no per-tier value in the file: one
auto-fit grid reflows by width. Per-tier overrides are a possible follow-up.
