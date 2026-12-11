package pages

import "github.com/ricochet2200/glimmer/core"

// DataBrowser is the rail's Data destination: a tab view whose first tab,
// Tables, opens any table the caller can read with no per-table design work.
// Later plans add tabs beside Tables, which is why the tab view exists now.
//
// **invariant:** the page owns no data of its own; each tab is a self-loading
// page that fetches nothing until it first appears.
type DataBrowser struct {
	*core.BaseWidget
}

// NewDataBrowser builds the Data destination.
func NewDataBrowser() *DataBrowser {
	page := &DataBrowser{BaseWidget: core.NewBaseWidget("data-browser")}
	page.Hints.StretchH, page.Hints.StretchV = 1, 1
	page.Build()
	return page
}
