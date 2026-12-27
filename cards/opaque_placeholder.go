package cards

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// init registers OpaquePlaceholderCard in the catalog — the FontCard
// precedent (font_card_variants.go): glimmer stays ignorant of the widget
// (garnish calls the generic Register), and the card stays out of the widget
// palette (empty Category); it is constructed in code (NewOpaquePlaceholderCard)
// for opaque nodes, never drag-dropped. Registration carries the
// Constructor/Qualifier the .glimmer.go round-trip maps through.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "OpaquePlaceholderCard",
		Summary:     "Stand-in for an opaque node: an outlined box captioned with the callee name.",
		Category:    "",
		Constructor: "NewOpaquePlaceholderCard",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewOpaquePlaceholderCard(id) },
		Fields:      []catalog.FieldSpec{},
	})
}

// OpaquePlaceholderCard is the stand-in widget for an opaque node; its form
// and the label-id invariant are documented on OpaquePlaceholder, and its
// static skeleton lives in opaque_placeholder.glimmer.go Build().
type OpaquePlaceholderCard struct {
	*inputs.Container
}

// NewOpaquePlaceholderCard creates the labelled placeholder for an opaque
// node, keyed by the node's id. Its static skeleton lives in
// opaque_placeholder.glimmer.go Build(); this wires the label text.
func NewOpaquePlaceholderCard(id string) *OpaquePlaceholderCard {
	c := &OpaquePlaceholderCard{Container: inputs.NewContainer(id)}
	c.Build()
	return c
}

// SetCallee names the callee the opaque node stands in for and returns the
// card for chaining. No-op if the label is absent.
func (c *OpaquePlaceholderCard) SetCallee(name string) *OpaquePlaceholderCard {
	if lbl, ok := core.FindByID(c, c.ID()+".opaque-label").(*inputs.Label); ok {
		lbl.SetText(name)
	}
	return c
}

// OpaquePlaceholder builds the stand-in widget for an opaque node: a
// same-package constructor call the catalog does not know, which garnish has
// no compiled form for. It is an outlined Container whose first child is a
// caption-styled Label of the callee name; the node's own document children
// are added after it by the caller, so an opaque parent still shows what the
// file adds to it. The id is the node's, so selection, moves and deletes
// address it like any other node. Colours and spacing are theme tokens.
//
// **invariant:** the label is a decoration, not a document node — it carries
// the id node.ID+".opaque-label", which no document node can collide with
// because goread never mints an id with that suffix.
func OpaquePlaceholder(node *models.NodeJSON) core.Widget {
	callee, _ := node.Props[sourcetrip.OpaqueCalleeKey].(string)
	if callee == "" {
		callee = sourcetrip.OpaqueType
	}
	return NewOpaquePlaceholderCard(node.ID).SetCallee(callee)
}
