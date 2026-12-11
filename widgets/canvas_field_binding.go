package widgets

import (
	"sort"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// CellFieldOption is one bindable field a data-bound table's column can show:
// the GraphQL field name and the Go scalar type it carries (so the column
// kebab can offer only the cell widgets that render that type). The host
// builds these from the project schema — see designer_wiring's wiring of
// Canvas.CellFieldOptions.
type CellFieldOption struct {
	Name   string
	GoType string
	// FilterSource, when non-nil, is the value-picker spec for this field's
	// column filter (enum values / related table). The host derives it from the
	// schema; setColumnField copies it onto the bound ColumnBinding so the
	// generated funnel offers a dropdown. nil → the column filters as free text.
	FilterSource *models.ColumnFilterSource
}

// datasetForNode returns a pointer to the dataset whose Target is nodeID, or
// nil when the node isn't bound to a query. The pointer is into c.doc.Datasets
// so callers mutate the stored dataset (e.g. its Columns) in place.
func (c *Canvas) datasetForNode(nodeID string) *models.Dataset {
	if c.doc == nil {
		return nil
	}
	for i := range c.doc.Datasets {
		if c.doc.Datasets[i].Target == nodeID {
			return &c.doc.Datasets[i]
		}
	}
	return nil
}

// fieldOptionsFor returns the bindable fields for nodeID via the host hook, or
// nil when the node has no dataset / the host supplied no resolver.
func (c *Canvas) fieldOptionsFor(nodeID string) []CellFieldOption {
	if c.CellFieldOptions == nil {
		return nil
	}
	return c.CellFieldOptions(nodeID)
}

// boundField returns the field bound to column col of nodeID (Columns[col].Field),
// or "" when the column is unbound or the node has no dataset.
func (c *Canvas) boundField(nodeID string, col int) string {
	ds := c.datasetForNode(nodeID)
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return ""
	}
	return ds.Columns[col].Field
}

// compatibleCellTypes returns the catalog cell widgets that can render goType —
// the entries whose DisplayTypes contains it — sorted for a stable menu.
func (c *Canvas) compatibleCellTypes(goType string) []string {
	if c.registry == nil {
		return nil
	}
	var out []string
	for _, t := range c.registry.Types() {
		if e := c.registry.Get(t); e != nil && c.cellTypeRenders(e.Type, goType) {
			out = append(out, e.Type)
		}
	}
	sort.Strings(out)
	return out
}

// cellTypeRenders reports whether the cell widget typeName can render goType
// (its catalog DisplayTypes contains it). An empty typeName always renders —
// no cell type is always valid.
func (c *Canvas) cellTypeRenders(typeName, goType string) bool {
	if typeName == "" {
		return true
	}
	e := c.registry.Get(typeName)
	if e == nil {
		return false
	}
	for _, dt := range e.DisplayTypes {
		if dt == goType {
			return true
		}
	}
	return false
}

// columnFieldMenuItems returns the "show field X" choices for column col's
// kebab when nodeID is data-bound, each checked when it's the column's current
// binding. Empty when the node has no bindable fields.
func (c *Canvas) columnFieldMenuItems(nodeID string, col int) []menus.MenuItem {
	opts := c.fieldOptionsFor(nodeID)
	if len(opts) == 0 {
		return nil
	}
	cur := c.boundField(nodeID, col)
	items := make([]menus.MenuItem, 0, len(opts))
	for _, opt := range opts {
		opt := opt
		icon := ""
		if opt.Name == cur {
			icon = theme.IconCheck
		}
		items = append(items, menus.MenuItem{
			Label:    opt.Name,
			IconName: icon,
			OnClick:  func() { c.setColumnField(nodeID, col, opt.Name) },
		})
	}
	return items
}

// setColumnField binds column col of nodeID to field — storing it in the
// dataset's Columns, index-aligned with the widget's columns — and clears the
// column's cell type when the new field's type can't be rendered by it, so the
// kebab re-offers only compatible cell types. Persists via the mutate chain.
func (c *Canvas) setColumnField(nodeID string, col int, field string) {
	ds := c.datasetForNode(nodeID)
	if ds == nil || col < 0 {
		return
	}
	pre := c.doc.Clone()
	for len(ds.Columns) <= col {
		ds.Columns = append(ds.Columns, models.ColumnBinding{})
	}
	ds.Columns[col].Field = field

	goType := ""
	ds.Columns[col].FilterSource = nil
	for _, opt := range c.fieldOptionsFor(nodeID) {
		if opt.Name == field {
			goType = opt.GoType
			ds.Columns[col].FilterSource = opt.FilterSource
			break
		}
	}
	// The column's options changed → drop the cached funnel preview so it rebuilds.
	c.invalidateColumnOptionsPreview(nodeID)
	if cn := c.FindCanvasNode(nodeID); cn != nil {
		if tt := underlyingTree(cn.Widget); tt != nil {
			cols := tt.Columns()
			if col < len(cols) && !c.cellTypeRenders(cols[col].CellType, goType) {
				cols[col].CellType = ""
				tt.SetColumns(cols)
				c.syncTreeColumnsToPropsNoUndo(nodeID)
			}
		}
	}
	c.RecordSnapshot(pre)
	c.FireMutate()
	c.Repaint()
}
