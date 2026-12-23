package conformance

// wireConfigBacklog is the shrink-only map of consumer files that still set
// constant widget configuration from construction-time Go code instead of
// declaring it in the designer-owned .glimmer.go Build(), as file → count
// of those sites, snapshotted when the wire-config rule landed.
//
// CheckWireConfig blocks constant configuration in any file not listed
// here, and in a listed file whose count rose past its entry; at or under
// the entry it stays advisory — that is pre-existing debt being converted.
// A file leaves the map by moving its configuration into a .glimmer.go
// Build() (a setter the catalog does not model is carried verbatim, so the
// catalog gap becomes visible instead of hiding in wire()). Never add an
// entry. A count that fell is logged by
// TestWireConfigBacklogShrinkOnly, not failed, so conversions running in
// parallel need not all edit the shared map; prune fallen entries in one
// pass.
//
// Keys are repo-relative with forward slashes (RepoRoot="../garnish" yields
// "cards/foo.go"). Tracked reference screens under cards/refscreens/ are
// scanned like any other code and listed by their exact counts below.
var wireConfigBacklog = map[string]int{
	"cards/refscreens/adminsettings/members.go": 1,
	"cards/access_request.go":                   5,
	"cards/bind_filter_panel.go":                5,
	"cards/bind_row.go":                         7,
	"cards/bind_source_panel.go":                2,
	"cards/column_display_form.go":              3,
	"cards/design_board.go":                     12,
	"cards/gpu_rule_form.go":                    6,
	"cards/inspector.go":                        9,
	"cards/options_form.go":                     4,
	"cards/page_design.go":                      15,
	"cards/review_panel.go":                     2,
	"cards/variants.go":                         1,
	"cards/workflow_state_card.go":              12,
	"pages/auth.go":                             1,
	"pages/board.go":                            1,
	"pages/models_labels.go":                    7,
	"pages/new_page_dialog.go":                  2,
	"pages/plugins.go":                          3,
	"pages/project_dialog.go":                   4,
	"pages/saved_views.go":                      1,
	"pages/settings.go":                         2,
	"pages/training.go":                         3,
	"pages/uml.go":                              2,
	"pages/wiki.go":                             1,
	"pages/workflow.go":                         2,
}
