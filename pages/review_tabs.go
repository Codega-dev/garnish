package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Models page mirrors the model-training loop in four views — Labels
// (the datasets under training: per-strata counts plus coverage tables),
// Runs (the architecture catalog and the training staging row; the GPU
// queue has its own page), Holdout (the per-model strata figures), and
// Review (the adjudication queue that judges one row at a time).
// The views live in a TabView below the header; each tab owns its page
// and the TabView shows exactly one.
//
// **invariant:** setView is the only path that changes the active tab —
// a view switch goes through TabView.Select so the strip and the content
// can never disagree.
const (
	modelsViewLabels  = "labels"
	modelsViewRuns    = "runs"
	modelsViewHoldout = "holdout"
	modelsViewReview  = "review"
)

// modelsTabOrder is the strip order. Indices back setView/onTabChanged
// so a tab click and a programmatic switch resolve to the same view.
var modelsTabOrder = []string{
	modelsViewLabels,
	modelsViewRuns,
	modelsViewHoldout,
	modelsViewReview,
}

func modelsTabIndex(view string) int {
	for i, v := range modelsTabOrder {
		if v == view {
			return i
		}
	}
	return 0
}

// wireTabs wires the strata pane, styles the labels grid, and subscribes
// the tab strip. The panes are declared in models.glimmer.go. Idempotent.
func (r *Models) wireTabs() {
	r.buildStrataPane()
	r.styleLabelsStrataGrid()
	if !r.tabsWired {
		r.tabsWired = true
		if tv, ok := core.FindByID(r, "review-tabs").(*inputs.TabView); ok {
			tv.SubscribeTabChanged(func(idx int) {
				if idx < 0 || idx >= len(modelsTabOrder) {
					return
				}
				if view := modelsTabOrder[idx]; view != r.view {
					r.setView(view)
				}
			})
		}
	}
	r.setView(modelsViewLabels)
}

// setView activates one tab and loads its data. Labels loads the queue
// through the normal path plus the coverage tables; Runs loads the
// architecture catalog; Holdout loads the strata grid; Review shows the
// adjudication queue and needs no fetch.
func (r *Models) setView(view string) {
	r.view = view
	if tv, ok := core.FindByID(r, "review-tabs").(*inputs.TabView); ok {
		tv.Select(modelsTabIndex(view))
	}
	switch view {
	case modelsViewLabels:
		r.renderDatasetDesc()
		r.loadCoverage()
	case modelsViewRuns:
		r.loadArchCatalog()
	case modelsViewHoldout:
		r.loadStrata()
	case modelsViewReview:
	}
}
