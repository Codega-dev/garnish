package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/types"
	"sort"

	"golang.org/x/tools/go/packages"
)

// typedHelpers builds and emits the typed schema helper functions in
// app/widgetschema/widgetschema_gen.go: GoTypeOf, EnumInt, EnumOf, IsZero,
// ConvertLike, and the per-slice FromMaps/ToMaps conversions. The universe of
// types is collected from the generated schema plus the glimmer catalog's
// FieldSpec defaults/options, so the generated switches stay complete without
// reflect.

type typedHelpers struct {
	addImport func(*types.Package) string

	entries    map[string]*schemaType
	entryOrder []string

	commandUsed bool

	slices    map[string]*sliceConv
	structs   map[string]*structConv
	convs     map[string]*convFunc
	convOrder []string

	isZeroFns map[string]*isZeroFn
}

type schemaType struct {
	GoType string
	Type   types.Type
}

type sliceConv struct {
	GoType    string
	Type      types.Type
	ElemType  types.Type // named struct value type
	ElemIsPtr bool
	ID        string
}

type structConv struct {
	GoType string
	Type   types.Type
	ID     string
	Fields []convField
}

type convField struct {
	Name   string
	Type   types.Type
	GoType string
}

type convFunc struct {
	GoType string
	Type   types.Type
	ID     string
}

type isZeroFn struct {
	GoType string
	Type   types.Type
	ID     string
	Key    string
}

func typeKey(t types.Type) string {
	return types.TypeString(types.Unalias(t), func(p *types.Package) string { return p.Path() })
}

func underlyingType(t types.Type) types.Type {
	t = types.Unalias(t)
	if n, ok := t.(*types.Named); ok {
		return n.Underlying()
	}
	return t
}

func isNamedType(t types.Type) bool {
	_, ok := types.Unalias(t).(*types.Named)
	return ok
}

func isInterfaceType(t types.Type) bool {
	_, ok := underlyingType(t).(*types.Interface)
	return ok
}

func isCommandSignature(t types.Type) bool {
	sig, ok := underlyingType(t).(*types.Signature)
	if !ok {
		return false
	}
	return sig.Params().Len() == 0 && sig.Results().Len() == 0 && !sig.Variadic()
}

func sanitizeTypeIdent(goType string) string {
	var b bytes.Buffer
	for _, r := range goType {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "x"
	}
	return b.String()
}

func sliceStructBase(t types.Type) (base types.Type, isPtr bool, ok bool) {
	t = types.Unalias(t)
	sl, ok := underlyingType(t).(*types.Slice)
	if !ok {
		return nil, false, false
	}
	elem := types.Unalias(sl.Elem())
	if ptr, isP := elem.(*types.Pointer); isP {
		elem = types.Unalias(ptr.Elem())
		isPtr = true
	}
	named, ok := elem.(*types.Named)
	if !ok {
		return nil, false, false
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil, false, false
	}
	return named, isPtr, true
}

func newTypedHelpers(addImport func(*types.Package) string) *typedHelpers {
	return &typedHelpers{
		addImport: addImport,
		entries:   map[string]*schemaType{},
		slices:    map[string]*sliceConv{},
		structs:   map[string]*structConv{},
		convs:     map[string]*convFunc{},
		isZeroFns: map[string]*isZeroFn{},
	}
}

// addType records t (and any component types that the schema might name) in
// the GoTypeOf / IsZero universe.
func (h *typedHelpers) addType(t types.Type) {
	if t == nil {
		return
	}
	t = types.Unalias(t)
	if b, ok := t.(*types.Basic); ok {
		if b.Kind() == types.Invalid || b.Info()&types.IsUntyped != 0 {
			return
		}
	}
	if _, ok := t.(*types.Signature); ok {
		return
	}
	if iface, ok := t.(*types.Interface); ok && iface.Empty() {
		return
	}
	key := typeKey(t)
	if _, ok := h.entries[key]; ok {
		return
	}
	h.entries[key] = &schemaType{GoType: formatType(t, h.addImport), Type: t}
	h.entryOrder = append(h.entryOrder, key)

	switch x := t.(type) {
	case *types.Pointer:
		h.addType(x.Elem())
	case *types.Slice:
		h.addType(x.Elem())
	case *types.Array:
		h.addType(x.Elem())
	case *types.Map:
		h.addType(x.Key())
		h.addType(x.Elem())
	case *types.Named:
		switch u := x.Underlying().(type) {
		case *types.Pointer:
			h.addType(u.Elem())
		case *types.Slice:
			h.addType(u.Elem())
		case *types.Array:
			h.addType(u.Elem())
		case *types.Map:
			h.addType(u.Key())
			h.addType(u.Elem())
		}
	}
}

