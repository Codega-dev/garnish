package gowrite

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	pathpkg "path"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	glimcatalog "github.com/ricochet2200/glimmer/catalog"
)

// glimmerModule is the module path every glimmer package import hangs off.
const glimmerModule = "github.com/ricochet2200/glimmer"

// garnishModule is the module path of garnish's own packages.
const garnishModule = "example.com/garnish"

// valueImportPaths maps a package qualifier that emitted code can reference
// to its import path, for the qualifiers that no catalog widget names:
// values, types and helpers the emitters write beside the constructors
// (theme.ColorRef, selection.Single, predicate.SliceSchema, time.Second,
// color.RGBA, databinding.Bind, …). Qualifiers that name a widget package
// resolve through catalog.Widget.ImportPath instead — see importPathFor,
// the single qualifier-to-path mapping. Nothing here decides WHETHER a
// package is imported; only the parsed emitted code does.
var valueImportPaths = func() map[string]string {
	m := map[string]string{
		"color":    "image/color",
		"context":  "context",
		"strings":  "strings",
		"time":     "time",
		"material": catalog.MaterialImportPath,
		"uml":      catalog.UMLImportPath,
		// garnish's binding runtime. Its widget-bearing packages
		// (widgets, cards, pages) resolve through the registry instead.
		"models":      garnishModule + "/app/models",
		"ops":         garnishModule + "/app/ops",
		"gqlsource":   garnishModule + "/app/server/gqlsource",
		"databinding": garnishModule + "/app/databinding",
		"appsettings": garnishModule + "/app/appsettings",
		"authstate":   garnishModule + "/app/authstate",
	}
	for _, p := range []string{
		"catalog", "command", "conditions", "core", "data", "dialogs",
		"display", "dock", "editors", "layout", "menus", "predicate",
		"prompts", "render", "selection", "theme",
	} {
		m[p] = glimmerModule + "/" + p
	}
	return m
}()

// importPathFor resolves a package qualifier to its import path. A project
// widget in reg (one glimmer's catalog doesn't ship) lives in the garnish
// package of that name; a glimmer catalog widget that declares the qualifier
// supplies it (ImportPath, defaulting to the glimmer module path plus "/" plus
// the qualifier); every other qualifier comes from valueImportPaths. Project
// widgets are checked first because glimmer ships a "cards" package too.
func importPathFor(reg *catalog.Registry, qualifier string) (string, bool) {
	for _, t := range reg.Types() {
		e := reg.Get(t)
		if e == nil || e.Qualifier != qualifier || reg.IsRootStandIn(t) {
			continue
		}
		if _, shipped := glimcatalog.Get(e.Type); !shipped {
			return garnishModule + "/" + qualifier, true
		}
	}
	for _, w := range glimcatalog.All() {
		if w.Qualifier != qualifier {
			continue
		}
		if w.ImportPath != "" {
			return w.ImportPath, true
		}
		return glimmerModule + "/" + qualifier, true
	}
	p, ok := valueImportPaths[qualifier]
	return p, ok
}

// referencedQualifiers parses emitted declarations and returns the package
// qualifiers they reference: identifiers used as the X of a selector that
// resolve to nothing in the snippet. A local variable that happens to share a
// package's name (a widget with id "data") is resolved by the parser and so is
// not reported; a name inside a string or comment never is.
func referencedQualifiers(snippet string) []string {
	f, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+snippet, 0)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
				seen[id.Name] = true
			}
		}
		return true
	})
	out := make([]string, 0, len(seen))
	for q := range seen {
		out = append(out, q)
	}
	sort.Strings(out)
	return out
}

