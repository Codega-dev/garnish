package variantio

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

// This file changes a variants file. It writes only what is another one than the app
// loaded; the rest stays byte for byte, so what this version does not understand is safe.

// Same reports whether a file would hold a and b alike. Who owns them does not count.
func Same(a, b catalog.Variant) bool {
	a.Owner, b.Owner = "", ""
	return emitVariant(a, Package{}) == emitVariant(b, Package{})
}

type variantKey struct{ base, name string }

func keyOf(v catalog.Variant) variantKey { return variantKey{v.Base, v.Name} }

// Update returns src, a variants file of pkg or nil for none, with the difference between
// was, the variants that the app has loaded from it, and now, those it should hold. It is
// nil when nothing is left in the file.
//
// **invariant:** without a difference src comes back as it is. A variant goes only when it
// is in was and not in now; one that was not loaded, or that is no variant this version
// understands, stays.
//
// **On error:** the file must stay as it is: a change would lose something in it.
func Update(pkg Package, src []byte, was, now []catalog.Variant) ([]byte, error) {
	loaded := map[variantKey]catalog.Variant{}
	for _, v := range was {
		loaded[keyOf(v)] = v
	}
	gone := maps.Clone(loaded)
	for _, v := range now {
		delete(gone, keyOf(v))
	}
	put := slices.DeleteFunc(slices.Clone(FilterForPackage(pkg, now)), func(v catalog.Variant) bool {
		before, ok := loaded[keyOf(v)]
		return ok && Same(before, v)
	})
	switch {
	case len(put) == 0 && len(gone) == 0:
		return src, nil
	case src == nil && len(put) == 0:
		return nil, nil
	case src == nil:
		return EmitChecked(pkg, put)
	}
	if err := CheckColorTokens(put); err != nil {
		return nil, err
	}
	out, err := splice(pkg, src, loaded, put, gone)
	if err != nil {
		return nil, err
	}
	if f, err := parser.ParseFile(token.NewFileSet(), "", out, 0); err == nil && nothingIn(f) {
		return nil, nil
	}
	return out, nil
}

// nothingIn reports whether f has only imports and an init that does nothing.
func nothingIn(f *ast.File) bool {
	return !slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
		if fn, ok := d.(*ast.FuncDecl); ok {
			return fn.Name.Name != "init" || fn.Body == nil || len(fn.Body.List) > 0
		}
		return d.(*ast.GenDecl).Tok != token.IMPORT
	})
}

// textEdit replaces src[from:to].
type textEdit struct {
	from, to int
	text     string
}

func applyEdits(src []byte, edits []textEdit) []byte {
	slices.SortStableFunc(edits, func(a, b textEdit) int { return cmp.Compare(a.from, b.from) })
	var out []byte
	at := 0
	for _, e := range edits {
		out = append(append(out, src[at:e.from]...), e.text...)
		at = e.to
	}
	return append(out, src[at:]...)
}