func (h *typedHelpers) addSliceConv(t types.Type) {
	t = types.Unalias(t)
	base, isPtr, ok := sliceStructBase(t)
	if !ok {
		return
	}
	key := typeKey(t)
	if _, ok := h.slices[key]; ok {
		return
	}
	goType := formatType(t, h.addImport)
	sc := &sliceConv{
		GoType:    goType,
		Type:      t,
		ElemType:  base,
		ElemIsPtr: isPtr,
		ID:        sanitizeTypeIdent(goType),
	}
	h.slices[key] = sc
	h.addType(t)
	h.addType(base)
	if isPtr {
		h.addType(types.NewPointer(base))
	}
	h.addStructConv(base)
}

func (h *typedHelpers) addStructConv(base types.Type) {
	base = types.Unalias(base)
	key := typeKey(base)
	if _, ok := h.structs[key]; ok {
		return
	}
	sc := &structConv{GoType: formatType(base, h.addImport), Type: base, ID: sanitizeTypeIdent(formatType(base, h.addImport))}
	h.structs[key] = sc
	h.addType(base)
	st, ok := underlyingType(base).(*types.Struct)
	if !ok {
		return
	}
	for i := 0; i < st.NumFields(); i++ {
		sf := st.Field(i)
		if !sf.Exported() {
			continue
		}
		ft := types.Unalias(sf.Type())
		fgo := formatType(ft, h.addImport)
		sc.Fields = append(sc.Fields, convField{Name: sf.Name(), Type: ft, GoType: fgo})
		if _, _, isSliceStruct := sliceStructBase(ft); isSliceStruct {
			h.addSliceConv(ft)
		}
		h.addConv(ft)
		h.addType(ft)
	}
}

func (h *typedHelpers) addConv(t types.Type) {
	t = types.Unalias(t)
	if _, ok := t.(*types.Signature); ok {
		return
	}
	key := typeKey(t)
	if _, ok := h.convs[key]; ok {
		return
	}
	goType := formatType(t, h.addImport)
	cf := &convFunc{GoType: goType, Type: t, ID: sanitizeTypeIdent(goType)}
	h.convs[key] = cf
	h.convOrder = append(h.convOrder, key)
	h.addType(t)
	if _, _, ok := sliceStructBase(t); ok {
		h.addSliceConv(t)
		return
	}
	if sl, ok := underlyingType(t).(*types.Slice); ok {
		h.addConv(types.Unalias(sl.Elem()))
	}
}

// addFieldSeeds walks the schema entries recursively.
func (h *typedHelpers) addFieldSeeds(fields []fieldEntry) {
	for _, f := range fields {
		if f.GoType == "command" {
			h.commandUsed = true
		}
		if f.FieldType != nil {
			h.addType(f.FieldType)
			if len(f.Element) > 0 {
				h.addSliceConv(f.FieldType)
			}
		}
		h.addFieldSeeds(f.Element)
	}
}

// addSeedSlice registers an explicit seed slice type (used for the tree
// element types SeedFromLive produces even though no schema field declares
// them as Element today).
func (h *typedHelpers) addSeedSlice(t types.Type) {
	h.addType(t)
	h.addSliceConv(t)
}

