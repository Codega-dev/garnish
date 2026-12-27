package conformance

// handWiringBacklog is the shrink-only map of consumer files that still wire
// signals by hand (Subscribe<Signal> outside a .glimmer.go), as file -> count
// of those sites, snapshotted when the hand-wiring rule widened to cards/.
//
// CheckHandWiring keeps findings at or under a listed file's count Advisory
// (pre-existing debt being converted) and re-stamps any finding in an
// unlisted file, or past its count, Blocking: new code wires in the
// .glimmer.go from the start. Never add an entry. A file leaves the map by
// moving its subscriptions into wires (a handler method connected in Build()).
//
// Every entry is pre-existing debt with the same fix: convert by moving the
// handler into a page method and connecting it as a wire in Build().
//
// Tracked reference screens under cards/refscreens/ are scanned like any other
// code; they currently have no hand-wiring sites, so they are not listed here.
//
// Keys are repo-relative with forward slashes (RepoRoot="../garnish" yields
// "cards/design_board.go").
var handWiringBacklog = map[string]int{
	// docpage/ - moved with the code from pages/files.go and pages/unsaved.go.
	"docpage/page.go": 7,
	// cards/ - designer-visible UI, same as pages/ (66 files).
	"cards/annotation_note.go":             3,
	"cards/background_selector.go":         5,
	"cards/bind_filter_panel.go":           6,
	"cards/bind_row.go":                    1,
	"cards/bind_source_panel.go":           4,
	"cards/board_bind_panel.go":            2,
	"cards/board_moves_panel.go":           2,
	"cards/buttongroup_bind_panel.go":      1,
	"cards/chart_bind_panel.go":            2,
	"cards/chat_tickets.go":                1,
	"cards/column_display_form.go":         15,
	"cards/column_schema_form.go":          7,
	"cards/condition_cells.go":             5,
	"cards/condition_fields_panel.go":      1,
	"cards/design_board.go":                10,
	"cards/diagram_bind_panel.go":          1,
	"cards/domain_nodes.go":                5,
	"cards/domain_nodes_blob.go":           6,
	"cards/domain_nodes_field_row.go":      8,
	"cards/domain_nodes_file.go":           3,
	"cards/domain_nodes_series.go":         6,
	"cards/domain_nodes_subscriber_row.go": 4,
	"cards/field_conditions.go":            4,
	"cards/fieldeditors.go":                8,
	"cards/file_browser.go":                5,
	"cards/font_card.go":                   3,
	"cards/glimmer_view.go":                9,
	"cards/gpu_rule_form.go":               2,
	"cards/graph_bind_panel.go":            3,
	"cards/handler_picker.go":              1,
	"cards/icon_field.go":                  1,
	"cards/inspector.go":                   5,
	"cards/inspector_sharefooter.go":       2,
	"cards/notifications_bind_panel.go":    1,
	"cards/objective_card.go":              1,
	"cards/options_form.go":                4,
	"cards/page_design.go":                 12,
	"cards/pluginconfig.go":                1,
	"cards/print_preview.go":               2,
	"cards/print_section.go":               1,
	"cards/review_panel.go":                3,
	"cards/signal_binder.go":               2,
	"cards/stepper_steps_panel.go":         1,
	"cards/table_card.go":                  3,
	"cards/ticket_chat_panel.go":           6,
	"cards/ticket_discussion.go":           8,
	"cards/ticket_runs_panel.go":           4,
	"cards/training_adopting.go":           1,
	"cards/training_holdout.go":            1,
	"cards/training_misfits.go":            1,
	"cards/training_spec.go":               2,
	"cards/training_training.go":           1,
	"cards/variants.go":                    5,
	"cards/variants_editcells.go":          1,
	"cards/workflow_state_card.go":         3,
	// pages/ - the rule's original scope (64 files).
	"pages/board.go":                        2,
	"pages/chat_factory.go":                 1,
	"pages/command_palette.go":              3,
	"pages/configure_binding.go":            3,
	"pages/configure_data.go":               14,
	"pages/configure_data_fence.go":         3,
	"pages/configure_data_filter_clause.go": 9,
	"pages/configure_data_hierarchy.go":     11,
	"pages/configure_data_modal.go":         1,
	"pages/configure_data_schema.go":        9,
	"pages/data_source_picker.go":           4,
	"pages/designer_rename.go":              1,
	"pages/designer_wiring.go":              7,
	"pages/gpu_queue.go":                    8,
	"pages/groups.go":                       2,
	"pages/inspector.go":                    9,
	"pages/inspector_datasource.go":         1,
	"pages/inspector_record.go":             5,
	"pages/inspector_tab_header.go":         2,
	"pages/inspector_treeshape.go":          1,
	"pages/main_page.go":                    6,
	"pages/models_runs.go":                  4,
	"pages/new_page_dialog.go":              9,
	"pages/plugins.go":                      3,
	"pages/plugins_access.go":               3,
	"pages/project_dialog.go":               7,
	"pages/project_switch.go":               1,
	"pages/review.go":                       13,
	"pages/review_actions.go":               1,
	"pages/review_claims.go":                3,

	"pages/review_strata.go":   4,
	"pages/review_tabs.go":     1,
	"pages/saved_views.go":     3,
	"pages/settings.go":        4,
	"pages/slot_bind.go":       1,
	"pages/table_browser.go":   2,
	"pages/template_picker.go": 1,
	"pages/theme_page.go":      22,
	"pages/tickets.go":         1,
	"pages/tickets_detail.go":  1,
	"pages/training.go":        11,
	"pages/uml.go":             4,
	"pages/uml_filter.go":      1,
	"pages/uml_palette.go":     5,
	"pages/uml_pins.go":        1,
	"pages/unsaved.go":         1,
	"pages/wiki.go":            1,
	"pages/wizard_host.go":     1,
	"pages/wizard_shell.go":    2,
	"pages/workflow.go":        3,
}