// splice puts variants into the file src, in place of those of the same name or in order,
// and takes gone out. loaded are those that the app has seen in it.
func splice(pkg Package, src []byte, loaded map[variantKey]catalog.Variant, put []catalog.Variant, gone map[variantKey]catalog.Variant) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("its variants cannot be changed, as it does not parse: %w", err)
	}
	used := qualifiersIn(f)
	names := readQualifiers(f)
	offset := func(p token.Pos) int { return fset.Position(p).Offset }
	type entry struct {
		variantKey
		textEdit // its lines
		lit      *ast.CompositeLit
	}
	var entries []entry
	end := -1
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "init" || fn.Recv != nil || fn.Body == nil {
			continue
		}
		for _, stmt := range fn.Body.List {
			if lit := registeredLit(stmt); lit != nil {
				from, to := linesOf(src, offset(stmt.Pos()), offset(stmt.End()))
				entries = append(entries, entry{keyOf(decodeVariant(lit)), textEdit{from: from, to: to}, lit})
			}
		}
		end, _ = linesOf(src, offset(fn.Body.Rbrace), offset(fn.Body.Rbrace))
	}
	head, tail := "", "" // of what goes in at the end
	switch {
	case end < 0:
		end, head, tail = len(src), "\nfunc init() {\n", "}\n"
	case src[end-1] != '\n':
		head = "\n" // the init is one line
	}

	var edits []textEdit
	for _, e := range entries {
		if _, ok := gone[e.variantKey]; ok {
			edits = append(edits, e.textEdit)
		}
	}
	put = slices.Clone(put)
	slices.SortStableFunc(put, func(a, b catalog.Variant) int {
		return cmp.Or(cmp.Compare(a.Base, b.Base), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Owner, b.Owner))
	})
	for _, v := range put {
		k, text := keyOf(v), "\t"+named("catalog.RegisterVariant("+emitVariant(v, pkg)+")", names)+"\n"
		at, found := textEdit{from: end, to: end}, false
		for _, e := range entries {
			switch {
			case e.variantKey == k && Same(decodeVariant(e.lit), v) && !loses(e.lit):
				found, text = true, "" // it is there already
			case e.variantKey == k:
				if _, ok := loaded[k]; !ok {
					return nil, fmt.Errorf("it has another variant %s/%s already: give yours another name", k.base, k.name)
				}
				if loses(e.lit) {
					return nil, fmt.Errorf("variant %s/%s has settings in it that this version of the app does not know, and would lose", k.base, k.name)
				}
				edits = append(edits, textEdit{e.from, e.to, text})
				found, text = true, "" // a second one of that name goes
			case !found && at.from == end && (e.base > k.base || e.base == k.base && e.name > k.name):
				at.from, at.to = e.from, e.from
			}
		}
		if !found {
			edits = append(edits, textEdit{at.from, at.to, text})
		}
	}
	if slices.ContainsFunc(edits, func(e textEdit) bool { return e.from == end }) {
		edits = slices.Insert(edits, 0, textEdit{end, end, head})
		edits = append(edits, textEdit{end, end, tail})
	}
	return withImports(used, applyEdits(src, edits), names)
}

// linesOf widens src[from:to] to whole lines, with a comment behind it, if nothing else is
// on them.
func linesOf(src []byte, from, to int) (int, int) {
	start := strings.LastIndexByte(string(src[:from]), '\n') + 1
	if strings.TrimSpace(string(src[start:from])) != "" {
		return from, to
	}
	rest, _, more := strings.Cut(string(src[to:]), "\n")
	if s := strings.TrimSpace(rest); s != "" && !strings.HasPrefix(s, "//") {
		return start, to
	}
	to += len(rest)
	if more {
		to++
	}
	return start, to
}

// loses reports whether writing the variant of lit anew would lose something in it: a
// setting that Parse does not read or Emit does not write, or a value that is not spelled
// out, like a constant of the project.
func loses(lit *ast.CompositeLit) bool {
	again, err := parser.ParseExpr(emitVariant(decodeVariant(lit), Package{}))
	return err != nil || !keeps(lit, again)
}

// keeps reports whether now, which Emit wrote after Parse read was, says all that was says.
// It is nil where Emit wrote nothing.
func keeps(was, now ast.Expr) bool {
	lit, now := unwrapCompositeLit(was), ast.Unparen(now)
	if lit == nil {
		return keepsValue(ast.Unparen(was), now)
	}
	left := map[string]ast.Expr{}
	at := func(i int, e ast.Expr) (string, ast.Expr) {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			return cmp.Or(identName(kv.Key), stringLit(kv.Key)), kv.Value
		}
		return strconv.Itoa(i), e
	}
	if to := unwrapCompositeLit(now); to != nil {
		for i, e := range to.Elts {
			k, v := at(i, e)
			left[k] = v
		}
	}
	for i, e := range lit.Elts {
		k, v := at(i, e)
		_, keyed := e.(*ast.KeyValueExpr)
		switch {
		case !keyed && left[k] == nil: // an element that Emit drops was not understood
			return false
		case k == "Base" && stringLit(v) != "": // it may have the name of before
		case !keeps(v, left[k]):
			return false
		}
	}
	return true
}