// addCatalogTypesAdd scans the root packages for catalog.FieldSpec composite
// literals and records the types of their Default values and FieldOption
// Values. Default expressions that are untyped constants take their default
// type; expressions whose static type is an interface are skipped (their
// concrete type is recovered by the test's runtime catalog sweep).
func (h *typedHelpers) addCatalogTypes(roots []*packages.Package) {
	seen := map[string]bool{}
	for _, pkg := range roots {
		if pkg == nil || pkg.TypesInfo == nil {
			continue
		}
		for _, f := range pkg.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				lt := pkg.TypesInfo.TypeOf(lit)
				if lt == nil {
					return true
				}
				named, ok := types.Unalias(lt).(*types.Named)
				if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "github.com/ricochet2200/glimmer/catalog" {
					return true
				}
				var key string
				switch named.Obj().Name() {
				case "FieldSpec":
					key = "Default"
				case "FieldOption":
					key = "Value"
				default:
					return true
				}
				for _, elt := range lit.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					id, ok := kv.Key.(*ast.Ident)
					if !ok || id.Name != key {
						continue
					}
					t := pkg.TypesInfo.TypeOf(kv.Value)
					if t == nil {
						continue
					}
					t = types.Unalias(t)
					if b, ok := t.(*types.Basic); ok {
						if b.Kind() == types.UntypedNil {
							continue
						}
						if b.Info()&types.IsUntyped != 0 {
							t = types.Default(t)
						}
					}
					if t == nil || isInterfaceType(t) {
						continue
					}
					if _, ok := t.(*types.Signature); ok {
						continue
					}
					k := typeKey(t)
					if seen[k] {
						continue
					}
					seen[k] = true
					h.addType(t)
				}
				return true
			})
		}
	}
}

func sortedTypes[T any](m map[string]T, keyFn func(T) string) []T {
	out := make([]T, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return keyFn(out[i]) < keyFn(out[j]) })
	return out
}

func (h *typedHelpers) sortedEntries() []*schemaType {
	return sortedTypes(h.entries, func(e *schemaType) string { return e.GoType })
}

func (h *typedHelpers) sortedSlices() []*sliceConv {
	return sortedTypes(h.slices, func(s *sliceConv) string { return s.GoType })
}

func (h *typedHelpers) sortedStructs() []*structConv {
	return sortedTypes(h.structs, func(s *structConv) string { return s.GoType })
}

func (h *typedHelpers) sortedConvs() []*convFunc {
	return sortedTypes(h.convs, func(c *convFunc) string { return c.GoType })
}

func (h *typedHelpers) emit(b *bytes.Buffer) {
	h.emitGoTypeOf(b)
	h.emitEnumInt(b)
	h.emitEnumOf(b)
	h.emitIsZero(b)
	h.emitConvertLike(b)
	h.emitSliceCodecs(b)
	h.emitConvFuncs(b)
	h.emitStructFuncs(b)
}

// reflectTypeString renders the spelling reflect.TypeOf(v).String() uses for
// a value of type t (notably empty interfaces inside composites print as
// "interface {}" there rather than "any").
func reflectTypeString(t types.Type) string {
	t = types.Unalias(t)
	switch x := t.(type) {
	case *types.Basic:
		return x.Name()
	case *types.Pointer:
		return "*" + reflectTypeString(x.Elem())
	case *types.Slice:
		return "[]" + reflectTypeString(x.Elem())
	case *types.Array:
		return fmt.Sprintf("[%d]%s", x.Len(), reflectTypeString(x.Elem()))
	case *types.Map:
		return "map[" + reflectTypeString(x.Key()) + "]" + reflectTypeString(x.Elem())
	case *types.Named:
		obj := x.Obj()
		if obj.Pkg() == nil {
			return obj.Name()
		}
		return obj.Pkg().Name() + "." + obj.Name()
	case *types.Interface:
		if x.Empty() {
			return "interface {}"
		}
		return x.String()
	}
	return t.String()
}

