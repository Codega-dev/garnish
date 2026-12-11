package views

import (
	"example.com/garnish/app/models"
)

// LiveWidgetType names the served-doc node a renderer stages a live
// widget into: one interactive catalog-default instance of the component
// the row names, so the reviewer can exercise the requirement where it
// is stated. The renderer builds it from the row on every arrival and
// swaps it on change; an empty or unresolvable component stages an
// explanatory note instead of a widget, never a blank.
const LiveWidgetType = "LiveWidget"

// LiveComponentColumnProp names the LiveWidget node prop carrying the
// record column that names the component path. Absent or blank means
// DefaultLiveComponentColumn.
const LiveComponentColumnProp = "ComponentFrom"

// DefaultLiveComponentColumn is the record column a LiveWidget reads when
// it names none: the cross-kind component contract requirements and bugs
// filter over.
const DefaultLiveComponentColumn = "component"

// LiveWidgetColumns lists the record columns the LiveWidget nodes inside
// scope (or scope itself) read, deduplicated in document order — the
// columns a fetching scope must carry in its projection for its live
// widgets to stage. A doc with no LiveWidget nodes yields nothing.
func LiveWidgetColumns(doc *Doc, scope string) []string {
	if doc == nil || scope == "" {
		return nil
	}
	sub, ok := findNode(doc.Root, scope)
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	var walk func(n models.NodeJSON)
	walk = func(n models.NodeJSON) {
		if n.Type == LiveWidgetType {
			column := DefaultLiveComponentColumn
			if n.Props != nil {
				if prop, _ := n.Props[LiveComponentColumnProp].(string); prop != "" {
					column = prop
				}
			}
			if !seen[column] {
				seen[column] = true
				out = append(out, column)
			}
		}
		for i := range n.Children {
			walk(n.Children[i])
		}
	}
	walk(sub)
	return out
}