func keepsValue(was, now ast.Expr) bool {
	switch x := was.(type) {
	case *ast.BasicLit, *ast.UnaryExpr:
		v := decodeScalar(x)
		if now == nil {
			return v == "" || v == 0 || v == 0.0
		}
		if _, isConst := constName(now); isConst {
			return v != nil // it was read as the number of that constant
		}
		again := decodeScalar(now)
		if i, ok := v.(int); ok && v != again {
			return float64(i) == again
		}
		return v != nil && v == again
	case *ast.CallExpr: // of theme.ColorToken or theme.DimToken
		from, to := tokenArg(x), tokenArg(now)
		if token, legacy := theme.LegacyColorToken(from); legacy {
			from = string(token)
		}
		return from != "" && from == to
	}
	name, ok := constName(was)
	if now == nil {
		return name == "false"
	}
	again, _ := constName(now)
	return ok && name == again
}

// constName is the name of a constant, without its package.
func constName(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name, true
	case *ast.SelectorExpr:
		return x.Sel.Name, true
	}
	return "", false
}

// knownImports maps the qualifiers that Emit writes to their packages.
var knownImports = func() map[string]string {
	out := maps.Clone(enumPkgImports)
	out["catalog"] = glimmerModule + "/catalog"
	out["color"] = "image/color"
	return out
}()

// qualifiersIn are the names in f that stand for a package.
func qualifiersIn(f *ast.File) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
				out[id.Name] = true
			}
		}
		return true
	})
	return out
}

// importOf is the path of imp and the name that the file calls it by.
func importOf(imp *ast.ImportSpec) (importPath, name string) {
	importPath, _ = strconv.Unquote(imp.Path.Value)
	if imp.Name != nil {
		return importPath, imp.Name.Name
	}
	return importPath, path.Base(importPath)
}

// readQualifiers gives the known packages in f the names that Emit writes, whatever f calls
// them, and a package of the project that is called like one of them another name. It
// returns the name in f of each that has another one there, or can have.
func readQualifiers(f *ast.File) map[string]string {
	names, read := map[string]string{}, map[string]string{}
	for _, imp := range f.Imports {
		p, name := importOf(imp)
		if knownImports[name] != "" && knownImports[name] != p {
			names[name], read[name] = "glimmer"+name, "the project's "+name
		}
	}
	for _, imp := range f.Imports {
		p, name := importOf(imp)
		if known := path.Base(p); knownImports[known] == p && known != name && name != "." && name != "_" {
			names[known], read[name] = name, known
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && read[id.Name] != "" {
				id.Name = read[id.Name]
			}
		}
		return true
	})
	return names
}

// named is an expression that Emit wrote with the names of a file for the packages.
func named(expr string, names map[string]string) string {
	e, err := parser.ParseExpr(expr)
	if err != nil || len(names) == 0 {
		return expr
	}
	var edits []textEdit
	ast.Inspect(e, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && names[id.Name] != "" {
				edits = append(edits, textEdit{int(id.Pos()) - 1, int(id.End()) - 1, names[id.Name]})
			}
		}
		return true
	})
	return string(applyEdits([]byte(expr), edits))
}

// withImports gives src the imports of what Emit writes, by names, and takes out those that
// nothing needs any more, now that src uses less than used. All else of them stays.
func withImports(used map[string]bool, src []byte, names map[string]string) ([]byte, error) {
	f, _, err := parseChanged(src)
	if err != nil {
		return nil, err
	}
	need := qualifiersIn(f)
	var gone []string
	for _, imp := range f.Imports {
		p, name := importOf(imp)
		if known := knownImports[path.Base(p)] == p; !need[name] && (used[name] || known && name != "." && name != "_") {
			gone = append(gone, imp.Path.Value)
		}
		delete(need, name)
	}
	for _, p := range gone {
		if src, err = dropImport(src, p); err != nil {
			return nil, err
		}
	}
	for _, known := range slices.Sorted(maps.Keys(knownImports)) {
		name, line := known, strconv.Quote(knownImports[known])
		if names[known] != "" {
			name, line = names[known], names[known]+" "+line
		}
		if need[name] {
			if src, err = addImport(src, line, knownImports[known]); err != nil {
				return nil, err
			}
		}
	}
	return src, nil
}

