package conformance

// handComposeFindingsBacklogPrefix stamps the escalation: a finding in a
// file with no findings-backlog entry, or past that file's entry, is
// blocking.
const handComposeFindingsBacklogPrefix = "above the hand-compose findings backlog (do not add; declare the child in Build() or stamp rows through SetSource) - "

// handComposeBacklog is the shrink-only map of the remaining
// `// hand-compose: dynamic <reason> YYYY-MM-DD` markers, as file →
// count of dated dynamic markers in that file. Only the genuinely
// dynamic kind is a real exemption — programmatic widgets and pages
// with no `.glimmer.go` by design, the step body mounted by the shell,
// stamped row templates — and that count must only fall.
//
// The test (TestHandComposeBacklogShrinkOnly in handcompose_test.go)
// fails if a file's count rises or a file appears that is not listed,
// and passes (with a note to remove the entry) if a count falls.
// Never add an entry: convert the site instead (stamp the rows through
// SetSource; declare the structure in Build).
//
// Keys are repo-relative with forward slashes, matching the exemption
// key style (e.g. RepoRoot="../garnish" yields "widgets/canvas.go").
var handComposeBacklog = map[string]int{
	// Stamped row template, one instance per list item.
	"cards/fieldeditors.go": 2,
	// Programmatic pager widget with no .glimmer.go by design.
	"cards/print_preview.go": 5,
	// Pure-Go help page with no .glimmer.go by design.
	"pages/printing.go": 5,
	// Programmatic toolbar buttons, installed once by whoever arrives first.
	"pages/wiki_drafts.go":  1,
	"pages/wiki_history.go": 1,
	// Print-dedicated composition plus the programmatic toolbar button.
	"pages/wiki_print.go": 2,
	// Programmatic toolbar (bar, status label, save button), installed once.
	"pages/wiki_save.go": 3,
	// Dynamic shot fixture in cmd/ (the widget-shots harness), no .glimmer.go.
	"cmd/widget-shots/shots_table.go": 1,
}

// handComposeFindingsBacklog is the exact per-file count of unmarked
// composition findings surfaced when hand-compose widened from three
// hard-coded method names to glimmer's whole child-attaching API (and
// stopped whole-file exempting *_shot.go scenes). It is the temporary
// baseline for sites that existed before the widening; the rule treats a
// file's findings within its entry as Advisory and everything in a file
// with no entry, or past its entry, as Blocking. Never add or raise an
// entry: convert the site instead.
//
// TestHandComposeFindingsBacklogExact fails on a finding in an unlisted
// file, on an entry that is stale (its file no longer has findings), and
// on an entry that is too high (its count exceeds the actual findings).
var handComposeFindingsBacklog = map[string]int{
	// cmd/ tools added to the scan roots (Epic 1134.3): the CPU page/PDF
	// renderers and the widget-shots harness compose widget trees from document
	// data or build screenshot fixtures.
	"cmd/page-render/main.go":           1,
	"cmd/print-pdf/main.go":             1,
	"cmd/widget-shots/main.go":          19,
	"cmd/widget-shots/shots_table.go":   3,
	"app/omniblocks/embed.go":           2,
	"app/pagedesign/thumb.go":           1,
	"docpage/page.go":                   5, // moved with the code from pages/files.go (1) and pages/unsaved.go (4)
	"cards/bind_source_panel.go":        1,
	"cards/chat_tabs_panel.go":          6,
	"cards/design_board.go":             2,
	"cards/domain_nodes_blob.go":        3,
	"cards/domain_nodes_file.go":        1,
	"cards/domain_nodes_series.go":      3,
	"cards/fieldeditors.go":             1,
	"cards/file_browser.go":             2,
	"cards/glimmer_view.go":             7,
	"cards/handler_picker_shot.go":      2, // *_shot.go scene, no longer whole-file exempt
	"cards/inspector_sections.go":       1,
	"cards/options_form.go":             2,
	"cards/page_design.go":              3,
	"cards/page_design_annotator.go":    1,
	"cards/review_panel.go":             3,
	"cards/staged.go":                   2,
	"cards/ticket_chat_panel.go":        1,
	"cards/ticket_runs_panel.go":        2,
	"cards/validation_chips.go":         1,
	"pages/access_requests.go":          1,
	"pages/beforeafter.go":              2,
	"pages/board_ticket.go":             1,
	"pages/bugs_shot.go":                37, // runtime bug-evidence compositor, no longer whole-file exempt
	"pages/color_ramp_shot.go":          4,  // *_shot.go scene, no longer whole-file exempt
	"pages/command_palette.go":          1,
	"pages/configure_binding.go":        3,
	"pages/configure_data.go":           5,
	"pages/configure_data_fence.go":     2,
	"pages/configure_data_hierarchy.go": 1,
	"pages/configure_data_modal.go":     2,
	"pages/configure_data_schema.go":    9,
	"pages/designer.go":                 1,
	"pages/designer_wiring.go":          1,
	"pages/gpu_queue.go":                1,
	"pages/groups.glimmer.go":           6, // .glimmer.go helpers outside Build/bindData
	"pages/inspector.go":                1,
	"pages/inspector_tab_header.go":     1,
	"pages/new_page.go":                 1,
	"pages/new_page_dialog.go":          2,
	"pages/plugins.go":                  15,
	"pages/plugins_access.go":           4,
	"pages/plugins_schema.go":           3,
	"pages/preview.go":                  1,
	"pages/project_open.go":             4,
	"pages/project_switch.go":           4,
	"pages/review_actions.go":           2,
	"pages/review_mutants.go":           3,
	"pages/review_text.go":              1,
	"pages/tickets.glimmer.go":          1, // .glimmer.go helper outside Build/bindData
	"pages/tickets.go":                  1,
	"pages/tree_strata_shot.go":         1, // *_shot.go scene, no longer whole-file exempt
	"pages/typography_cards_shot.go":    1, // *_shot.go scene, no longer whole-file exempt
	"pages/uml.go":                      6,
	"pages/uml_filter.go":               2,
	"pages/uml_palette.go":              1,
	"pages/unsaved.go":                  8,
	"pages/wiki_drafts.go":              1,
	"pages/wiki_history.go":             1,
	"pages/wizard_shell.go":             2,
	"pages/workflow_edgegroups.go":      1,
	"widgets/canvas_hooks.go":           1,
}