func (h *typedHelpers) emitGoTypeOf(b *bytes.Buffer) {
	entries := h.sortedEntries()
	var concrete, ifaces []*schemaType
	for _, e := range entries {
		if isInterfaceType(e.Type) {
			ifaces = append(ifaces, e)
		} else {
			concrete = append(concrete, e)
		}
	}
	b.WriteString("// GoTypeOf returns the schema's spelling of v's dynamic Go type, or an\n")
	b.WriteString("// empty string when the schema does not name that type.\n")
	b.WriteString("func GoTypeOf(v any) string {\n")
	b.WriteString("\tif v == nil {\n\t\treturn \"\"\n\t}\n")
	b.WriteString("\tswitch v.(type) {\n")
	seen := map[string]bool{}
	for _, e := range concrete {
		if seen[e.GoType] {
			continue
		}
		seen[e.GoType] = true
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn %q\n", e.GoType, reflectTypeString(e.Type))
	}
	if h.commandUsed && !seen["func()"] {
		b.WriteString("\tcase func():\n\t\treturn \"command\"\n")
	}
	for _, e := range ifaces {
		if seen[e.GoType] {
			continue
		}
		seen[e.GoType] = true
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn %q\n", e.GoType, reflectTypeString(e.Type))
	}
	b.WriteString("\t}\n\treturn \"\"\n}\n\n")
}

func isBasicInteger(kind types.BasicKind) bool {
	return (kind >= types.Int && kind <= types.Uintptr)
}

func integerCaseTypes(h *typedHelpers) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range []string{"int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr"} {
		add(s)
	}
	for _, e := range h.sortedEntries() {
		if b, ok := underlyingType(e.Type).(*types.Basic); ok && isBasicInteger(b.Kind()) {
			add(e.GoType)
		}
	}
	sort.Strings(out)
	return out
}

func (h *typedHelpers) emitEnumInt(b *bytes.Buffer) {
	typesList := integerCaseTypes(h)
	b.WriteString("// EnumInt returns the integer value behind v when v is an integer type the\n")
	b.WriteString("// schema or catalog uses.\n")
	b.WriteString("func EnumInt(v any) (int64, bool) {\n\tswitch x := v.(type) {\n")
	for _, gt := range typesList {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn int64(x), true\n", gt)
	}
	b.WriteString("\t}\n\treturn 0, false\n}\n\n")
}

func (h *typedHelpers) emitEnumOf(b *bytes.Buffer) {
	typesList := integerCaseTypes(h)
	b.WriteString("// EnumOf returns the typed value of goType holding the integer n.\n")
	b.WriteString("func EnumOf(goType string, n int64) (any, bool) {\n\tswitch goType {\n")
	for _, gt := range typesList {
		fmt.Fprintf(b, "\tcase %q:\n\t\treturn %s(n), true\n", gt, gt)
	}
	b.WriteString("\t}\n\treturn nil, false\n}\n\n")
}

func (h *typedHelpers) zeroValueExpr(t types.Type) string {
	t = types.Unalias(t)
	u := underlyingType(t)
	switch x := u.(type) {
	case *types.Basic:
		switch {
		case x.Kind() == types.Bool:
			return "false"
		case x.Kind() == types.String:
			return `""`
		case x.Info()&types.IsInteger != 0, x.Info()&types.IsFloat != 0, x.Info()&types.IsComplex != 0:
			return "0"
		case x.Kind() == types.UnsafePointer:
			return "nil"
		}
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
		return "nil"
	case *types.Struct, *types.Array:
		return "(" + formatType(t, h.addImport) + "{})"
	}
	return "nil"
}

func (h *typedHelpers) isZeroFuncFor(t types.Type) string {
	t = types.Unalias(t)
	key := typeKey(t)
	if fn, ok := h.isZeroFns[key]; ok {
		return fn.ID
	}
	goType := formatType(t, h.addImport)
	fn := &isZeroFn{GoType: goType, Type: t, ID: sanitizeTypeIdent(goType), Key: key}
	h.isZeroFns[key] = fn
	// Build the body later from the stored type.
	return fn.ID
}

