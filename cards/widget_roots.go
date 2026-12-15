package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file holds the receiver types for the project-widget .glimmer.go
// layouts in this package. Each <name>.glimmer.go defines
// `func (recv *<Name>) Build()`; the corresponding struct + New<Name>()
// constructor live here. cmd/genprojectwidgets emits the Builders dispatch
// table keyed on these New<Name> constructors.
//
// Several other widgets in this package also have .glimmer.go files
// (SignalConnector, TableCard) but their constructors take arguments, so
// the generator's findNullaryConstructors filter intentionally excludes
// them from the palette. They use GARNISH_OPEN for designer editing but
// cannot be canvas-dropped without being embedded by a parent widget.

// Inspector (widgets/inspector.glimmer.go) and its NewInspector constructor
// live in inspector.go alongside the selection wiring — the same struct-beside-
// its-logic layout the arg-constructor roots (TableCard, SignalConnector) use.

// Palette is the root of widgets/palette.glimmer.go.
type Palette struct {
	*core.BaseWidget
	types *data.Strings
	tree  *inputs.Tree
}

// NewPalette builds the Palette composite widget.
func NewPalette() *Palette {
	w := &Palette{BaseWidget: core.NewBaseWidget("palette")}
	w.Build()
	if t := core.FindByID(w, "palette-tree"); t != nil {
		if tr, ok := t.(*inputs.Tree); ok {
			w.tree = tr
			// No rows until the host binds the source (pages' bindPalette):
			// an empty root, so the unbound tree renders empty, not absent.
			tr.SetRoot(&inputs.TreeNode{})
		}
	}
	w.types = data.NewStrings()
	if search, ok := core.FindByID(w, "palette-search").(*inputs.ComboBox); ok {
		search.SetSource(w.types)
	}
	return w
}

// SetWidgetTypes replaces the search's option list: the palette's widget type names.
func (w *Palette) SetWidgetTypes(types []string) { w.types.SetAll(types) }

// Tree returns the palette's declared row tree; the host binds its source and drag payload.
func (w *Palette) Tree() *inputs.Tree { return w.tree }
