package main

import (
	"bytes"
	"fmt"
	"go/types"
)

type structGen struct {
	named    *types.Named
	st       *types.Struct
	suffix   string
	structFn string
	fieldFn  string
	valueFn  string
}

type decodeGen struct {
	im         *importSet
	structs    []*structGen
	byNamed    map[*types.Named]*structGen
	valueNames map[string]string
	helpers    bytes.Buffer
	arrayBuf   bytes.Buffer
	arrayNames map[string]string
}

func newDecodeGen(im *importSet, roots ...*types.Named) *decodeGen {
	dg := &decodeGen{
		im:         im,
		byNamed:    map[*types.Named]*structGen{},
		valueNames: map[string]string{},
		arrayNames: map[string]string{},
	}
	for _, r := range roots {
		dg.collect(r)
	}
	counts := map[string]int{}
	for _, g := range dg.structs {
		counts[g.named.Obj().Name()]++
	}
	for _, g := range dg.structs {
		suf := g.named.Obj().Name()
		if counts[suf] > 1 && g.named.Obj().Pkg() != nil {
			suf = exportName(g.named.Obj().Pkg().Name()) + suf
		}
		g.suffix = suf
		g.structFn = "decodeStruct" + suf
		g.fieldFn = "decode" + suf + "Field"
		g.valueFn = "decodeValue" + suf
	}
	for _, g := range dg.structs {
		dg.valueNames[typeKey(g.named)] = g.valueFn
	}
	return dg
}

func (dg *decodeGen) collect(t types.Type) {
	t = types.Unalias(t)
	switch tt := t.(type) {
	case *types.Pointer:
		dg.collect(tt.Elem())
	case *types.Slice:
		dg.collect(tt.Elem())
	case *types.Array:
		dg.collect(tt.Elem())
	case *types.Named:
		st, ok := tt.Underlying().(*types.Struct)
		if !ok {
			return
		}
		if _, exists := dg.byNamed[tt]; exists {
			return
		}
		g := &structGen{named: tt, st: st}
		dg.byNamed[tt] = g
		dg.structs = append(dg.structs, g)
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			if !f.Exported() {
				continue
			}
			dg.collect(f.Type())
		}
	}
}

func (dg *decodeGen) emitDecode(out *bytes.Buffer) {
	for _, g := range dg.structs {
		dg.emitStruct(g, out)
	}
	out.Write(dg.helpers.Bytes())
	out.Write(dg.arrayBuf.Bytes())
}

