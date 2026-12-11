# garnish / pages / printing

Printing turns a designer page into paginated paper: the print pipeline
(`glimmer/print`) flows a page's top-level blocks across A4 or Letter
sheets — expanding scrolled regions, splitting long prose and tables,
honouring each block's break hints, stamping headers and footers — and
`cmd/print-pdf` writes the result as a real PDF or one PNG per page, no
window, no GPU. This page is the designer workflow: how to make a page
print differently, and which override to reach for.

<!-- Repo-side source for the server page garnish/pages/printing.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## The default: print as-is

A page with no print authoring prints its screen tree. The pipeline
normalises away what paper can't carry — hover/focus states, scroll
offsets (content expands to full height), overlay portals — applies the
light theme, and paginates. Proof any page before authoring overrides:

```sh
go run ./cmd/print-pdf -o out/report.pdf -footer "Page %d of %d" path/to/page.glimmer.go
```

A `.pdf` path writes one PDF (one sheet JPEG per page); add `-vector`
for selectable-text vector output instead of raster. Any other extension
writes `out/page-001.png`, `out/page-002.png`, … For an in-app preview,
embed `widgets.PrintPreview` and hand it the document — it renders
through the same pipeline and pages with Prev / "N of M" / Next chrome.
Long prose and tables split across sheets on their own (word and row
boundaries; hierarchical trees divide only between top-level subtrees,
headers repeated); anything unsplittable that exceeds a sheet is logged
as `Overflow`, never clipped.

## Override 1: the Print variant (restyle, same content)

When the content is right but the look isn't — hide an actions column,
densify type, flatten elevation for ink — author a **Print variant** in
the Variants panel: base = the widget type, name = `Print`, with field
overrides for what changes. The pipeline applies it wherever present;
widgets without one print unchanged.

This is the common case and should be the first reach. It is the same
variant mechanism as every other look — field overrides plus an
inspector allow-list — so it versions, persists, and previews like one.
One `Print` variant per widget type covers every page that uses it.

## Override 2: BuildPrint (different composition)

When paper needs different *content* — navigation dropped, a letterhead
added, sections reordered — the screen tree is the wrong input. Give the
page a `BuildPrint() core.Widget` method returning the paper tree (see
`pages/printing.go`, the `PrintingHelp` guide, which drops its
screen-only preview section). The pipeline prefers it over the screen
tree; the screen stays interactive while the print tree measures.

Reserve this for composition. A `BuildPrint` that only restyles should
have been a Print variant.

## Override 3: break hints (pagination)

Page boundaries come from the content flow plus two hints: **Break before**
starts a fresh sheet before a block, **Break after** after one. Set them
in the inspector's Print section — they persist as Tier-1 bools
(`w.PrintBreakBefore = true`) and the pipeline reads them with no further
wiring. A widget can also declare its own contract in code via
`print.Provider`; per-call overrides go through `print.HintFunc`.

## What not to do

- Don't fork a page file for print (`invoice-print.glimmer.go`
  duplicating `invoice.glimmer.go`). The fork rots; a `BuildPrint`
  beside the screen `Build` stays in the same review.
- Don't restyle through `BuildPrint`. Variants are diffable, previewable,
  and reusable across pages; an inline restyle is none of those.
- Don't chase pixel parity with the screen for interactive chrome.
  Scrollbars, hovers, and portals are normalised away before pagination
  — designing print around them fights the pipeline.
