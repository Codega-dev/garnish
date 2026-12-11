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

// wireTabs moves the self-installed panes into their glimmer-declared
// slots below the header: coverage into the Labels page, the strata grid
// into the Holdout page. The tab
// strip, the pages, and every static control live in models.glimmer.go
// (edit the layout there); this only plugs the data-driven panes into
// their slots. Idempotent.
func (r *Models) wireTabs() {
	r.buildCoveragePane()
	r.buildStrataPane()
	r.styleLabelsStrataGrid()
	r.slotPane("models-coverage-slot", "review-coverage")
	r.slotPane("models-holdout", "review-strata")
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

// slotPane reparents one self-installed pane into its glimmer-declared
// slot, clearing the build-time hidden flag so IsVisible stays sane for
// callers that resolve panes directly. A pane already slotted stays put.
func (r *Models) slotPane(slotID, paneID string) {
	slotW := core.FindByID(r, slotID)
	slot, ok := slotW.(interface{ AddChild(core.Widget) })
	pane := core.FindByID(r, paneID)
	if !ok || pane == nil {
		return
	}
	if core.FindByID(slotW, paneID) != nil {
		return
	}
	r.RemoveChild(pane)
	pane.Base().SetVisible(true)
	slot.AddChild(pane)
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