func (dg *decodeGen) emitStruct(g *structGen, out *bytes.Buffer) {
	p := func(format string, args ...any) { fmt.Fprintf(out, format, args...) }
	typeStr := dg.im.typeString(g.named)
	st := g.st

	p("// %s decodes a %s composite literal into dst.\n", g.structFn, typeStr)
	p("func %s(fset *token.FileSet, lit *ast.CompositeLit, dst *%s) error {\n", g.structFn, typeStr)
	p("\tfor _, elt := range lit.Elts {\n")
	p("\t\tkv, ok := elt.(*ast.KeyValueExpr)\n")
	p("\t\tif !ok {\n")
	p("\t\t\treturn fmt.Errorf(\"%%s: expected Field: value, not a positional element\", posOf(fset, elt))\n")
	p("\t\t}\n")
	p("\t\tident, ok := kv.Key.(*ast.Ident)\n")
	p("\t\tif !ok {\n")
	p("\t\t\treturn fmt.Errorf(\"%%s: field name must be a bare identifier\", posOf(fset, kv.Key))\n")
	p("\t\t}\n")
	p("\t\tif err := %s(fset, ident, kv.Value, dst); err != nil {\n", g.fieldFn)
	p("\t\t\treturn err\n")
	p("\t\t}\n")
	p("\t}\n")
	p("\treturn nil\n")
	p("}\n\n")

	p("// %s decodes one named field of %s from expr into dst.\n", g.fieldFn, typeStr)
	p("func %s(fset *token.FileSet, ident *ast.Ident, expr ast.Expr, dst *%s) error {\n", g.fieldFn, typeStr)
	p("\tswitch ident.Name {\n")
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		ft := f.Type()
		p("\tcase %q:\n", f.Name())
		if arr, ok := types.Unalias(ft).(*types.Array); ok {
			into := dg.arrayInto(arr)
			p("\t\tif err := %s(fset, expr, &dst.%s); err != nil {\n", into, f.Name())
			p("\t\t\treturn fmt.Errorf(\"%%s: %%w\", ident.Name, err)\n")
			p("\t\t}\n")
			p("\t\treturn nil\n")
			continue
		}
		if kind, bad := unsupportedKind(ft); bad {
			p("\t\treturn fmt.Errorf(\"%%s: %%s: unsupported field kind %s\", ident.Name, posOf(fset, expr))\n", kind)
			continue
		}
		fn := dg.valueDecoder(ft)
		p("\t\tv, err := %s(fset, expr)\n", fn)
		p("\t\tif err != nil {\n")
		p("\t\t\treturn fmt.Errorf(\"%%s: %%w\", ident.Name, err)\n")
		p("\t\t}\n")
		p("\t\tdst.%s = v\n", f.Name())
		p("\t\treturn nil\n")
	}
	p("\tdefault:\n")
	p("\t\treturn fmt.Errorf(\"%%s: unknown field %%s on %s\", posOf(fset, ident), ident.Name)\n", g.named.Obj().Name())
	p("\t}\n")
	p("}\n\n")

	p("// %s decodes a %s literal from expr.\n", g.valueFn, typeStr)
	p("func %s(fset *token.FileSet, expr ast.Expr) (%s, error) {\n", g.valueFn, typeStr)
	p("\tvar v %s\n", typeStr)
	p("\tlit, err := compositeLit(fset, expr)\n")
	p("\tif err != nil {\n\t\treturn v, err\n\t}\n")
	p("\treturn v, %s(fset, lit, &v)\n", g.structFn)
	p("}\n\n")
}

func (dg *decodeGen) arrayInto(arr *types.Array) string {
	key := typeKey(arr)
	if name, ok := dg.arrayNames[key]; ok {
		return name
	}
	name := "decodeInto" + typeSuffix(arr)
	dg.arrayNames[key] = name
	tStr := dg.im.typeString(arr)
	elem := arr.Elem()
	var b bytes.Buffer
	fmt.Fprintf(&b, "// %s decodes a %s literal into dst, filling supplied positions.\n", name, tStr)
	fmt.Fprintf(&b, "func %s(fset *token.FileSet, expr ast.Expr, dst *%s) error {\n", name, tStr)
	fmt.Fprintf(&b, "\tlit, err := compositeLit(fset, expr)\n\tif err != nil {\n\t\treturn err\n\t}\n")
	fmt.Fprintf(&b, "\tif len(lit.Elts) > %d {\n", arr.Len())
	fmt.Fprintf(&b, "\t\treturn fmt.Errorf(\"%%s: %%d elements provided for array of length %d\", posOf(fset, lit), len(lit.Elts))\n", arr.Len())
	fmt.Fprintf(&b, "\t}\n")
	fmt.Fprintf(&b, "\tfor i, e := range lit.Elts {\n")
	if dg.emitElementDecode(&b, "\t\t", "return", elem, "e") {
		fmt.Fprintf(&b, "\t\tdst[i] = v\n")
	}
	fmt.Fprintf(&b, "\t}\n\treturn nil\n}\n\n")
	dg.arrayBuf.Write(b.Bytes())
	return name
}

