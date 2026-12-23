package main

import (
	"bytes"
	"fmt"
	"go/types"
)

type pathGen struct {
	im       *importSet
	root     *types.Named
	memo     map[string]bool
	visiting map[string]bool
	emitted  map[*types.Named]bool
	emitting map[*types.Named]bool
	buf      *bytes.Buffer
}

func newPathGen(im *importSet, root *types.Named) *pathGen {
	return &pathGen{
		im:       im,
		root:     root,
		memo:     map[string]bool{},
		visiting: map[string]bool{},
		emitted:  map[*types.Named]bool{},
		emitting: map[*types.Named]bool{},
	}
}

func (pg *pathGen) emit(out *bytes.Buffer) {
	pg.buf = out
	pg.emitResolver(pg.root)
}

func (pg *pathGen) hasStyle(t types.Type) bool {
	if isStylePtr(t) {
		return true
	}
	key := typeKey(t)
	if v, ok := pg.memo[key]; ok {
		return v
	}
	if pg.visiting[key] {
		return false
	}
	pg.visiting[key] = true
	defer delete(pg.visiting, key)

	res := false
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		if st, ok := u.Underlying().(*types.Struct); ok {
			for i := 0; i < st.NumFields(); i++ {
				f := st.Field(i)
				if !f.Exported() {
					continue
				}
				if pg.hasStyle(f.Type()) {
					res = true
					break
				}
			}
		}
	case *types.Pointer:
		res = pg.hasStyle(u.Elem())
	case *types.Array:
		res = pg.hasStyle(u.Elem())
	}
	pg.memo[key] = res
	return res
}

func (pg *pathGen) funcName(n *types.Named) string {
	return "resolve" + n.Obj().Name() + "StylePtr"
}

func (pg *pathGen) emitResolver(n *types.Named) string {
	name := pg.funcName(n)
	if pg.emitted[n] || pg.emitting[n] {
		return name
	}
	pg.emitting[n] = true
	st := n.Underlying().(*types.Struct)
	typeStr := pg.im.typeString(n)
	var b bytes.Buffer
	fmt.Fprintf(&b, "// %s resolves a dotted-path segment walk starting at v.\n", name)
	fmt.Fprintf(&b, "func %s(v *%s, segs []stylePathSegment) (**render.Style, bool) {\n", name, typeStr)
	fmt.Fprintf(&b, "\tif len(segs) == 0 {\n\t\treturn nil, false\n\t}\n")
	fmt.Fprintf(&b, "\ts := segs[0]\n")
	fmt.Fprintf(&b, "\tswitch s.name {\n")
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		ft := f.Type()
		fmt.Fprintf(&b, "\tcase %q:\n", f.Name())
		switch {
		case isStylePtr(ft):
			fmt.Fprintf(&b, "\t\tif s.index >= 0 || len(segs) != 1 {\n\t\t\treturn nil, false\n\t\t}\n")
			fmt.Fprintf(&b, "\t\treturn &v.%s, true\n", f.Name())
		case isNamedStructType(ft):
			child := namedStructOf(ft)
			if pg.hasStyle(child) {
				childName := pg.emitResolver(child)
				fmt.Fprintf(&b, "\t\tif s.index >= 0 {\n\t\t\treturn nil, false\n\t\t}\n")
				fmt.Fprintf(&b, "\t\treturn %s(&v.%s, segs[1:])\n", childName, f.Name())
			} else {
				fmt.Fprintf(&b, "\t\treturn nil, false\n")
			}
		case isPtrNamedStruct(ft):
			ptr := types.Unalias(ft).(*types.Pointer)
			child := namedStructOf(ptr.Elem())
			if child != nil && pg.hasStyle(child) {
				childName := pg.emitResolver(child)
				fmt.Fprintf(&b, "\t\tif s.index >= 0 {\n\t\t\treturn nil, false\n\t\t}\n")
				fmt.Fprintf(&b, "\t\tif v.%s == nil {\n\t\t\treturn nil, false\n\t\t}\n", f.Name())
				fmt.Fprintf(&b, "\t\treturn %s(v.%s, segs[1:])\n", childName, f.Name())
			} else {
				fmt.Fprintf(&b, "\t\treturn nil, false\n")
			}
		case isArrayType(ft):
			arr, ok := arrayOf(ft)
			if !ok {
				fmt.Fprintf(&b, "\t\treturn nil, false\n")
				break
			}
			elem := arr.Elem()
			switch {
			case isStylePtr(elem):
				fmt.Fprintf(&b, "\t\tif s.index < 0 || s.index >= %d || len(segs) != 1 {\n\t\t\treturn nil, false\n\t\t}\n", arr.Len())
				fmt.Fprintf(&b, "\t\treturn &v.%s[s.index], true\n", f.Name())
			case isNamedStructType(elem) && pg.hasStyle(namedStructOf(elem)):
				child := namedStructOf(elem)
				childName := pg.emitResolver(child)
				fmt.Fprintf(&b, "\t\tif s.index < 0 || s.index >= %d {\n\t\t\treturn nil, false\n\t\t}\n", arr.Len())
				fmt.Fprintf(&b, "\t\treturn %s(&v.%s[s.index], segs[1:])\n", childName, f.Name())
			case isPtrNamedStruct(elem):
				ptr := types.Unalias(elem).(*types.Pointer)
				child := namedStructOf(ptr.Elem())
				if child != nil && pg.hasStyle(child) {
					childName := pg.emitResolver(child)
					fmt.Fprintf(&b, "\t\tif s.index < 0 || s.index >= %d {\n\t\t\treturn nil, false\n\t\t}\n", arr.Len())
					fmt.Fprintf(&b, "\t\tif v.%s[s.index] == nil {\n\t\t\treturn nil, false\n\t\t}\n", f.Name())
					fmt.Fprintf(&b, "\t\treturn %s(v.%s[s.index], segs[1:])\n", childName, f.Name())
				} else {
					fmt.Fprintf(&b, "\t\treturn nil, false\n")
				}
			default:
				fmt.Fprintf(&b, "\t\treturn nil, false\n")
			}
		default:
			fmt.Fprintf(&b, "\t\treturn nil, false\n")
		}
	}
	fmt.Fprintf(&b, "\t}\n\treturn nil, false\n}\n\n")
	pg.buf.Write(b.Bytes())
	delete(pg.emitting, n)
	pg.emitted[n] = true
	return name
}

func isNamedStructType(t types.Type) bool {
	return namedStructOf(t) != nil
}

func isPtrNamedStruct(t types.Type) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	return namedStructOf(ptr.Elem()) != nil
}

func isArrayType(t types.Type) bool {
	_, ok := arrayOf(t)
	return ok
}

func arrayOf(t types.Type) (*types.Array, bool) {
	switch u := types.Unalias(t).(type) {
	case *types.Array:
		return u, true
	case *types.Named:
		arr, ok := u.Underlying().(*types.Array)
		return arr, ok
	}
	return nil, false
}
