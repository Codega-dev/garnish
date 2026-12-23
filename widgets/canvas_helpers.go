package widgets

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// SeedFromLive converts the typed slice returned by get(live) into a
// []interface{} of prop maps using the generated element codec for its GoType.
// Returns an empty slice when live is nil or the value isn't a convertible
// slice.
func SeedFromLive(live core.Widget, get func(core.Widget) any) []interface{} {
	if live == nil || get == nil {
		return []interface{}{}
	}
	v := get(live)
	if v == nil {
		return []interface{}{}
	}
	goType := widgetschema.GoTypeOf(v)
	if goType == "" {
		switch v.(type) {
		case []*inputs.TreeNode:
			goType = "[]*inputs.TreeNode"
		case []inputs.TreeColumn:
			goType = "[]inputs.TreeColumn"
		}
	}
	_, toMaps, ok := widgetschema.ElementCodec(goType)
	if !ok || toMaps == nil {
		return []interface{}{}
	}
	out := toMaps(v)
	if out == nil {
		out = []interface{}{}
	}
	return out
}

// ColumnPropMap returns the column map at treeNode.Props["Columns"][col],
// creating slots as needed so edits round-trip. ok=false only when col is
// negative or beyond the column slice's current length.
func ColumnPropMap(treeNode *models.NodeJSON, col int) (map[string]interface{}, bool) {
	if treeNode == nil || col < 0 {
		return nil, false
	}
	if treeNode.Props == nil {
		treeNode.Props = map[string]interface{}{}
	}
	rawCols, _ := treeNode.Props["Columns"].([]interface{})
	if col >= len(rawCols) {
		return nil, false
	}
	m, _ := rawCols[col].(map[string]interface{})
	if m == nil {
		m = map[string]interface{}{}
		rawCols[col] = m
		treeNode.Props["Columns"] = rawCols
	}
	return m, true
}
