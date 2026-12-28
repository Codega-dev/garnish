package pagecheck

// undeclaredBacklog is the shrink-only map of undeclared-running finding
// counts by repo-relative file with forward slashes (e.g.
// "cards/workflow_state_card.glimmer.go"), matching the sweepRel style the
// sweep reports in. It is kept apart from parityBacklog: preview-parity
// judges widgets in both trees, undeclared-running judges what the running
// tree has that the file does not declare. The test
// (TestRegisteredCardsMatchTheirPreview in parity_sweep_test.go) fails if a
// file's count rises or a finding appears that is not listed, fails if a
// count falls (lower the entry), and fails for an entry whose file no
// longer exists. Never add or raise an entry: declare the widget in the
// file instead. An entry shrinks when the widget is declared in the file —
// lower or delete it when the count falls.
//
// Seeded from a real run of
//
//	go test ./conformance/pagecheck -run TestRegisteredCardsMatchTheirPreview
//
// (56 files scanned, 42 findings over 13 files).
var undeclaredBacklog = map[string]map[string]int{
	"cards/access_request.glimmer.go":          {"undeclared-running": 6},
	"cards/bind_filter_panel.glimmer.go":       {"undeclared-running": 3},
	"cards/design_board_view.glimmer.go":       {"undeclared-running": 4},
	"cards/inspector.glimmer.go":               {"undeclared-running": 6},
	"cards/inspector_tab_badge_row.glimmer.go": {"undeclared-running": 1},
	"cards/page_design_view.glimmer.go":        {"undeclared-running": 4},
	"cards/plugin_permissions.glimmer.go":      {"undeclared-running": 1},
	"cards/review_panel.glimmer.go":            {"undeclared-running": 2},
	"cards/training_adopting.glimmer.go":       {"undeclared-running": 1},
	"cards/training_generating.glimmer.go":     {"undeclared-running": 6},
	"cards/training_spec.glimmer.go":           {"undeclared-running": 1},
	"cards/training_training.glimmer.go":       {"undeclared-running": 1},
	"cards/workflow_state_panel.glimmer.go":    {"undeclared-running": 6},
}