func parseChanged(src []byte) (*ast.File, func(token.Pos) int, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, nil, fmt.Errorf("the changed file does not parse: %w", err)
	}
	return f, func(p token.Pos) int { return fset.Position(p).Offset }, nil
}

func importDecls(f *ast.File) []*ast.GenDecl {
	var out []*ast.GenDecl
	for _, d := range f.Decls {
		if gen, ok := d.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			out = append(out, gen)
		}
	}
	return out
}

// dropImport takes the import of quoted, a path in quotes, out of src, and the import
// declaration with it when nothing is left there.
func dropImport(src []byte, quoted string) ([]byte, error) {
	f, offset, err := parseChanged(src)
	if err != nil {
		return nil, err
	}
	for _, gen := range importDecls(f) {
		at := slices.IndexFunc(gen.Specs, func(s ast.Spec) bool { return s.(*ast.ImportSpec).Path.Value == quoted })
		if at < 0 {
			continue
		}
		var from, to int
		if commented := slices.ContainsFunc(f.Comments, func(c *ast.CommentGroup) bool {
			return c.Pos() > gen.Lparen && c.End() < gen.Rparen
		}); len(gen.Specs) > 1 || commented {
			spec := gen.Specs[at]
			from, to = linesOf(src, offset(spec.Pos()), offset(spec.End()))
			if bytes.HasSuffix(src[:from], []byte("(\n")) || bytes.HasSuffix(src[:from], []byte("\n\n")) {
				to += len(src[to:]) - len(bytes.TrimLeft(src[to:], "\n")) // its group is gone
			}
		} else {
			from, to = linesOf(src, offset(gen.Pos()), offset(gen.End()))
		}
		return applyEdits(src, []textEdit{{from, to, ""}}), nil
	}
	return src, nil
}

// addImport puts line, an import of importPath, into src: in its place in the group of the
// standard library or in that of the others.
func addImport(src []byte, line, importPath string) ([]byte, error) {
	f, offset, err := parseChanged(src)
	if err != nil {
		return nil, err
	}
	isStd := func(p string) bool {
		first, _, _ := strings.Cut(p, "/")
		return !strings.Contains(first, ".")
	}
	_, at := linesOf(src, offset(f.Package), offset(f.Name.End()))
	text := "\nimport (\n\t" + line + "\n)\n"
	for _, gen := range importDecls(f) {
		if !gen.Lparen.IsValid() {
			_, at = linesOf(src, offset(gen.Pos()), offset(gen.End()))
			text = "import " + line + "\n"
			continue
		}
		var before, after *ast.ImportSpec
		for _, s := range gen.Specs {
			imp := s.(*ast.ImportSpec)
			switch p, _ := importOf(imp); {
			case isStd(p) != isStd(importPath):
			case p < importPath:
				before = imp
			case after == nil:
				after = imp
			}
		}
		text = "\t" + line + "\n"
		switch {
		case before != nil:
			_, at = linesOf(src, offset(before.Pos()), offset(before.End()))
		case after != nil:
			pos := after.Pos()
			if after.Doc != nil {
				pos = after.Doc.Pos()
			}
			at, _ = linesOf(src, offset(pos), offset(pos))
		case isStd(importPath):
			_, at = linesOf(src, offset(gen.Pos()), offset(gen.Lparen)+1)
			if len(gen.Specs) > 0 {
				text += "\n"
			}
		default:
			at, _ = linesOf(src, offset(gen.Rparen), offset(gen.Rparen))
			if len(gen.Specs) > 0 {
				text = "\n" + text
			}
		}
		break
	}
	if at > 0 && src[at-1] != '\n' {
		text = "\n" + text
	}
	return applyEdits(src, []textEdit{{at, at, text}}), nil
}
