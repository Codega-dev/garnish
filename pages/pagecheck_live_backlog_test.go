package pages

// pagesLiveBacklog is the shrink-only map for the live pages sweep
// (TestRegisteredPagesPassLivePageChecks): file name
// (models.glimmer.go) to rule to count.
//
// Seeded once from the first run of the sweep below on the day the sweep
// was added. Never add or raise an entry. The map is exact: a page whose
// count falls fails until the entry is lowered or deleted.
var pagesLiveBacklog = map[string]map[string]int{
	"files_editor.glimmer.go": {
		"clipping":          1,
		"redundant-nesting": 1,
	},
	"gpu_queue.glimmer.go":  {"clipping": 1},
	"models.glimmer.go":     {"unbound-view": 2},
	"settings.glimmer.go":   {"redundant-nesting": 1},
	"theme_page.glimmer.go": {"text-contrast": 13},
	"training.glimmer.go": {
		"empty-container":     1,
		"icon-button-tooltip": 1,
	},
	"wiki.glimmer.go":     {"unbound-view": 1},
	"workflow.glimmer.go": {"icon-button-tooltip": 1},
}