func hasIsZeroMethod(t types.Type) bool {
	for _, mset := range []*types.MethodSet{types.NewMethodSet(t), types.NewMethodSet(types.NewPointer(t))} {
		for i := 0; i < mset.Len(); i++ {
			sel := mset.At(i)
			fn, ok := sel.Obj().(*types.Func)
			if !ok || fn.Name() != "IsZero" {
				continue
			}
			sig, ok := fn.Type().(*types.Signature)
			if !ok || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
				continue
			}
			if b, ok := sig.Results().At(0).Type().(*types.Basic); ok && b.Kind() == types.Bool {
				return true
			}
		}
	}
	return false
}

func (h *typedHelpers) zeroFieldCheck(expr string, t types.Type) string {
	t = types.Unalias(t)
	if !types.Comparable(t) {
		u := underlyingType(t)
		switch u.(type) {
		case *types.Struct, *types.Array:
			id := h.isZeroFuncFor(t)
			return fmt.Sprintf("isZero_%s(%s)", id, expr)
		}
	}
	return expr + " == " + h.zeroValueExpr(t)
}

func (h *typedHelpers) emitIsZero(b *bytes.Buffer) {
	entries := h.sortedEntries()
	var concrete, ifaces []*schemaType
	for _, e := range entries {
		if isInterfaceType(e.Type) {
			ifaces = append(ifaces, e)
		} else {
			concrete = append(concrete, e)
		}
	}
	b.WriteString("// IsZero reports whether v is the zero value of its type (matching\n")
	b.WriteString("// reflect.Value.IsZero), and is true for nil.\n")
	b.WriteString("func IsZero(v any) bool {\n")
	b.WriteString("\tif v == nil {\n\t\treturn true\n\t}\n")
	b.WriteString("\tswitch x := v.(type) {\n")
	seen := map[string]bool{}
	for _, e := range concrete {
		if seen[e.GoType] {
			continue
		}
		seen[e.GoType] = true
		u := underlyingType(e.Type)
		var expr string
		if _, ok := u.(*types.Basic); ok {
			expr = "x == " + h.zeroValueExpr(e.Type)
		} else {
			switch u.(type) {
			case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
				expr = "x == nil"
			case *types.Struct, *types.Array:
				if types.Comparable(e.Type) {
					expr = "x == " + h.zeroValueExpr(e.Type)
				} else {
					expr = fmt.Sprintf("isZero_%s(x)", h.isZeroFuncFor(e.Type))
				}
			default:
				expr = "false"
			}
		}
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn %s\n", e.GoType, expr)
	}
	if h.commandUsed && !seen["func()"] {
		b.WriteString("\tcase func():\n\t\treturn x == nil\n")
	}
	for _, e := range ifaces {
		if seen[e.GoType] {
			continue
		}
		seen[e.GoType] = true
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn x == nil\n", e.GoType)
	}
	b.WriteString("\t}\n\treturn false\n}\n\n")

	// Emit the recursive helpers generated while building the switch.
	for _, fn := range sortedTypes(h.isZeroFns, func(f *isZeroFn) string { return f.GoType }) {
		fmt.Fprintf(b, "func isZero_%s(x %s) bool {\n", fn.ID, fn.GoType)
		if hasIsZeroMethod(fn.Type) {
			b.WriteString("\treturn x.IsZero()\n}\n\n")
			continue
		}
		switch u := underlyingType(fn.Type).(type) {
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				sf := u.Field(i)
				if !sf.Exported() {
					continue
				}
				check := h.zeroFieldCheck("x."+sf.Name(), sf.Type())
				fmt.Fprintf(b, "\tif !(%s) {\n\t\treturn false\n\t}\n", check)
			}
			b.WriteString("\treturn true\n}\n\n")
		case *types.Array:
			elem := u.Elem()
			check := h.zeroFieldCheck("e", elem)
			fmt.Fprintf(b, "\tfor _, e := range x {\n\t\tif !(%s) {\n\t\t\treturn false\n\t\t}\n\t}\n\treturn true\n}\n\n", check)
		default:
			b.WriteString("\treturn false\n}\n\n")
		}
	}
}