// importsFor returns the sorted import paths the emitted snippets need. A
// qualifier equal to packageName is skipped: constructors that live in the
// file's own package are emitted unqualified, and a package may not import
// itself.
func importsFor(reg *catalog.Registry, packageName string, snippets ...string) []string {
	seen := map[string]bool{}
	var paths []string
	for _, s := range snippets {
		for _, q := range referencedQualifiers(s) {
			if q == packageName {
				continue
			}
			if p, ok := importPathFor(reg, q); ok && !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
	}
	sort.Strings(paths)
	return paths
}

// pruneUnusedImports removes the imports of src that nothing in the file
// references any more. The old Build may have been the only user of a package
// the new one does not need (`input.SetVariant(theme.TextInputOutlined)`
// becomes `catalog.ApplyVariant(…)`), and Go refuses a file with an unused
// import. Only paths whose package name is their last element are considered —
// glimmer's and garnish's packages and the emitter's value packages — so an
// import whose name the path does not show (ebiten/v2, yaml.v3) is never
// mistaken for unused. Blank, dot and renamed imports are the author's and stay.
func pruneUnusedImports(filename string, src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse for unused imports: %w", err)
	}
	used := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
				used[id.Name] = true
			}
		}
		return true
	})
	known := map[string]bool{}
	for _, p := range valueImportPaths {
		known[p] = true
	}
	type cut struct{ start, end int }
	var cuts []cut
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || imp.Name != nil {
			continue
		}
		if !known[path] && !strings.HasPrefix(path, glimmerModule+"/") && !strings.HasPrefix(path, garnishModule+"/") {
			continue
		}
		if used[pathpkg.Base(path)] {
			continue
		}
		start, end := fset.Position(imp.Pos()).Offset, fset.Position(imp.End()).Offset
		if imp.Doc != nil {
			start = fset.Position(imp.Doc.Pos()).Offset
		}
		if imp.Comment != nil {
			end = fset.Position(imp.Comment.End()).Offset
		}
		cuts = append(cuts, cut{start, end})
	}
	if len(cuts) == 0 {
		return src, nil
	}
	var out bytes.Buffer
	last := 0
	for _, c := range cuts {
		out.Write(src[last:c.start])
		last = c.end
	}
	out.Write(src[last:])
	return out.Bytes(), nil
}

// unqualifyOwnPackage drops the "<pkg>." qualifier from every package-qualified
// name in src: a file in package inputs names its own SelectableIndicatorCard
// bare, since a package cannot import itself. Constructors are already emitted
// unqualified (sourcetrip.EmitInPackage); this covers the values the setter
// emit spells with the widget's package (an enum constant, a signal payload
// type). A token is cut only where it opens a selector (not `x.inputs.Y`) and
// never inside a string or comment, which the scanner skips.
func unqualifyOwnPackage(src, pkg string) string {
	if pkg == "" || !strings.Contains(src, pkg+".") {
		return src
	}
	b := []byte(src)
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(b))
	var s scanner.Scanner
	s.Init(file, b, nil, 0)
	var cuts []int
	prev := token.ILLEGAL
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.IDENT && lit == pkg && prev != token.PERIOD {
			if off := file.Offset(pos); off+len(pkg) < len(b) && b[off+len(pkg)] == '.' {
				cuts = append(cuts, off)
			}
		}
		prev = tok
	}
	if len(cuts) == 0 {
		return src
	}
	var out strings.Builder
	last := 0
	for _, off := range cuts {
		out.Write(b[last:off])
		last = off + len(pkg) + 1
	}
	out.Write(b[last:])
	return out.String()
}

// isStdlibPath reports whether an import path belongs to the standard library
// (no dot in its first element).
func isStdlibPath(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return !strings.Contains(first, ".")
}

// importBlock renders paths as the body of an import declaration: standard
// library first, a blank line, then everything else.
func importBlock(paths []string) string {
	var std, other []string
	for _, p := range paths {
		if isStdlibPath(p) {
			std = append(std, p)
		} else {
			other = append(other, p)
		}
	}
	var b strings.Builder
	for _, p := range std {
		b.WriteString("\t" + strconv.Quote(p) + "\n")
	}
	if len(std) > 0 && len(other) > 0 {
		b.WriteString("\n")
	}
	for _, p := range other {
		b.WriteString("\t" + strconv.Quote(p) + "\n")
	}
	return b.String()
}
