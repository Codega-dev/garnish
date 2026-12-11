package sourcetrip

// OpaqueType is the node type of an opaque child: a same-package constructor
// call the catalog does not know, kept as written. It has no catalog entry, no
// palette presence and no inspector fields; goread produces it, gowrite writes
// it back unchanged, and the designer draws it as a labelled placeholder.
const OpaqueType = "Opaque"

// Props of an opaque node. The callee is the bare constructor name; the call
// is its go/format.Node rendering, the key the preview builders are looked up
// by. Setter and method calls on the node ride props["opaqueCalls"].
const (
	OpaqueCalleeKey = "opaqueCallee"
	OpaqueCallKey   = "opaqueCall"
)

// TrailingCallsKey is the root prop holding the after-build calls a Build makes on its
// receiver after the first child is added (`t.wire()`, a hand-written
// `page.bindData()`), in "Method(arg, …)" form like props["opaqueCalls"].
// Such a call resolves the children by id, so it only works once they exist:
// gowrite writes these after the children and wires instead of with the
// root's own setters, keeping a re-emit's order as the source had it. An
// after-build call is modelled, not a drop, so neither --explain nor the drop budget counts it.
const TrailingCallsKey = "trailingCalls"

// DisplayType is the name the designer shows for a node of type typ with
// props: the callee name for an opaque node (the literal "Opaque" names no
// widget a reader would recognise), else the type itself.
func DisplayType(typ string, props map[string]interface{}) string {
	if typ == OpaqueType {
		if callee, _ := props[OpaqueCalleeKey].(string); callee != "" {
			return callee
		}
	}
	return typ
}
