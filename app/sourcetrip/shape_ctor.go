package sourcetrip

// A shape constructor builds another widget's type with one field set:
// NewCircularProgress(id) is NewProgressBar(id) with Form = ProgressCircular,
// NewTable(id) is NewTree(id) with Variant = TreeTable. glimmer ships
// pre-populated shapes as constructors, not catalog entries, so a glimmer
// file may call one (glimmer docs/kb/glimmer-files-and-catalog.md, "What an
// entry carries").
//
// goread reads such a call as a node of the base type with the field set, so
// the designer shows and edits a real widget, and records the constructor
// under ShapeCtorKey. The emitter writes the constructor back as the author
// spelled it, and omits the field line it implies, while the field still
// holds the constructor's value; once the field is edited away the
// constructor no longer describes the node and the base constructor is
// written with the field. A designer save therefore keeps the author's call.
type ShapeCtor struct {
	Name      string // the constructor as written, e.g. "NewCircularProgress"
	Canonical string // the base type's own constructor, e.g. "NewProgressBar"
	Field     string // the field it sets, e.g. "Form"
	Value     string // the enum option name it sets the field to
}

// ShapeCtorKey is the node prop naming the shape constructor the source used.
const ShapeCtorKey = "shapeCtor"

// shapeCtors lists the single-id shape constructors of glimmer's packages
// that set exactly one enum field. Each takes the id and nothing else, like
// its base constructor, so the id argument carries over unchanged, and each
// lives in its base type's package, so it takes the same qualifier.
var shapeCtors = map[string]ShapeCtor{
	"NewCircularProgress": {Name: "NewCircularProgress", Canonical: "NewProgressBar", Field: "Form", Value: "ProgressCircular"},
	"NewTable":            {Name: "NewTable", Canonical: "NewTree", Field: "Variant", Value: "TreeTable"},
	"NewList":             {Name: "NewList", Canonical: "NewTree", Field: "Variant", Value: "TreeList"},
}

// LookupShapeCtor reports whether name is a shape constructor.
func LookupShapeCtor(name string) (ShapeCtor, bool) {
	sc, ok := shapeCtors[name]
	return sc, ok
}

// keptShapeCtor returns the shape constructor a node of a type built by
// canonical should be written with: the one recorded under ShapeCtorKey,
// while its field still holds the constructor's value.
func keptShapeCtor(canonical string, props map[string]interface{}) (ShapeCtor, bool) {
	name, _ := props[ShapeCtorKey].(string)
	sc, ok := shapeCtors[name]
	if !ok || sc.Canonical != canonical {
		return ShapeCtor{}, false
	}
	if v, _ := props[sc.Field].(string); v != sc.Value {
		return ShapeCtor{}, false
	}
	return sc, true
}
