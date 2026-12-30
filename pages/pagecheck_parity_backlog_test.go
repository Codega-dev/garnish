package pages

// pagesParityBacklog is the shrink-only map of preview-parity finding counts
// by repo-relative file with forward slashes (e.g.
// "pages/access_people.glimmer.go") for the pages parity sweep
// (TestRegisteredPagesMatchTheirPreview in pagecheck_parity_test.go), keyed
// by file to count under the preview-parity rule. The test fails if a count
// rises, a finding appears in an unlisted file, a count falls, or an entry's
// file is gone. Never add or raise an entry: fix the file instead. An entry
// shrinks when the file is fixed — lower or delete it when the count falls.
//
// Seeded once from the first run of the pages parity sweep, because pages
// have never been compared with their files before. It may only shrink.
var pagesParityBacklog = map[string]map[string]int{
	"board.glimmer.go":      {"preview-parity": 4},
	"plugins.glimmer.go":    {"preview-parity": 1},
	"theme_page.glimmer.go": {"preview-parity": 33},
	"training.glimmer.go":   {"preview-parity": 8},
}

// pagesUndeclaredBacklog is the shrink-only map of undeclared-running
// finding counts by repo-relative file with forward slashes (e.g.
// "pages/access_people.glimmer.go") for the pages parity sweep
// (TestRegisteredPagesMatchTheirPreview in pagecheck_parity_test.go), keyed
// by file to count under the undeclared-running rule. The test fails if a
// count rises, a finding appears in an unlisted file, a count falls, or an
// entry's file is gone. Never add or raise an entry: declare the widget in
// the file instead. An entry shrinks when the widget is declared — lower or
// delete it when the count falls.
//
// Seeded once from the first run of the pages parity sweep, because pages
// have never been compared with their files before. It may only shrink.
//
// The main_page entry was reseeded after the undeclared-running check
// stopped walking below nested registered widgets: its first seed counted
// the internals of every page the main shell hosts, which is not the same
// on every run. Its count now covers only the shell's own undeclared
// widgets.
var pagesUndeclaredBacklog = map[string]map[string]int{
	"access_people.glimmer.go":      {"undeclared-running": 1},
	"access_person.glimmer.go":      {"undeclared-running": 2},
	"access_requests.glimmer.go":    {"undeclared-running": 1},
	"access_role_editor.glimmer.go": {"undeclared-running": 8},
	"access_roles.glimmer.go":       {"undeclared-running": 1},
	"configure_binding.glimmer.go":  {"undeclared-running": 51},
	"data_source_picker.glimmer.go": {"undeclared-running": 4},
	"designer.glimmer.go":           {"undeclared-running": 4},
	"gpu_queue.glimmer.go":          {"undeclared-running": 20},
	"main_page.glimmer.go":          {"undeclared-running": 44},
	"new_page_dialog.glimmer.go":    {"undeclared-running": 70},
	"settings.glimmer.go":           {"undeclared-running": 2},
	"training.glimmer.go":           {"undeclared-running": 6},
	"uml.glimmer.go":                {"undeclared-running": 1},
	"workflow.glimmer.go":           {"undeclared-running": 11},
}
