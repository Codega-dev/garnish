package widgets

import (
	"context"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/inputs"
)

// columnFilterPreview supplies a data-bound table's column-filter funnel with the
// same value-picker options the generated app will show — the designer's WYSIWYG
// preview. Options come from gqlsource.SpecsFromDataset (the same derivation the
// codegen emits), warmed against omni in the background; a column over the cap or
// not yet warmed returns nil → the funnel keeps its free-text field. Installed as
// Tree.Designer.ColumnFilterOptionsFor in installListHooks.
func (c *Canvas) columnFilterPreview(nodeID string, col int) []inputs.ComboOption {
	co := c.columnOptionsForPreview(nodeID)
	if co == nil || co.Overflow(col) {
		return nil
	}
	opts := co.FilterOptions(col)
	out := make([]inputs.ComboOption, len(opts))
	for i, o := range opts {
		out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
	}
	return out
}

// columnOptionsForPreview returns the cached ColumnOptions for nodeID's dataset,
// building it (and background-warming relation/distinct columns when a server is
// configured) on first use. Returns nil (cached) when the node has no dataset or
// no column has an option source.
func (c *Canvas) columnOptionsForPreview(nodeID string) *gqlsource.ColumnOptions {
	if c.colOptionsPreview == nil {
		c.colOptionsPreview = map[string]*gqlsource.ColumnOptions{}
	}
	if co, ok := c.colOptionsPreview[nodeID]; ok {
		return co
	}
	ds := c.datasetForNode(nodeID)
	if ds == nil {
		c.colOptionsPreview[nodeID] = nil
		return nil
	}
	specs := gqlsource.SpecsFromDataset(*ds)
	if len(specs) == 0 {
		c.colOptionsPreview[nodeID] = nil
		return nil
	}
	cfg := appsettings.Load()
	co := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, specs)
	c.colOptionsPreview[nodeID] = co
	// Enum options come from the schema (served synchronously, no fetch);
	// relation/distinct need omni, so only warm them when a server is configured.
	if cfg.ServerURL != "" {
		go co.Prefetch(context.Background())
	}
	return co
}

// invalidateColumnOptionsPreview drops nodeID's cached preview so the next
// funnel-open rebuilds it from the (re-bound) dataset.
func (c *Canvas) invalidateColumnOptionsPreview(nodeID string) {
	delete(c.colOptionsPreview, nodeID)
}
