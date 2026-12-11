//go:build shots

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ricochet2200/glimmer/core"
)

// layoutRect is one widget's laid-out rectangle on the rendered PNG, in
// pixels: the same {id,x,y,w,h,type} record page-render -layout writes, so
// one reader serves both tools.
type layoutRect struct {
	ID   string `json:"id"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	Type string `json:"type"`
}

// layoutOf walks a laid-out tree in document order (parent before children)
// and returns a rect for every widget with an id. The root takes rootType;
// descendants carry their Go type name, since a built widget has no node
// type to report.
func layoutOf(root core.Widget, rootType string) []layoutRect {
	out := []layoutRect{}
	var walk func(w core.Widget, typ string)
	walk = func(w core.Widget, typ string) {
		if id := w.ID(); id != "" {
			b := w.Bounds()
			out = append(out, layoutRect{ID: id, X: b.X, Y: b.Y, W: b.W, H: b.H, Type: typ})
		}
		for _, c := range w.Children() {
			walk(c, fmt.Sprintf("%T", c))
		}
	}
	walk(root, rootType)
	return out
}

// writeLayoutFile writes the layout map as a JSON array.
func writeLayoutFile(path string, rects []layoutRect) error {
	raw, err := json.MarshalIndent(rects, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
