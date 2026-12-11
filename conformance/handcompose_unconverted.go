package conformance

// handComposeUnconverted is the shrink-only map of consumer files that still
// compose children by hand (unmarked AddChild / InsertChild / RemoveChild
// outside a .glimmer.go), as file → count of those sites, snapshotted
// 2026-11-14 when the hand-compose rule widened to cards/.
//
// CheckHandCompose blocks unmarked composition in any file not listed here,
// and in a listed file whose count rose past its entry; at or under the
// entry it stays advisory. A file leaves the map by moving its composition
// into a .glimmer.go Build() (rows stamped through SetSource). Never add an
// entry. A count that fell is logged by TestHandComposeUnconvertedShrinkOnly,
// not failed, so conversions running in parallel need not all edit this file;
// prune fallen entries in one pass.
//
// Keys are repo-relative with forward slashes (RepoRoot="../garnish" yields
// "cards/design_board.go").
var handComposeUnconverted = map[string]int{
	// snapshotted 2026-11-27 when the scan widened to app/ UI packages.
	"app/omniblocks/embed.go":               6,
	"app/pagedesign/thumb.go":               1,
	"cards/glimmer_view.go":                 10,
	"cards/materialize.go":                  2,
	"cards/opaque_placeholder.go":           1,
	"cards/staged.go":                       2,
	"pages/beforeafter.go":                  9,
	"pages/configure_binding.go":            6,
	"pages/configure_data.go":               13,
	"pages/configure_data_fence.go":         1,
	"pages/configure_data_filter_clause.go": 7,
	"pages/configure_data_hierarchy.go":     19,
	"pages/data_source_picker.go":           3,
	"pages/designer_wiring.go":              15,
	"pages/designs.go":                      1,
	"pages/evidence.go":                     2,
	"pages/files.go":                        15,
	"pages/files_editor.go":                 3,
	"pages/filter_clause_list.go":           3,
	"pages/inspector.go":                    10,
	"pages/inspector_record.go":             7,
	"pages/inspector_tab_header.go":         15,
	"pages/inspector_treeshape.go":          14,
	"pages/main_page.go":                    1,
	"pages/new_page_dialog.go":              1,
	"pages/objectives.go":                   2,
	"pages/plugins.go":                      9,
	"pages/plugins_access.go":               4,
	"pages/preview.go":                      5,
	"pages/review.go":                       2,
	"pages/review_actions.go":               6,
	"pages/review_ask.go":                   4,
	"pages/review_claims.go":                3,
	"pages/review_coverage.go":              4,
	"pages/review_strata.go":                14,
	"pages/review_tabs.go":                  2,
	"pages/settings.go":                     3,
	"pages/shell_drawer.go":                 4,
	"pages/shell_search.go":                 2,
	"pages/shell_sidebar.go":                5,
	"pages/shell_topbar.go":                 3,
	"pages/slot_bind.go":                    2,
	"pages/theme_page.go":                   9,
	"pages/tickets.go":                      5,
	"pages/tickets_detail.go":               1,
	"pages/training.go":                     3,
	"pages/uml_filter.go":                   4,
	"pages/workflow.go":                     2,
	"pages/workflow_edgegroups.go":          1,
	"widgets/canvas_binding.go":             2,
	"widgets/colorramp.go":                  8,
}
