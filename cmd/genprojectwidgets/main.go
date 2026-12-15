// genprojectwidgets walks the project's widgets/, cards/, and pages/
// directories for `.glimmer.go` files, parses each for its
// `func (recv *<Name>) Build()` method, and emits dispatch tables that
// let the canvas drop a "project widget", "project card", or "project
// page" and instantiate its live widget tree (via <pkg>.New<Name>())
// without runtime reflection.
//
// Two outputs are emitted:
//
//   - widgets dispatch (lives in app/projectwidgets/) — the canonical
//     name→builder map. Imports the widgets package directly.
//
//   - pages dispatch (lives in the pages package) — an init() that
//     registers each page's New<Name>() into the widgets map at startup.
//     Living in pages/ avoids an app/projectwidgets → pages →
//     app/projectwidgets import cycle.
//
// Run via `go generate ./app/projectwidgets/...`. The CI drift check
// in dispatch_drift_test.go re-runs this generator and asserts the
// committed files are current.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	glimmerExt  = ".glimmer.go"
	tableFile   = "glimmerfile_builders_generated.go"
	pagesImport = "example.com/garnish/pages"
)

// tableRoot is a module whose packages may hold a generated preview table.
type tableRoot struct{ Dir, Module string }

// findTables lists, sorted, the import path of every package under the roots
// that holds a glimmerfile_builders_generated.go (written by glimmer's
// cmd/genglimmerbuilders). A root that does not exist contributes nothing.
func findTables(roots []tableRoot) ([]string, error) {
	var out []string
	for _, r := range roots {
		if _, err := os.Stat(r.Dir); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		err := filepath.WalkDir(r.Dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				n := d.Name()
				if p != r.Dir && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Name() != tableFile {
				return nil
			}
			rel, err := filepath.Rel(r.Dir, filepath.Dir(p))
			if err != nil {
				return err
			}
			path := r.Module
			if rel != "." {
				path += "/" + filepath.ToSlash(rel)
			}
			out = append(out, path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

// builderEntry captures one `func (recv *<Name>) Build()` method we found
// in a project source directory.
type builderEntry struct {
	Name       string // receiver type name (e.g. "BaseStyle")
	ImportPath string // Go import path of the package the constructor lives in
	PkgName    string // package identifier (the `package <name>` clause)
	SourcePath string // project-relative path to the .glimmer.go file
	// (e.g. "pages/workflow.glimmer.go") so the runtime can open it for
	// editing. Derived from the scan-root's base name + file basename so
	// it's stable regardless of where `go generate` was invoked from.

	// Dialog is true when the page's struct embeds *dialogs.Dialog (a
	// dialog-authoring page). Such a page's constructor returns a value with
	// Dialog.Open / OpenIn promoted, so it can be opened as an overlay from a
	// signal — the connector's "Open dialog" action lists exactly these.
	Dialog bool
}

func main() {
	widgetsDir := flag.String("widgets", "widgets", "path to project widgets directory")
	cardsDir := flag.String("cards", "cards", "path to project cards directory")
	pagesDir := flag.String("pages", "pages", "path to project pages directory")
	widgetsImport := flag.String("widgets-import", "example.com/garnish/widgets", "Go import path of the widgets directory")
	cardsImport := flag.String("cards-import", "example.com/garnish/cards", "Go import path of the cards directory")
	pagesImport := flag.String("pages-import", "example.com/garnish/pages", "Go import path of the pages directory")
	out := flag.String("out", "app/projectwidgets/dispatch_generated.go", "widgets dispatch output path")
	pagesOut := flag.String("pages-out", "pages/page_builders_generated.go", "pages dispatch output path")
	glimmerRoot := flag.String("glimmer-root", "../glimmer", "glimmer module root to scan for "+tableFile)
	glimmerModule := flag.String("glimmer-module", "github.com/ricochet2200/glimmer", "glimmer module path")
	garnishRoot := flag.String("garnish-root", ".", "garnish module root to scan for "+tableFile)
	garnishModule := flag.String("garnish-module", "example.com/garnish", "garnish module path")
	flag.Parse()

	wEntries, err := scan(*widgetsDir, *widgetsImport)
	if err != nil {
		log.Fatalf("scan widgets %s: %v", *widgetsDir, err)
	}
	cEntries, err := scan(*cardsDir, *cardsImport)
	if err != nil {
		log.Fatalf("scan cards %s: %v", *cardsDir, err)
	}
	pEntries, err := scan(*pagesDir, *pagesImport)
	if err != nil {
		log.Fatalf("scan pages %s: %v", *pagesDir, err)
	}

	// Smaller units win on name collisions (composition-first design):
	// widgets over cards over pages. Card builders join the widgets
	// dispatch output — the same name → constructor table the canvas
	// drops from, whatever package the constructor lives in.
	seen := map[string]bool{}
	for _, e := range wEntries {
		seen[e.Name] = true
	}
	wcEntries := append([]builderEntry(nil), wEntries...)
	for _, e := range cEntries {
		if !seen[e.Name] {
			seen[e.Name] = true
			wcEntries = append(wcEntries, e)
		}
	}
	var pFiltered []builderEntry
	for _, e := range pEntries {
		if !seen[e.Name] {
			pFiltered = append(pFiltered, e)
		}
	}

	sort.Slice(wcEntries, func(i, j int) bool { return wcEntries[i].Name < wcEntries[j].Name })
	sort.Slice(pFiltered, func(i, j int) bool { return pFiltered[i].Name < pFiltered[j].Name })

	tables, err := findTables([]tableRoot{{*glimmerRoot, *glimmerModule}, {*garnishRoot, *garnishModule}})
	if err != nil {
		log.Fatalf("scan for %s: %v", tableFile, err)
	}
	if err := writeOutput(*out, emitWidgets(wcEntries, tables)); err != nil {
		log.Fatalf("write %s: %v", *out, err)
	}
	if err := writeOutput(*pagesOut, emitPages(pFiltered, tables)); err != nil {
		log.Fatalf("write %s: %v", *pagesOut, err)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d widgets+cards) and %s (%d pages)\n", *out, len(wcEntries), *pagesOut, len(pFiltered))
}

func writeOutput(path string, src []byte) error {
	formatted, err := format.Source(src)
	if err != nil {
		_ = os.WriteFile(path+".broken", src, 0644)
		return fmt.Errorf("format.Source: %v (raw written to %s.broken)", err, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, formatted, 0644)
}

// scan walks dir for *.glimmer.go files at the top level plus one level of
// subdirectories (each subdir becomes its own Go package). The source-path
// prefix is derived from importPath's last segment so the emitted
// SourcePath values are project-relative regardless of where go generate
// was invoked from.
func scan(dir, importPath string) ([]builderEntry, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	sourceRel := importPath
	if i := strings.LastIndex(importPath, "/"); i >= 0 {
		sourceRel = importPath[i+1:]
	}
	return scanDir(dir, importPath, sourceRel, true)
}

func scanDir(dir, importPath, sourceRel string, walkSub bool) ([]builderEntry, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []builderEntry
	// Build receiver type → the .glimmer.go file declaring it and the
	// file's package name, so a variant constructor can point at the
	// type's real Build source.
	type buildInfo struct{ file, pkg string }
	byType := map[string]buildInfo{}
	for _, f := range files {
		if f.IsDir() {
			if !walkSub {
				continue
			}
			sub := filepath.Join(dir, f.Name())
			subImport := importPath + "/" + f.Name()
			subSourceRel := sourceRel + "/" + f.Name()
			subEntries, err := scanDir(sub, subImport, subSourceRel, false)
			if err != nil {
				return nil, err
			}
			out = append(out, subEntries...)
			continue
		}
		if !strings.HasSuffix(f.Name(), glimmerExt) {
			continue
		}
		full := filepath.Join(dir, f.Name())
		typeName, pkgName, err := findBuildReceiver(full)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		if typeName == "" {
			continue
		}
		byType[typeName] = buildInfo{file: f.Name(), pkg: pkgName}
		out = append(out, builderEntry{
			Name:       typeName,
			ImportPath: importPath,
			PkgName:    pkgName,
			SourcePath: sourceRel + "/" + f.Name(),
		})
	}
	// Filter to types that have a nullary `func New<Name>() *<Name>`
	// constructor. Anything else (e.g. NewTableCard(initial models.Table))
	// can't be dropped by the canvas without arguments, so skip it.
	nullary, err := findNullaryConstructors(dir)
	if err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, e := range out {
		if nullary[e.Name] {
			kept = append(kept, e)
		}
	}
	// Mark dialog-rooted pages (struct embeds *dialogs.Dialog) so the
	// connector's "Open dialog" action can list them.
	dialogTypes, err := findDialogRootedTypes(dir)
	if err != nil {
		return nil, err
	}
	for i := range kept {
		kept[i].Dialog = dialogTypes[kept[i].Name]
	}
	// Variant constructors: a no-argument, non-method `func New<X>() *<Y>`
	// with X != Y still builds a droppable Y (e.g.
	// cards.NewEmptyOptionsForm() *OptionsForm). The entry is keyed X and
	// carries Y's package, Y's .glimmer.go source path and Y's dialog
	// flag. Only Y types with a Build() receiver in this directory count.
	variants, err := findVariantConstructors(dir)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, e := range kept {
		have[e.Name] = true
	}
	for _, v := range variants {
		info, ok := byType[v.TypeName]
		if !ok || have[v.Name] {
			continue
		}
		have[v.Name] = true
		kept = append(kept, builderEntry{
			Name:       v.Name,
			ImportPath: importPath,
			PkgName:    info.pkg,
			SourcePath: sourceRel + "/" + info.file,
			Dialog:     dialogTypes[v.TypeName],
		})
	}
	return kept, nil
}

// variantCtor is one no-argument variant constructor found by
// findVariantConstructors: func New<Name>() *<TypeName>.
type variantCtor struct {
	Name     string // the constructor's suffix — the entry key
	TypeName string // the result type the constructor builds
}

// findVariantConstructors scans dir's .go files (not _test.go, not the
// .glimmer.go scaffolds) for no-argument, non-method `func New<X>() *<Y>`
// declarations whose X differs from Y — constructors that build a type
// other than their own namesake. Declarations taking parameters or
// returning anything but a single pointer are excluded, as in
// findNullaryConstructors.
func findVariantConstructors(dir string) ([]variantCtor, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []variantCtor
	fset := token.NewFileSet()
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") {
			continue
		}
		if strings.HasSuffix(f.Name(), glimmerExt) || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, f.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil || !strings.HasPrefix(fn.Name.Name, "New") {
				continue
			}
			if fn.Type.Params != nil && len(fn.Type.Params.List) > 0 {
				continue
			}
			if fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
				continue
			}
			star, ok := fn.Type.Results.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			id, ok := star.X.(*ast.Ident)
			if !ok {
				continue
			}
			name := strings.TrimPrefix(fn.Name.Name, "New")
			if name == id.Name {
				continue // the plain New<Y>() *<Y> case, handled above
			}
			out = append(out, variantCtor{Name: name, TypeName: id.Name})
		}
	}
	return out, nil
}

// findDialogRootedTypes scans dir's .go files for `type <Name> struct { ... }`
// declarations whose struct embeds *dialogs.Dialog — the rootable base a
// dialog-authoring page uses. Returns the set of such type names.
func findDialogRootedTypes(dir string) (map[string]bool, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, f.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok || st.Fields == nil {
					continue
				}
				for _, field := range st.Fields.List {
					if len(field.Names) == 0 && embedsDialogsDialog(field.Type) {
						out[ts.Name.Name] = true
					}
				}
			}
		}
	}
	return out, nil
}

