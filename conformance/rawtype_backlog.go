package conformance

// rawTypeBacklog is the shrink-only map of files that still pin raw type
// values (constant arguments to SetFontSizeRem/SetFontSizePx/SetFontWeight,
// constant FontSize/Weight/EmPx elements of a TextAttr literal, or a call to
// a scaled-text API), as file → count of those sites. Every remaining entry
// is a constant weight: every size now reads a role (the dialog title reads
// Title, the font card's chrome reads Label/Overline/Caption), and a Strong
// role exists at Body size; the entries left are other weights or sizes.
//
// CheckRawType keeps a file's findings Advisory while their count is at or
// under its entry; findings in a file with no entry, or beyond its entry,
// are re-stamped Blocking. TestRawTypeBacklogShrinkOnly (in rawtype_test.go)
// logs entries whose count fell so they get pruned, and fails on an entry
// whose file no longer exists. Never add an entry.
//
// What makes the rule fully Blocking is the owner landing a bold role: then
// the executor of that work converts these sites to Typography and deletes
// this map and the escalation.
var rawTypeBacklog = map[string]int{
	// constant weights: the type scale has no bold role at these sizes (owner
	// decision). Four sites: the overline preview's 600 (styleOverlineRole),
	// and the header name (600), pill (600) and badge (500) weights. The last
	// three used to hide behind a wire-config ignore whose reason named
	// raw-type; once a directive counted only the rule it names, they surfaced
	// as the raw-type debt they always were.
	"cards/font_card.go": 4,
	// constant weights: the type scale has no bold role at these sizes. A group
	// header pinned 600.
	"pages/theme_page.go": 1,
}
