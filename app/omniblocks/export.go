package omniblocks

import (
	"strings"

	"example.com/omnitable"
)

// MaterializeForIndex expands a GLFM markdown document's omni-table
// fences into static markdown for the search index. Chunking happens
// once, server-side (omni's pipeline.Chunkify over source_type markdown,
// which keeps fences atomic and splits tables per-row with the header
// repeated) — so a .docx/.gdoc editor buffer must be normalized before
// pushing: ed.Source() to markdown, then this, then search.index.
//
// render supplies the rows for one parsed block (live query, cached
// snapshot, or canned test data); omnitable.Materialize replaces each
// block with render's markdown. Blocks that fail to parse or render
// become visible "> ⚠" notes rather than vanishing, so the index never
// silently claims a document says nothing where a table belongs. A
// document with no fences returns unchanged.
//
// The fence spec itself is not indexed — only its materialized rows —
// because retrieval needs content ("which docs mention X"), not the
// query that produced it. Re-push on data change: the index holds a
// snapshot, not a live view.
func MaterializeForIndex(doc string, render func(omnitable.Block) (string, error)) string {
	if !strings.Contains(doc, "```"+omnitable.Fence) {
		return doc
	}
	return omnitable.Materialize(doc, render)
}