// embedsDialogsDialog reports whether expr is the embedded field type
// `*dialogs.Dialog`.
func embedsDialogsDialog(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "dialogs" && sel.Sel.Name == "Dialog"
}

// findNullaryConstructors scans dir's .go files (not _test.go, not the
// .glimmer.go scaffolds) for `func New<X>() *<X>` declarations and returns
// the set of <X> names. Constructors that take arguments are excluded so
// the dispatch table never emits an un-callable builder.
func findNullaryConstructors(dir string) (map[string]bool, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") {
			continue
		}
		if strings.HasSuffix(f.Name(), glimmerExt) || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, f.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil || !strings.HasPrefix(fn.Name.Name, "New") {
				continue
			}
			if fn.Type.Params != nil && len(fn.Type.Params.List) > 0 {
				continue
			}
			out[strings.TrimPrefix(fn.Name.Name, "New")] = true
		}
	}
	return out, nil
}

// findBuildReceiver parses path and returns the receiver type name of the
// first `func (recv *<Name>) Build()` method (no params, no results), plus
// the file's package name. Returns ("", pkgName, nil) if no such method.
func findBuildReceiver(path string) (string, string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return "", "", err
	}
	pkgName := ""
	if file.Name != nil {
		pkgName = file.Name.Name
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != "Build" || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		t := fn.Type
		if (t.Params != nil && len(t.Params.List) > 0) || (t.Results != nil && len(t.Results.List) > 0) {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if !ok {
			continue
		}
		return id.Name, pkgName, nil
	}
	return "", pkgName, nil
}