func (h *typedHelpers) emitConvertLike(b *bytes.Buffer) {
	b.WriteString("// ConvertLike converts v to the Go type of like, following Go's conversion\n")
	b.WriteString("// rules for the primitive types fuzzValues supplies.\n")
	b.WriteString("func ConvertLike(like, v any) (any, bool) {\n\tswitch like.(type) {\n")
	seen := map[string]bool{}
	for _, e := range h.sortedEntries() {
		if isInterfaceType(e.Type) || seen[e.GoType] {
			continue
		}
		u := underlyingType(e.Type)
		basic, ok := u.(*types.Basic)
		if !ok {
			continue
		}
		gt := e.GoType
		switch {
		case basic.Kind() == types.Bool:
			seen[gt] = true
			fmt.Fprintf(b, "\tcase %s:\n", gt)
			b.WriteString("\t\tif x, ok := v.(bool); ok {\n\t\t\treturn " + convertToNamed("x", gt, isNamedType(e.Type)) + ", true\n\t\t}\n\t\treturn nil, false\n")
		case basic.Kind() == types.String:
			seen[gt] = true
			fmt.Fprintf(b, "\tcase %s:\n", gt)
			b.WriteString("\t\tif x, ok := v.(string); ok {\n\t\t\treturn " + convertToNamed("x", gt, isNamedType(e.Type)) + ", true\n\t\t}\n")
			b.WriteString("\t\tif x, ok := v.(int); ok {\n\t\t\treturn " + convertStringFromInt("x", gt, isNamedType(e.Type)) + ", true\n\t\t}\n\t\treturn nil, false\n")
		case basic.Info()&types.IsInteger != 0 || basic.Info()&types.IsFloat != 0:
			seen[gt] = true
			fmt.Fprintf(b, "\tcase %s:\n", gt)
			b.WriteString("\t\tif x, ok := v.(int); ok {\n\t\t\treturn " + castExpr(gt, "x", isNamedType(e.Type)) + ", true\n\t\t}\n")
			b.WriteString("\t\tif x, ok := v.(float64); ok {\n\t\t\treturn " + castExpr(gt, "x", isNamedType(e.Type)) + ", true\n\t\t}\n\t\treturn nil, false\n")
		}
	}
	b.WriteString("\t}\n\treturn nil, false\n}\n\n")
}

func convertToNamed(expr, goType string, named bool) string {
	if !named || goType == "bool" || goType == "string" {
		return expr
	}
	return goType + "(" + expr + ")"
}

func castExpr(goType, expr string, named bool) string {
	if !named {
		return goType + "(" + expr + ")"
	}
	return goType + "(" + expr + ")"
}

func convertStringFromInt(expr, goType string, named bool) string {
	if named {
		return goType + "(string(rune(" + expr + ")))"
	}
	if goType == "string" {
		return "string(rune(" + expr + "))"
	}
	return goType + "(string(rune(" + expr + ")))"
}

