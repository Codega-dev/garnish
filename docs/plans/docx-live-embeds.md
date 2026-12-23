# Plan: docx live embeds + PNG fallback + chunking

Status: proposed (2026-12-15)

Context: editor tabs store `.gdoc` (GlimmerDoc ≈ markdown + `{{kind:id}}` sentinels + fences) via `pages/files.go:openEditorForPath`, and `.docx` via `pages/files.go:buildDocxEditorTab` → `glimmer/editors.OpenDocx` / `SaveDocx`. Today docx is view-first M1: tables → native `w:tbl`, all fences → code blocks (`docx_write.go:embedBlock`), images re-encoded as PNG (`drawingRun`). Chunking happens once, server-side (`cmd/webcorpus-sync/main.go`, `omni/plugins/search/internal/pipeline/chunker.go`).

Goal: (1) graphs/tables in docx keep omni + function bindings, (2) Word shows a PNG snapshot while garnish stays live, (3) docx is chunkable like markdown.

Non-goals: headers/footers/footnotes/comments/revisions round-trip (still dropped per M1); Word-side editing of live data (Word edits prose, garnish owns bindings); a second garnish chunker.

## Layer decision

```
omnitable  Block model extension (computed/func columns) — lands first.
glimmer    Generic mechanism only: fence info/body round-trip (done),
           paired image+code read/write, Snapshot() hook, no omni import.
garnish    omniblocks binding (omni-table/graph), snapshot renderer,
           docx open/save wiring, markdown export for index.
omni       No change: accepts source_type markdown as today.
```

Garnish-only concepts (`omniblocks`, wizard, registry funcs) stay in garnish per `CLAUDE.md`.

## Track A — live bindings survive docx

A0. Verify (no code): `omnitable.Block` keys (`query/table/columns/filter/hierarchy/insertDefaults` in `app/omniblocks/config.go:serializeBlock`) + `graph`/`mermaid` body (`glimmer/editors/embed_graph.go`) already cover needed binds; confirm computed/action columns (rows wizard, `docs/kb/pages/configure-data.md:111-121`) have no fence key yet — that is the gap.
A1. Model (`../omni/omnitable/omnitable.go` + garnish adapter): add `computed:` / `actions:` keys (func name + arg→column map, return-type-checked like wizard). Parse-tolerant (unknown keys preserved), `serializeBlock` ↔ `Parse` round-trip test, wizard `fenceDocFromBlock`/`fenceBlockFromDoc` (`pages/configure_data_fence.go`) carries them opaquely.
A2. Docx wire (glimmer first, then bump replace): writer already preserves `info` via `codeStyleFor` (`docx_write.go:382`); add cover test that `omni-table` / `graph` / `mermaid` fence → `Code_<info>` style → reader returns identical `info`/`body` attrs (`docx_cover_test.go:TestDocxCover_EmbedBlockFallbacks` pattern). Reader: no change except regression guard against style-name localization.
A3. Garnish wiring: `buildDocxEditorTab` registers `omniblocks.Register()` + graph builder before `OpenDocx` (same order as `pages/main_page.go:105-110`); `persistEditor`/`SaveDocx` path unchanged. Test: `pages/files_test.go:TestFiles_DocxOpenAndSaveRoundTrip`-style — open docx with fence, assert live embed + gear present, save, reopen, binding identical.

## Track B — PNG snapshot for Word, live for garnish

B0. Format choice: paired representation, not SDT/customXml v1. Writer emits for each live fence block: `<w:p><w:drawing imageN.png></w:p>` + `<w:p><w:pStyle Code_<info>>body</w:p>`. Word shows PNG; garnish recombines. SDT deferred (more Word-version risk, same payoff).
B1. Snapshot hook (glimmer): `FenceEmbed` optional `Snapshot() image.Image` (default nil → code-only, today's behavior). `docxWriter.embedBlock` calls it; `imagePart`/`drawingRun` reuse dedupe + 6.5in clamp (`docx_cover_test.go:TestDocxCover_ImageSizeClamps`). Nil/zero-area → skip drawing, keep code (no-drop rule).
B2. Snapshot renderer (garnish): implement hook for `omniblocks.tableEmbed` (render bound `Tree` via existing `cmd/page-render` path offscreen) and `graphEmbedRenderer` (arranged `Graph`). Render at save time in `persistEditor` (`pages/files.go:597-615`); failure → code-only save, never a failed save. Pasted-image caveat (`pages/files.go:346-348`) stays: snapshots are writer-owned URLs (`word/media/imageN.png`), never store-backed.
B3. Reader recombine (glimmer): `docx_read.go:finish/blocksOf` coalesces `image-paragraph + Code_<known-fence>` adjacency into one `fenceEmbedRenderer` (attrs from code, image as cached preview). Lone image / lone code keep today's behavior. Live wins on open: garnish re-queries omni via existing `rebind()`/`Watch`, refreshes pixels; Word edits to PNG are overwritten next garnish save (document this).
B4. Tests: save→`docxParts` asserts drawing + code style both present; open asserts single fence embed (not image+code); hostile: image without code, code without image, unknown info — no panic, no loss (`TestDocxCover_HostileStructure` pattern).

## Track C — chunkable like markdown

C1. Export (garnish): new `DocToMarkdownForIndex(doc, {materialize bool})` = `Serialize` (GLFM, `flavor_markdown_serialize.go:fenceFor`) with option to expand live fences: omni-table → markdown table of current rows (header + N rows), graph/mermaid → fenced source verbatim. Default push uses materialized form (retrieval needs content, not just `query: table`); fence spec stays as first line for provenance.
C2. No server change: push as `source_type: markdown` via `search.index` (`cmd/webcorpus-sync/main.go:pusher_.push`). `MarkdownParser` (headings → sections, fence-aware) + `Chunkify`/`splitMarkdownSection` keep fences atomic, tables per-row with header repeat, 1500-char budget / 150 overlap (`pipeline/chunker.go`). Verify with one oversize table + one oversize fence: no chunk cuts inside a fence.
C3. Docs: note in `docs/kb/pages/configure-data/fence.md` that filter-opaque remainder (`fenceFilterRefs`/`fenceFilterJSON`) is preserved on save but only materialized rows are indexed.

## Test contract (per slice)

Glimmer: fence info/body save→open round-trip (incl. `c++`/`c#` sanitize, empty code, nil root per existing cover tests); paired image+code recombine; hostile XML no-panic. Garnish: `omnitable` Block round-trip with new keys; wizard opaque-preserve; `files_test.go` docx open/save with live gear; export materialize golden. Index: chunker fixture with fence/table over budget stays whole / per-row.

Order: omnitable model → glimmer wire+hook → garnish adapter+snapshot+export → docs. Cross-repo rule: land glimmer first, bump `replace` in garnish (`CLAUDE.md` CI note). Validate each edited package with `mci_design_validate` to 1.0 before presenting as done.