// emitWidgets renders the widgets-package dispatch table that lives in
// app/projectwidgets/dispatch_generated.go. Includes only entries
// whose constructor lives in the widgets package.
func emitWidgets(entries []builderEntry, tables []string) []byte {
	var b bytes.Buffer
	b.WriteString("// Code generated by genprojectwidgets. DO NOT EDIT.\n\n")
	b.WriteString("package projectwidgets\n\n")

	regTables := []string{}
	for _, p := range tables {
		if p != pagesImport {
			regTables = append(regTables, p)
		}
	}
	if len(entries) == 0 && len(regTables) == 0 {
		b.WriteString("import \"github.com/ricochet2200/glimmer/core\"\n\n")
		b.WriteString("// Builders is a name → constructor table for project widgets,\n")
		b.WriteString("// emitted by cmd/genprojectwidgets. Project pages register their\n")
		b.WriteString("// own builders into this map at init time via page_builders_generated.go.\n")
		b.WriteString("var Builders = map[string]func() core.Widget{}\n\n")
		b.WriteString("// BuilderQualifiers maps each builder name to its Go package identifier.\n")
		b.WriteString("var BuilderQualifiers = map[string]string{}\n\n")
		b.WriteString("// BuilderSourcePaths maps each builder name to the project-relative\n")
		b.WriteString("// path of the .glimmer.go file that defines its Build() method.\n")
		b.WriteString("var BuilderSourcePaths = map[string]string{}\n\n")
		b.WriteString("// DialogBuilders is the subset of Builders whose page root embeds\n")
		b.WriteString("// *dialogs.Dialog (openable as an overlay via OpenIn). Pages add to it\n")
		b.WriteString("// via page_builders_generated.go's init.\n")
		b.WriteString("var DialogBuilders = map[string]bool{}\n")
		return b.Bytes()
	}

	// Build one import per distinct ImportPath (the widgets package for
	// this repo's output, plus the cards package once cards exist).
	importsByAlias := buildAliases(entries)

	tableAlias := map[string]string{}
	for _, p := range regTables {
		if a := aliasFor(importsByAlias, p); a != "" {
			tableAlias[p] = a
			continue
		}
		alias := fmt.Sprintf("glb%d", len(tableAlias))
		for {
			if _, ok := importsByAlias[alias]; !ok {
				break
			}
			alias = fmt.Sprintf("glb%d", len(importsByAlias))
		}
		importsByAlias[alias] = p
		tableAlias[p] = alias
	}

	aliases := sortedKeys(importsByAlias)

	b.WriteString("import (\n")
	for _, a := range aliases {
		fmt.Fprintf(&b, "\t%s %q\n", a, importsByAlias[a])
	}
	if len(regTables) > 0 {
		b.WriteString("\t\"example.com/garnish/app/sourcetrip\"\n")
	}
	b.WriteString("\t\"github.com/ricochet2200/glimmer/core\"\n")
	b.WriteString(")\n\n")

	b.WriteString("// Builders is a name → constructor table for project widgets,\n")
	b.WriteString("// emitted by cmd/genprojectwidgets. Project pages register their\n")
	b.WriteString("// own builders into this map at init time via page_builders_generated.go\n")
	b.WriteString("// (which lives in the pages package to avoid an import cycle).\n")
	b.WriteString("var Builders = map[string]func() core.Widget{\n")
	for _, e := range entries {
		alias := aliasFor(importsByAlias, e.ImportPath)
		fmt.Fprintf(&b, "\t%q: func() core.Widget { return %s.New%s() },\n", e.Name, alias, e.Name)
	}
	b.WriteString("}\n\n")

	b.WriteString("// BuilderQualifiers maps each builder name to the Go package identifier\n")
	b.WriteString("// its constructor lives in (e.g. \"Workflow\" → \"pages\", \"Button\" → \"widgets\").\n")
	b.WriteString("// gowrite uses this to emit the correct constructor call when round-tripping\n")
	b.WriteString("// a project widget through a .glimmer.go file.\n")
	b.WriteString("var BuilderQualifiers = map[string]string{\n")
	for _, e := range entries {
		alias := aliasFor(importsByAlias, e.ImportPath)
		fmt.Fprintf(&b, "\t%q: %q,\n", e.Name, alias)
	}
	b.WriteString("}\n\n")

	b.WriteString("// BuilderSourcePaths maps each builder name to the project-relative path\n")
	b.WriteString("// of the .glimmer.go file that defines its Build() method. The designer\n")
	b.WriteString("// uses this to open the source for editing when the user double-clicks a\n")
	b.WriteString("// project widget on a parent canvas.\n")
	b.WriteString("var BuilderSourcePaths = map[string]string{\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "\t%q: %q,\n", e.Name, e.SourcePath)
	}
	b.WriteString("}\n\n")

	b.WriteString("// DialogBuilders is the subset of Builders whose page root embeds\n")
	b.WriteString("// *dialogs.Dialog — pages that can be opened as an overlay via OpenIn.\n")
	b.WriteString("// The signal connector's \"Open dialog\" action lists these as targets.\n")
	b.WriteString("var DialogBuilders = map[string]bool{\n")
	for _, e := range entries {
		if e.Dialog {
			fmt.Fprintf(&b, "\t%q: true,\n", e.Name)
		}
	}
	b.WriteString("}\n")
	if len(regTables) > 0 {
		b.WriteString("\n// init registers the non-pages GlimmerFileBuilders tables so the\n")
		b.WriteString("// page checks (which import app/projectwidgets but not pages) build\n")
		b.WriteString("// the same real children the designer does.\n")
		b.WriteString("func init() {\n")
		for _, p := range regTables {
			fmt.Fprintf(&b, "\tsourcetrip.RegisterGlimmerFileBuilders(%q, %s.GlimmerFileBuilders)\n", p, tableAlias[p])
		}
		b.WriteString("}\n")
	}
	return b.Bytes()
}

