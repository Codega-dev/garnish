package pages

import (
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// Materialize converts a parsed Document into a live widget tree using reg,
// with no designer chrome attached.
//
// The implementation moved to cards.Materialize so that headless renderers
// (conformance/pagecheck, cmd/page-render) can reach it without importing the
// designer. This forwards for the callers already spelling it this way.
//
// Opaque nodes (same-package constructors the catalog does not know) draw as
// labelled placeholders through cards.MaterializeNode, the same widget the
// designer canvas shows. Where the generated GlimmerFileBuilders tables
// (registered from page_builders_generated.go) hold the node's call key, the
// placeholder is swapped for the real widget; a missing key keeps the
// placeholder.
func Materialize(reg *catalog.Registry, doc *models.Document) core.Widget {
	root := cards.Materialize(reg, doc)
	if root == nil {
		return nil
	}
	return buildOpaqueNodes(reg, root, &doc.Root, doc.Root.ID)
}

// buildOpaqueNodes walks node's subtree in document order and replaces the
// placeholder of each opaque node whose call key a builder table knows with
// the built widget, returning the (possibly new) root. The built widget's
// children are materialized from the node. recvID is the document root's id.
func buildOpaqueNodes(reg *catalog.Registry, root core.Widget, node *models.NodeJSON, recvID string) core.Widget {
	if node.Type == sourcetrip.OpaqueType {
		if built := sourcetrip.ConstructOpaque(node.Props, recvID); built != nil {
			if ph := core.FindByID(root, node.ID); ph != nil {
				for i := range node.Children {
					if c := cards.MaterializeNode(reg, &node.Children[i], recvID); c != nil {
						built.AddChild(c)
					}
				}
				root = swapWidget(root, ph, built)
			}
		}
	}
	for i := range node.Children {
		root = buildOpaqueNodes(reg, root, &node.Children[i], recvID)
	}
	return root
}

// swapWidget puts built where old sat under root, in the same sibling slot.
func swapWidget(root, old, built core.Widget) core.Widget {
	parent := old.Parent()
	if parent == nil {
		return built
	}
	sibs := append([]core.Widget(nil), parent.Children()...)
	at := 0
	for i, s := range sibs {
		if s == old {
			at = i
			break
		}
	}
	newSibs := append([]core.Widget(nil), sibs[:at]...)
	newSibs = append(newSibs, built)
	newSibs = append(newSibs, sibs[at+1:]...)
	if b := parent.Base(); b != nil {
		b.SetChildren(newSibs)
	}
	return root
}

// ExportGo walks doc and returns a Go source file containing a
// `func (root *Root) Build()` that reproduces the document tree using
// glimmer constructors. The output is passed through go/format. Note the
// emitted file references a Root receiver type the caller must define
// elsewhere (gowrite scaffolds one alongside .glimmer.go files; a bare
// export does not).
func ExportGo(reg *catalog.Registry, doc *models.Document, packageName string) ([]byte, error) {
	return gowrite.EmitFile(reg, doc, packageName, "Root")
}