func (h *typedHelpers) emitSliceCodecs(b *bytes.Buffer) {
	slices := h.sortedSlices()
	if len(slices) == 0 {
		return
	}
	b.WriteString("// schemaElementCodecs maps each element-slice GoType to its prop-map\n")
	b.WriteString("// conversion pair. It includes the tree row/column slices SeedFromLive\n")
	b.WriteString("// produces even when no schema Field currently carries Element for them.\n")
	b.WriteString("type schemaElementCodec struct {\n\tFromMaps func([]any) any\n\tToMaps   func(any) []any\n}\n\n")
	b.WriteString("var schemaElementCodecs = map[string]schemaElementCodec{\n")
	for _, sc := range slices {
		fmt.Fprintf(b, "\t%q: {FromMaps: fromMaps_%s, ToMaps: toMaps_%s},\n", sc.GoType, sc.ID, sc.ID)
	}
	b.WriteString("}\n\n")

	for _, sc := range slices {
		st := h.structs[typeKey(sc.ElemType)]
		if st == nil {
			continue
		}
		fmt.Fprintf(b, "func fromMapsSlice_%s(items []any) %s {\n", sc.ID, sc.GoType)
		fmt.Fprintf(b, "\tout := make(%s, 0, len(items))\n", sc.GoType)
		b.WriteString("\tfor _, it := range items {\n")
		b.WriteString("\t\tm, ok := it.(map[string]any)\n")
		b.WriteString("\t\tif !ok {\n\t\t\tcontinue\n\t\t}\n")
		if sc.ElemIsPtr {
			fmt.Fprintf(b, "\t\tx := fromMap_%s(m)\n\t\tout = append(out, &x)\n", st.ID)
		} else {
			fmt.Fprintf(b, "\t\tout = append(out, fromMap_%s(m))\n", st.ID)
		}
		b.WriteString("\t}\n\treturn out\n}\n\n")

		fmt.Fprintf(b, "func toMaps_%s(v any) []any {\n", sc.ID)
		b.WriteString("\tout := []any{}\n")
		fmt.Fprintf(b, "\txs, ok := v.(%s)\n", sc.GoType)
		b.WriteString("\tif !ok {\n\t\treturn out\n\t}\n")
		b.WriteString("\tfor i := range xs {\n")
		if sc.ElemIsPtr {
			fmt.Fprintf(b, "\t\tif xs[i] == nil {\n\t\t\tout = append(out, map[string]any{})\n\t\t} else {\n\t\t\tout = append(out, toMap_%s(*xs[i]))\n\t\t}\n", st.ID)
		} else {
			fmt.Fprintf(b, "\t\tout = append(out, toMap_%s(xs[i]))\n", st.ID)
		}
		b.WriteString("\t}\n\treturn out\n}\n\n")

		fmt.Fprintf(b, "func fromMaps_%s(items []any) any { return fromMapsSlice_%s(items) }\n\n", sc.ID, sc.ID)
	}
}

func (h *typedHelpers) emitStructFuncs(b *bytes.Buffer) {
	for _, sc := range h.sortedStructs() {
		fmt.Fprintf(b, "func fromMap_%s(m map[string]any) %s {\n", sc.ID, sc.GoType)
		fmt.Fprintf(b, "\tvar x %s\n", sc.GoType)
		for _, f := range sc.Fields {
			if _, ok := underlyingType(f.Type).(*types.Signature); ok {
				if isCommandSignature(f.Type) {
					fmt.Fprintf(b, "\tif raw, ok := m[%q]; ok {\n\t\tx.%s = commandFromAny(raw)\n\t}\n", f.Name, f.Name)
				}
				continue
			}
			cf := h.convs[typeKey(f.Type)]
			fmt.Fprintf(b, "\tif raw, ok := m[%q]; ok {\n\t\tx.%s = conv_%s(raw)\n\t}\n", f.Name, f.Name, cf.ID)
		}
		b.WriteString("\treturn x\n}\n\n")

		fmt.Fprintf(b, "func toMap_%s(x %s) map[string]any {\n", sc.ID, sc.GoType)
		b.WriteString("\tm := make(map[string]any)\n")
		for _, f := range sc.Fields {
			if _, ok := underlyingType(f.Type).(*types.Signature); ok {
				continue
			}
			if _, _, ok := sliceStructBase(f.Type); ok {
				sl := h.slices[typeKey(f.Type)]
				fmt.Fprintf(b, "\tm[%q] = toMaps_%s(x.%s)\n", f.Name, sl.ID, f.Name)
				continue
			}
			if _, ok := underlyingType(f.Type).(*types.Slice); ok {
				fmt.Fprintf(b, "\t{\n\t\tout := make([]any, 0, len(x.%s))\n\t\tfor i := range x.%s {\n\t\t\tout = append(out, x.%s[i])\n\t\t}\n\t\tm[%q] = out\n\t}\n", f.Name, f.Name, f.Name, f.Name)
				continue
			}
			fmt.Fprintf(b, "\tm[%q] = x.%s\n", f.Name, f.Name)
		}
		b.WriteString("\treturn m\n}\n\n")
	}
}

