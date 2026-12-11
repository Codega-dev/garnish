# glimmer-augment

`cmd/glimmer-augment` turns one curated `.glimmer.go` file into a family of
exact (picture, source) pairs by single edits. The renderer draws any curated
page, card or widget; gowrite re-emits a document after an edit; so a file and
one change to it are two pairs whose picture and source agree pixel for pixel.
No model and no noise is involved.

```
glimmer-augment -out <dir> [-max N] [-themes light,dark] [-sizes WxH,...] file.glimmer.go...
```

For each file it writes `<dir>/<stem>/<k>.glimmer.go` for every file-producing
edit and `<dir>/<stem>/manifest.json`: `{source, entries:[{k, edit:{id, kind,
from, to}, file}]}`.

## What an edit is

- **variant** — one node moved to another variant its catalog base registers.
  The names come from `catalog.VariantsInfo`, the list the inspector's variant
  picker shows; the tool never keeps a list of its own and never invents a
  variant. The variant the widget already renders (its pinned `VariantName`, or
  the probe instance's default) is not offered, because that edit would only
  duplicate the original pair. Each variant edit has its own built file.
- **theme** and **size** — render-time edits. The same source rendered on
  another theme or at another size, so the manifest lists them with an empty
  `file`; the renderer is run on `source` with `-dark` or `-w/-h`. The default
  sizes are a narrow 480 and the breakpoint widths from glimmer's
  [breakpoints](../../../../glimmer/docs/kb/breakpoints.md) page (600, 900,
  1200, 1536), each at 700 high.

`-max N` caps the variant edits per file. The subset is a shuffle seeded from
the file path, kept in document order, so a re-run yields the same set.

## What is skipped, and why

- A file the parser **drops statements** from (`ParseSourceWithDrops` reports
  them: an unknown call, an unmodelled wire) is skipped with the first reasons.
  The picture would show behaviour the document cannot re-emit, so the pair
  would not agree.
- A built file that **no longer parses back** to the edited document (or parses
  with drops) is dropped with the reason; the other edits of the file stand.
- A second file with an already-used stem in the same run is skipped.

stdout carries one tab-separated line per decision: `ok`, `skip` (a file) or
`drop` (one edit).
