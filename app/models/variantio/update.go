package variantio

import (
	"cmp"
	"errors"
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
	if end < 0 {
		return nil, errors.New("its variants cannot be changed, as it has no init")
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
		k, text := keyOf(v), "\tcatalog.RegisterVariant("+emitVariant(v, pkg)+")\n"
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
	return withImports(applyEdits(src, edits))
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

// loses reports whether lit has something that Parse does not read or Emit does not write,
// so that writing the variant anew would lose it.
func loses(lit *ast.CompositeLit) bool {
	v := decodeVariant(lit)
	v.Owner = ""
	again, err := parser.ParseExpr(emitVariant(v, Package{}))
	if err != nil {
		return true
	}
	left := settingsIn(again)
	for name, n := range settingsIn(lit) {
		if name != "Owner" && n > left[name] {
			return true
		}
	}
	return false
}

// settingsIn counts the keys in a literal, and as "" the elements without one.
func settingsIn(e ast.Expr) map[string]int {
	out := map[string]int{}
	ast.Inspect(e, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				out[""]++
				continue
			}
			out[cmp.Or(identName(kv.Key), stringLit(kv.Key))]++
		}
		return true
	})
	return out
}

// knownImports maps the qualifiers that Emit writes to their packages.
var knownImports = func() map[string]string {
	out := maps.Clone(enumPkgImports)
	out["catalog"] = glimmerModule + "/catalog"
	out["color"] = "image/color"
	return out
}()

// withImports gives src the imports that what Emit writes needs, and takes those of them
// out that nothing needs any more. Other imports stay.
func withImports(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return nil, fmt.Errorf("the changed file does not parse: %w", err)
	}
	need := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil && knownImports[id.Name] != "" {
				need[id.Name] = true
			}
		}
		return true
	})
	changed := false
	var std, others []string
	add := func(line, importPath string) {
		if first, _, _ := strings.Cut(importPath, "/"); strings.Contains(first, ".") {
			others = append(others, line)
		} else {
			std = append(std, line)
		}
	}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		name, line := path.Base(p), imp.Path.Value
		if imp.Name != nil {
			name, line = imp.Name.Name, imp.Name.Name+" "+line
		} else if knownImports[name] == p && !need[name] {
			changed = true
			continue
		}
		delete(need, name)
		add(line, p)
	}
	for name := range need {
		changed = true
		add(strconv.Quote(knownImports[name]), knownImports[name])
	}
	if !changed {
		return src, nil
	}

	byPath := func(a, b string) int {
		return cmp.Compare(a[strings.IndexByte(a, '"'):], b[strings.IndexByte(b, '"'):])
	}
	slices.SortFunc(std, byPath)
	slices.SortFunc(others, byPath)
	var b strings.Builder
	for _, group := range [][]string{std, others} {
		if b.Len() > 0 && len(group) > 0 {
			b.WriteString("\n")
		}
		for _, line := range group {
			b.WriteString("\t" + line + "\n")
		}
	}
	block := ""
	if b.Len() > 0 {
		block = "import (\n" + b.String() + ")\n"
	}
	offset := func(p token.Pos) int { return fset.Position(p).Offset }
	var edits []textEdit
	for _, d := range f.Decls {
		if gen, ok := d.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			from, to := linesOf(src, offset(gen.Pos()), offset(gen.End()))
			edits = append(edits, textEdit{from, to, block})
			block = ""
		}
	}
	if len(edits) == 0 {
		_, at := linesOf(src, offset(f.Package), offset(f.Name.End()))
		edits = append(edits, textEdit{at, at, "\n" + block})
	}
	return applyEdits(src, edits), nil
}
