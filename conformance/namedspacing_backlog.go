package conformance

// namedSpacingBacklog is the shrink-only map of files that still write a
// bare unit count where a named spacing role belongs (a layout gap or Gap
// field holding 1, 2 or 3 units, a render.Box side or Padding holding 2, 3,
// 4 or 6 units), as file → count of those sites, snapshotted from a scan
// of HEAD when the named-spacing rule landed.
//
// CheckNamedSpacing blocks bare unit counts in any file not listed here,
// and in a listed file whose count rose past its entry; at or under its
// entry it stays advisory — that file is pre-existing bare-count debt
// being migrated. A file leaves the map by naming its roles: the gap and
// inset jobs below already say which role each count means, so the fix is
// mechanical (tk.Space with the named GapUnit*/InsetUnit* role, or
// Space(1) where no role exists). Never add an entry. A count that fell is
// failed by TestNamedSpacingBacklogShrinkOnly, not logged: the map must
// match the tree exactly, so a migration prunes its entry in the same
// change.
//
// Keys are repo-relative with forward slashes: the exemption key of the
// file (RepoRoot="../garnish" yields "pages/designer_wiring.go",
// RepoRoot="../glimmer" yields "inputs/foo.go"). Tracked reference screens
// under cards/refscreens/ are scanned like any other code and listed by their
// exact counts below.
var namedSpacingBacklog = map[string]int{
	// cmd/widget-shots is a command-line screenshot harness; its one bare
	// Space(3) layout gap is listed exactly.
	"cmd/widget-shots/main.go": 1,
	// Reference screens (tracked reference material, scanned like any other
	// code): their .glimmer.go builders still write bare unit counts.
	"cards/refscreens/adminsettings/members.glimmer.go":      12,
	"cards/refscreens/adminsettings/org_settings.glimmer.go": 45,
	"cards/refscreens/crmrecord/crm_record.glimmer.go":       84,
	"cards/refscreens/hrprofile/hrprofile.glimmer.go":        59,
	"cards/refscreens/issuetracker/issue_board.glimmer.go":   18,
	"cards/refscreens/issuetracker/issue_detail.glimmer.go":  38,
	"cards/refscreens/mailinbox/mailinbox.glimmer.go":        22,
	"cards/refscreens/orders/orders.glimmer.go":              9,
	"cards/refscreens/paydash/paydash.glimmer.go":            81,
	"cards/refscreens/paydash/payments.glimmer.go":           6,
	"cards/refscreens/salesorder/sales_order.glimmer.go":     54,
	"cards/refscreens/tasklist/tasklist.glimmer.go":          19,
	"cards/domain_nodes_blob.go":                             4,
	"cards/domain_nodes_file.go":                             2,
	"cards/domain_nodes_series.go":                           2,
	"cards/fieldeditors.go":                                  2,
	"cards/font_card.go":                                     8,
	"cards/print_preview.go":                                 1,
	"cards/print_section.go":                                 1,
	"cards/review_panel.go":                                  1,
	"cards/staged.go":                                        1,
	"datetime/date_time_picker.go":                           1,
	"datetime/duration.go":                                   2,
	"editors/flavor_markdown.go":                             1,
	"files/file_explorer_edit.go":                            2,
	"inputs/button.go":                                       1,
	"inputs/buttonstyles.go":                                 10,
	"inputs/colorfield.go":                                   1,
	"inputs/condition.go":                                    1,
	"inputs/filter_editor.go":                                1,
	"inputs/menu_avatar_cell.go":                             1,
	"inputs/notificationlist.go":                             1,
	"inputs/ruleeditor_tree.go":                              1,
	"inputs/tree_layout.go":                                  1,
	"pages/bugs_shot.go":                                     1,
	"pages/color_ramp_shot.go":                               2,
	"pages/designer_wiring.go":                               21,
	"pages/inspector.go":                                     1,
	"pages/printing.go":                                      1,
	"pages/theme_page.go":                                    9,
	"pages/wiki_print.go":                                    1,
	"uml/card.go":                                            5,
	"widgets/canvas_chrome.go":                               5,
}
