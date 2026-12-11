//go:build shots

package pages

import (
	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
)

// ReviewStrataShot renders the Review page's Strata pane (operator × lens
// grid with floor/ceiling banding) with static fixture data in place of the
// live adjudication fetch — the same figures the pane shows once loaded,
// without needing a server. It exercises the real pane path (buildStrataPane
// + renderStrata), so the snapshot cannot drift from what the app renders:
// a regression here means the pane's chrome or cell contract changed.
func ReviewStrataShot() core.Widget {
	r := NewModels()
	r.buildStrataPane()
	rep := adjudication.Strata{
		Ops: []string{"contrast", "asym-spacing", "token-misuse"}, Lenses: []string{"contrast", "layout", "tokens"},
		Cells: map[string]map[string]adjudication.StrataCell{
			"contrast":     {"contrast": {N: 75}, "layout": {N: 4}, "tokens": {N: 1}},
			"asym-spacing": {"contrast": {N: 4}, "layout": {N: 8}, "tokens": {N: 0}},
			"token-misuse": {"contrast": {N: 11}, "layout": {N: 3}, "tokens": {N: 400}},
		},
		// One of every band across the nine cells: 1 empty, 6 under,
		// 1 in band, 1 over — so the shot instantiates each treatment.
		Empty: 1, Under: 6, InBand: 1, Over: 1,
		Micro: 0.914, Macro: 0.81, Gap: 0.105,
	}
	r.renderStrata(rep, 30, 300)
	pane, ok := core.FindByID(r, "review-strata").(core.Widget)
	if !ok {
		return r
	}
	pane.Base().SetVisible(true)
	return pane
}