// emitPages renders the pages-package init that registers page builders
// into projectwidgets.Builders. Lives in pages/page_builders_generated.go
// because pages already imports projectwidgets — the reverse import would
// be a cycle.
func emitPages(entries []builderEntry, tables []string) []byte {
	var b bytes.Buffer
	b.WriteString("// Code generated by genprojectwidgets. DO NOT EDIT.\n\n")
	b.WriteString("package pages\n\n")

	if len(entries) == 0 && len(tables) == 0 {
		b.WriteString("// No pages with a `func (recv *<Name>) Build()` method were found.\n")
		return b.Bytes()
	}

	importsByAlias := buildAliases(entries)
	aliases := sortedKeys(importsByAlias)

	b.WriteString("import (\n")
	b.WriteString("\t\"example.com/garnish/app/projectwidgets\"\n")
	hasPagesTable := false
	for _, p := range tables {
		if p == pagesImport {
			hasPagesTable = true
		}
	}
	if hasPagesTable {
		b.WriteString("\t\"example.com/garnish/app/sourcetrip\"\n")
	}
	for _, a := range aliases {
		// Skip the pages package itself — we're already in it, so
		// constructors are referenced by bare identifier.
		if importsByAlias[a] == "example.com/garnish/pages" {
			continue
		}
		fmt.Fprintf(&b, "\t%s %q\n", a, importsByAlias[a])
	}
	b.WriteString("\t\"github.com/ricochet2200/glimmer/core\"\n")
	b.WriteString(")\n\n")

	b.WriteString("// init registers project-page constructors into the projectwidgets\n")
	b.WriteString("// Builders map so the designer palette can drop them like any other\n")
	b.WriteString("// composable. Lives here (not in app/projectwidgets) to keep the\n")
	b.WriteString("// pages → projectwidgets import direction one-way.\n")
	b.WriteString("//\n// It also registers every glimmer and garnish package's GlimmerFileBuilders\n")
	b.WriteString("// table, which the preview consults to build opaque glimmer-file children.\n")
	b.WriteString("func init() {\n")
	if hasPagesTable {
		fmt.Fprintf(&b, "\tsourcetrip.RegisterGlimmerFileBuilders(%q, GlimmerFileBuilders)\n", pagesImport)
	}
	for _, e := range entries {
		ref := "New" + e.Name + "()"
		qualifier := "pages"
		if e.ImportPath != "example.com/garnish/pages" {
			alias := aliasFor(importsByAlias, e.ImportPath)
			ref = alias + ".New" + e.Name + "()"
			qualifier = alias
		}
		fmt.Fprintf(&b, "\tprojectwidgets.Builders[%q] = func() core.Widget { return %s }\n", e.Name, ref)
		fmt.Fprintf(&b, "\tprojectwidgets.BuilderQualifiers[%q] = %q\n", e.Name, qualifier)
		fmt.Fprintf(&b, "\tprojectwidgets.BuilderSourcePaths[%q] = %q\n", e.Name, e.SourcePath)
		if e.Dialog {
			fmt.Fprintf(&b, "\tprojectwidgets.DialogBuilders[%q] = true\n", e.Name)
		}
	}
	b.WriteString("}\n")
	return b.Bytes()
}

// buildAliases returns import-path → unique alias mapping (keyed by alias
// for emission convenience). When multiple entries share an import path,
// they share one alias; collisions on base names get numeric suffixes.
func buildAliases(entries []builderEntry) map[string]string {
	out := map[string]string{} // alias → importPath
	byImport := map[string]string{}
	for _, e := range entries {
		if _, ok := byImport[e.ImportPath]; ok {
			continue
		}
		base := e.PkgName
		if base == "" {
			base = sanitizeAlias(filepath.Base(e.ImportPath))
		}
		alias := base
		n := 1
		for existing, taken := out[alias]; taken && existing != e.ImportPath; existing, taken = out[alias] {
			n++
			alias = fmt.Sprintf("%s%d", base, n)
		}
		out[alias] = e.ImportPath
		byImport[e.ImportPath] = alias
	}
	return out
}

func aliasFor(importsByAlias map[string]string, importPath string) string {
	for a, p := range importsByAlias {
		if p == importPath {
			return a
		}
	}
	return ""
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sanitizeAlias(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
			b.WriteRune(r)
		case r >= '0' && r <= '9' && i > 0:
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "pkg"
	}
	return b.String()
}
