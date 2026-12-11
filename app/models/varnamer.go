package models

import (
	"strconv"

	"example.com/garnish/app/catalog"
)

// BuildCommentsKey is the node prop holding the Build() comment lines
// goread anchored to that widget: each a source line trimmed of its
// indentation, in source order. gowrite writes them back above the widget's
// constructor with one tab of indent. The value is a []interface{} of
// strings, the same shape as props["opaqueCalls").
const BuildCommentsKey = "buildComments"

// VarNamer assigns each node in one document the Go identifier its
// construction local uses in the emitted Build().
//
// catalog.VarName alone is not enough: it is lossy — every rune that can't
// appear in an identifier folds to '_' — so two ids the designer accepts as
// distinct ("my-btn" and "my_btn", "1a" and "_1a") normalise to one name, and
// the emitted Build() declared it twice. That file parses and does not
// compile, so nothing noticed until the author opened it.
//
// Names are claimed in document order, so the first node to reach a name keeps
// it and a later collision takes a numeric suffix. Emission order is a pure
// function of the tree, which keeps a no-op save byte-identical.
//
// One namer serves both sides of a save: gowrite names the construction
// locals from it, and goread rewrites carried verbatim text (an unmodelled
// setter, a trailing call, a receiver-rooted assignment) to the same names,
// so carried text keeps naming the locals after the emitter renames them.
type VarNamer struct {
	byID  map[string]string
	taken map[string]bool
}

// NewVarNamer walks doc up front so every id has a name before the first line
// is written — a wire can reference a node emitted after it.
func NewVarNamer(doc *Document, recvVar string) *VarNamer {
	vn := &VarNamer{byID: map[string]string{}, taken: map[string]bool{recvVar: true}}
	// The root maps onto the receiver rather than a construction local.
	vn.byID[doc.Root.ID] = recvVar
	var walk func(n *NodeJSON)
	walk = func(n *NodeJSON) {
		vn.claim(n.ID)
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	for i := range doc.Root.Children {
		walk(&doc.Root.Children[i])
	}
	return vn
}

func (vn *VarNamer) claim(id string) string {
	if v, ok := vn.byID[id]; ok {
		return v
	}
	base := catalog.VarName(id)
	name := base
	for i := 2; vn.taken[name]; i++ {
		name = base + "_" + strconv.Itoa(i)
	}
	vn.taken[name] = true
	vn.byID[id] = name
	return name
}

// Name returns the construction local for id. An id the document doesn't carry
// (a wire endpoint whose node was deleted) falls back to the bare
// normalisation — the wire is emitted as-is and the next round-trip drops it.
func (vn *VarNamer) Name(id string) string {
	if v, ok := vn.byID[id]; ok {
		return v
	}
	return catalog.VarName(id)
}

// Has reports whether id is a node of the document (and so has a claimed
// local). A wire endpoint without one (a ButtonGroup member, a deleted node)
// resolves through its own fallback instead.
func (vn *VarNamer) Has(id string) bool {
	_, ok := vn.byID[id]
	return ok
}

// Taken reports whether name is already claimed as a construction local (or
// is the receiver), so the emitter can avoid shadowing a package qualifier a
// local happens to share a spelling with.
func (vn *VarNamer) Taken(name string) bool {
	return vn.taken[name]
}