// emitElementDecode writes the body of a slice/array loop element decode. It
// reports whether the generated code declares v for the caller to store.
func (dg *decodeGen) emitElementDecode(b *bytes.Buffer, indent, errReturn string, elem types.Type, exprVar string) bool {
	if kind, bad := unsupportedKind(elem); bad {
		fmt.Fprintf(b, "%s%s fmt.Errorf(\"[%%d]: %%w\", i, fmt.Errorf(\"%%s: unsupported field kind %s\", posOf(fset, %s)))\n",
			indent, errReturn, kind, exprVar)
		return false
	}
	fn := dg.valueDecoder(elem)
	fmt.Fprintf(b, "%sv, err := %s(fset, %s)\n", indent, fn, exprVar)
	fmt.Fprintf(b, "%sif err != nil {\n", indent)
	fmt.Fprintf(b, "%s\t%s fmt.Errorf(\"[%%d]: %%w\", i, err)\n", indent, errReturn)
	fmt.Fprintf(b, "%s}\n", indent)
	return true
}

func (dg *decodeGen) unsupportedHelper(name string, t types.Type, kind string) string {
	tStr := dg.im.typeString(t)
	var b bytes.Buffer
	fmt.Fprintf(&b, "// %s decodes a %s literal (unsupported kind).\n", name, tStr)
	fmt.Fprintf(&b, "func %s(fset *token.FileSet, expr ast.Expr) (%s, error) {\n", name, tStr)
	fmt.Fprintf(&b, "\tvar zero %s\n", tStr)
	fmt.Fprintf(&b, "\treturn zero, fmt.Errorf(\"%%s: unsupported field kind %s\", posOf(fset, expr))\n", kind)
	fmt.Fprintf(&b, "}\n\n")
	return b.String()
}