func (h *typedHelpers) emitConvFuncs(b *bytes.Buffer) {
	for _, cf := range h.sortedConvs() {
		gt := cf.GoType
		named := isNamedType(cf.Type)
		fmt.Fprintf(b, "func conv_%s(v any) %s {\n", cf.ID, gt)
		switch u := underlyingType(cf.Type).(type) {
		case *types.Basic:
			switch {
			case u.Kind() == types.Bool:
				if named {
					fmt.Fprintf(b, "\tif x, ok := v.(%s); ok {\n\t\treturn x\n\t}\n", gt)
				}
				b.WriteString("\tif x, ok := v.(bool); ok {\n\t\treturn " + convertToNamed("x", gt, named) + "\n\t}\n")
				fmt.Fprintf(b, "\tvar zero %s\n\treturn zero\n", gt)
			case u.Kind() == types.String:
				if named {
					fmt.Fprintf(b, "\tif x, ok := v.(%s); ok {\n\t\treturn x\n\t}\n", gt)
				}
				b.WriteString("\tif x, ok := v.(string); ok {\n\t\treturn " + convertToNamed("x", gt, named) + "\n\t}\n")
				fmt.Fprintf(b, "\tvar zero %s\n\treturn zero\n", gt)
			case u.Info()&types.IsInteger != 0 && u.Info()&types.IsUnsigned != 0:
				fmt.Fprintf(b, "\tif n, ok := coerceUintAny(v); ok {\n\t\treturn %s(n)\n\t}\n", gt)
				fmt.Fprintf(b, "\tvar zero %s\n\treturn zero\n", gt)
			case u.Info()&types.IsInteger != 0:
				fmt.Fprintf(b, "\treturn %s(coerceIntAny(v))\n", gt)
			case u.Info()&types.IsFloat != 0:
				if named {
					fmt.Fprintf(b, "\tif x, ok := v.(%s); ok {\n\t\treturn x\n\t}\n", gt)
				}
				fmt.Fprintf(b, "\treturn %s(coerceFloat(v))\n", gt)
			default:
				fmt.Fprintf(b, "\tx, _ := v.(%s)\n\treturn x\n", gt)
			}
		case *types.Signature:
			if isCommandSignature(cf.Type) {
				b.WriteString("\treturn commandFromAny(v)\n")
			} else {
				fmt.Fprintf(b, "\tvar zero %s\n\treturn zero\n", gt)
			}
		case *types.Interface:
			if u.Empty() {
				b.WriteString("\treturn v\n")
			} else {
				fmt.Fprintf(b, "\tx, _ := v.(%s)\n\treturn x\n", gt)
			}
		case *types.Slice:
			if _, _, ok := sliceStructBase(cf.Type); ok {
				sl := h.slices[typeKey(cf.Type)]
				b.WriteString("\titems, ok := v.([]any)\n")
				fmt.Fprintf(b, "\tif !ok {\n\t\tvar zero %s\n\t\treturn zero\n\t}\n", gt)
				fmt.Fprintf(b, "\treturn fromMapsSlice_%s(items)\n", sl.ID)
			} else {
				elemT := types.Unalias(u.Elem())
				ecf := h.convs[typeKey(elemT)]
				b.WriteString("\titems, ok := v.([]any)\n")
				fmt.Fprintf(b, "\tif !ok {\n\t\tvar zero %s\n\t\treturn zero\n\t}\n", gt)
				fmt.Fprintf(b, "\tout := make(%s, 0, len(items))\n", gt)
				fmt.Fprintf(b, "\tfor _, it := range items {\n\t\tout = append(out, conv_%s(it))\n\t}\n", ecf.ID)
				b.WriteString("\treturn out\n")
			}
		case *types.Pointer, *types.Map, *types.Array, *types.Struct:
			fmt.Fprintf(b, "\tx, _ := v.(%s)\n\treturn x\n", gt)
		default:
			fmt.Fprintf(b, "\tvar zero %s\n\treturn zero\n", gt)
		}
		b.WriteString("}\n\n")
	}
}
