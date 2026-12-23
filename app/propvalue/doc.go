// Package propvalue compares widget property values without reflect.
//
// Props are map[string]interface{} of whatever a constructor's setters take:
// scalars, strings, nested maps and slices, and the theme value structs the
// catalog defaults carry. The designer compares them on every edit (the dirty
// dot, an undo's baseline, a combo's pre-selected option), and a
// reflect.DeepEqual there is both slow on large documents and unable to read
// the comparison at all. Equal is the replacement: the values garnish actually
// puts into a document's Props, compared by their dynamic type.
//
// **invariant:** Equal returns false for a pair of different dynamic types —
// int 1 is not float64 1 — exactly as reflect.DeepEqual answers.
//
// **invariant:** Equal never panics. A pair no typed case covers is compared
// with ==, and the run-time panic an uncomparable dynamic type raises is
// recovered into false.
//
// **invariant:** a nil slice or map differs from an empty one, exactly as
// reflect.DeepEqual answers. The document's dirty dot depends on it: a field
// the user set to empty is a change, not a no-op.
package propvalue
