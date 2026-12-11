package pages

// pagesLiveBacklog is the shrink-only map for the live pages sweep
// (TestRegisteredPagesPassLivePageChecks): file name
// (models.glimmer.go) to rule to count.
//
// Seeded once from the first run of the sweep below on the day the sweep
// was added. Never add or raise an entry. A page leaves it by being fixed:
// when a count falls, lower or delete the entry.
var pagesLiveBacklog = map[string]map[string]int{
	"files_editor.glimmer.go": {
		"clipping":          1,
		"redundant-nesting": 1,
	},
	"gpu_queue.glimmer.go":  {"clipping": 1},
	"main_page.glimmer.go":  {"redundant-nesting": 1},
	"models.glimmer.go":     {"unbound-view": 2},
	"settings.glimmer.go":   {"redundant-nesting": 1},
	"theme_page.glimmer.go": {"text-contrast": 13},
	"tickets.glimmer.go":    {"unbound-view": 2},
	"training.glimmer.go": {
		"empty-container":     2,
		"icon-button-tooltip": 1,
	},
	"wiki.glimmer.go": {"unbound-view": 1},
	"workflow.glimmer.go": {
		"clipping":            1,
		"icon-button-tooltip": 1,
	},
}