func (dg *decodeGen) valueDecoder(t types.Type) string {
	key := typeKey(t)
	if isRGBA(t) {
		dg.valueNames[key] = "decodeRGBA"
		return "decodeRGBA"
	}
	if fn, ok := dg.valueNames[key]; ok {
		return fn
	}
	if n := namedStructOf(t); n != nil {
		if g, ok := dg.byNamed[n]; ok {
			dg.valueNames[key] = g.valueFn
			return g.valueFn
		}
	}
	if kind, bad := unsupportedKind(t); bad {
		name := "decodeValue" + typeSuffix(t)
		dg.valueNames[key] = name
		dg.helpers.WriteString(dg.unsupportedHelper(name, t, kind))
		return name
	}

	switch u := t.Underlying().(type) {
	case *types.Pointer:
		name := "decodeValue" + typeSuffix(t)
		dg.valueNames[key] = name
		elem := u.Elem()
		tStr := dg.im.typeString(t)
		var b bytes.Buffer
		fmt.Fprintf(&b, "// %s decodes a %s literal; nil stays nil.\n", name, tStr)
		fmt.Fprintf(&b, "func %s(fset *token.FileSet, expr ast.Expr) (%s, error) {\n", name, tStr)
		fmt.Fprintf(&b, "\tif isNil(expr) {\n\t\treturn nil, nil\n\t}\n")
		if kind, bad := unsupportedKind(elem); bad {
			fmt.Fprintf(&b, "\treturn nil, fmt.Errorf(\"%%s: unsupported field kind %s\", posOf(fset, stripAddr(expr)))\n", kind)
		} else {
			elemFn := dg.valueDecoder(elem)
			fmt.Fprintf(&b, "\tv, err := %s(fset, stripAddr(expr))\n", elemFn)
			fmt.Fprintf(&b, "\tif err != nil {\n\t\treturn nil, err\n\t}\n")
			fmt.Fprintf(&b, "\treturn &v, nil\n")
		}
		fmt.Fprintf(&b, "}\n\n")
		dg.helpers.Write(b.Bytes())
		return name

	case *types.Slice:
		name := "decodeValue" + typeSuffix(t)
		dg.valueNames[key] = name
		elem := u.Elem()
		tStr := dg.im.typeString(t)
		var b bytes.Buffer
		fmt.Fprintf(&b, "// %s decodes a %s literal.\n", name, tStr)
		fmt.Fprintf(&b, "func %s(fset *token.FileSet, expr ast.Expr) (%s, error) {\n", name, tStr)
		fmt.Fprintf(&b, "\tlit, err := compositeLit(fset, expr)\n\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		fmt.Fprintf(&b, "\tout := make(%s, len(lit.Elts))\n", tStr)
		fmt.Fprintf(&b, "\tfor i, e := range lit.Elts {\n")
		if dg.emitElementDecode(&b, "\t\t", "return nil,", elem, "e") {
			fmt.Fprintf(&b, "\t\tout[i] = v\n")
		}
		fmt.Fprintf(&b, "\t}\n\treturn out, nil\n}\n\n")
		dg.helpers.Write(b.Bytes())
		return name

	case *types.Array:
		name := "decodeValue" + typeSuffix(t)
		dg.valueNames[key] = name
		into := dg.arrayInto(u)
		tStr := dg.im.typeString(t)
		var b bytes.Buffer
		fmt.Fprintf(&b, "// %s decodes a %s literal.\n", name, tStr)
		fmt.Fprintf(&b, "func %s(fset *token.FileSet, expr ast.Expr) (%s, error) {\n", name, tStr)
		fmt.Fprintf(&b, "\tvar v %s\n", tStr)
		fmt.Fprintf(&b, "\terr := %s(fset, expr, &v)\n", into)
		fmt.Fprintf(&b, "\treturn v, err\n}\n\n")
		dg.helpers.Write(b.Bytes())
		return name

	case *types.Basic:
		kind := u.Kind()
		if types.Identical(t, types.Typ[kind]) {
			switch kind {
			case types.Int:
				dg.valueNames[key] = "decodeInt"
				return "decodeInt"
			case types.Float64:
				dg.valueNames[key] = "decodeFloat"
				return "decodeFloat"
			case types.String:
				dg.valueNames[key] = "decodeString"
				return "decodeString"
			case types.Bool:
				dg.valueNames[key] = "decodeBool"
				return "decodeBool"
			case types.Uint64:
				dg.valueNames[key] = "decodeUint"
				return "decodeUint"
			}
		}
		name := "decodeValue" + typeSuffix(t)
		dg.valueNames[key] = name
		base, zero := "", "0"
		switch {
		case kind >= types.Int && kind <= types.Int64:
			base = "decodeInt"
		case kind >= types.Uint && kind <= types.Uint64:
			base = "decodeUint"
		case kind == types.Float32 || kind == types.Float64:
			base = "decodeFloat"
		case kind == types.String:
			base, zero = "decodeString", `""`
		case kind == types.Bool:
			base, zero = "decodeBool", "false"
		default:
			dg.helpers.WriteString(dg.unsupportedHelper(name, t, u.Name()))
			return name
		}
		tStr := dg.im.typeString(t)
		var b bytes.Buffer
		fmt.Fprintf(&b, "// %s decodes a %s literal.\n", name, tStr)
		fmt.Fprintf(&b, "func %s(fset *token.FileSet, expr ast.Expr) (%s, error) {\n", name, tStr)
		fmt.Fprintf(&b, "\tv, err := %s(fset, expr)\n", base)
		fmt.Fprintf(&b, "\tif err != nil {\n\t\treturn %s, err\n\t}\n", zero)
		fmt.Fprintf(&b, "\treturn %s(v), nil\n", tStr)
		fmt.Fprintf(&b, "}\n\n")
		dg.helpers.Write(b.Bytes())
		return name
	}

	name := "decodeValue" + typeSuffix(t)
	dg.valueNames[key] = name
	dg.helpers.WriteString(dg.unsupportedHelper(name, t, fmt.Sprintf("%T", t)))
	return name
}

// generateThemeConfig emits app/themeconfig/fields_gen.go.
func generateThemeConfig(tokens, style, theme *types.Named) []byte {
	im := newImportSet()
	dg := newDecodeGen(im, tokens, style)

	var body bytes.Buffer
	dg.emitDecode(&body)

	pg := newPathGen(im, theme)
	pg.emit(&body)

	im.ensure("fmt", "go/ast", "go/token")
	return formatSource("themeconfig", "// Code generated by cmd/genthemefields; DO NOT EDIT.", body.Bytes(), im)
}
