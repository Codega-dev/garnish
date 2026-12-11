package main

import (
	"encoding/json"
	"os"

	"github.com/ricochet2200/glimmer/core"
)

// LayoutRect is one widget's laid-out rectangle on the rendered PNG, in
// pixels at the render size. ID is the construction id, which by the page
// builder's convention carries the anatomy row id — this map is the join
// between a design's rows and regions of the picture.
type LayoutRect struct {
	ID   string `json:"id"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	Type string `json:"type"`
}

// placed pairs a materialized widget with the node type it was built from,
// recorded in document order while the tree is materialized.
type placed struct {
	w   core.Widget
	typ string
}

// layoutMap reads every placed widget's bounds after Layout. Widgets with no
// id are skipped: nothing can join to them. Order is document order, so a
// parent precedes its children.
func layoutMap(ws []placed) []LayoutRect {
	out := make([]LayoutRect, 0, len(ws))
	for _, p := range ws {
		id := p.w.ID()
		if id == "" {
			continue
		}
		b := p.w.Bounds()
		out = append(out, LayoutRect{ID: id, X: b.X, Y: b.Y, W: b.W, H: b.H, Type: p.typ})
	}
	return out
}

// writeLayout writes the layout map as a JSON array.
func writeLayout(path string, rects []LayoutRect) error {
	raw, err := json.MarshalIndent(rects, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
