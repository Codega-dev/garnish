package widgetschema

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// schemaGap is one schema field with no same-named catalog field: a property
// a page saves that the catalog does not list.
type schemaGap struct {
	widget string // catalog widget name ("BaseWidget" for BaseWidgetSchema)
	pkg    string // glimmer package of the schema type
	field  Field
}

// gapAccess describes how a schema field reaches the widget: through a
// getter/setter pair, a typed Set<Name> call over a struct field, a bare
// struct field, or (for tree-shape fields) props-only element rows.
func gapAccess(f Field) string {
	switch {
	case f.MethodBacked:
		return fmt.Sprintf("%s()/Set%s()", f.Name, f.Name)
	case f.Element != nil:
		return fmt.Sprintf("field %s (tree-shape, %d element fields)", f.Name, len(f.Element))
	case f.CallSetter != nil:
		return fmt.Sprintf("field %s + Set%s()", f.Name, f.Name)
	default:
		return "field " + f.Name
	}
}

// schemaPkg returns the package qualifier of a schema type name such as
// "*charts.Chart" ("charts").
func schemaPkg(typeName string) string {
	s := strings.TrimPrefix(typeName, "*")
	if i := strings.Index(s, "."); i >= 0 {
		return s[:i]
	}
	return s
}

// missingFromCatalog returns the schema fields whose names are not in names.
func missingFromCatalog(widget, pkg string, fields []Field, names map[string]bool) []schemaGap {
	var out []schemaGap
	for _, f := range fields {
		if !names[f.Name] {
			out = append(out, schemaGap{widget: widget, pkg: pkg, field: f})
		}
	}
	return out
}

// collectGapInventory runs the catalog/schema comparison that
// TestSchemaFieldsAreCatalogFields logs. gaps are the schema ConfigFields with
// no same-named catalog field, sorted by widget then field name; noSchema lists
// catalog widgets with no schema entry; noCatalog lists schema types with no
// catalog widget (both sorted by name). It never fails on a gap.
func collectGapInventory() (gaps []schemaGap, noSchema, noCatalog []string) {
	matched := map[string]bool{}
	for _, w := range glimcat.All() {
		if w.New == nil {
			noSchema = append(noSchema, w.Name+"\t(no New)")
			continue
		}
		probe := w.New("p")
		if probe == nil {
			noSchema = append(noSchema, w.Name+"\t(New returns nil)")
			continue
		}
		typ := fmt.Sprintf("%T", probe)
		if w.Name == "BaseWidget" {
			names := map[string]bool{}
			for _, f := range w.AllFields() {
				names[f.Name] = true
			}
			for _, f := range glimcat.CommonFields() {
				names[f.Name] = true
			}
			matched[BaseWidgetSchema.TypeName] = true
			gaps = append(gaps, missingFromCatalog("BaseWidget", "core", BaseWidgetSchema.ConfigFields, names)...)
			continue
		}
		schema, ok := WidgetRegistry[typ]
		if !ok {
			noSchema = append(noSchema, w.Name+"\t"+typ)
			continue
		}
		matched[typ] = true
		names := map[string]bool{}
		for _, f := range w.AllFields() {
			names[f.Name] = true
		}
		for _, kk := range w.ChildKinds {
			for _, f := range kk.Specs {
				names[f.Name] = true
			}
		}
		gaps = append(gaps, missingFromCatalog(w.Name, schemaPkg(schema.TypeName), schema.ConfigFields, names)...)
	}
	sort.SliceStable(gaps, func(i, j int) bool {
		if gaps[i].widget != gaps[j].widget {
			return gaps[i].widget < gaps[j].widget
		}
		return gaps[i].field.Name < gaps[j].field.Name
	})
	sort.Strings(noSchema)
	for typ := range WidgetRegistry {
		if !matched[typ] {
			noCatalog = append(noCatalog, typ)
		}
	}
	sort.Strings(noCatalog)
	return gaps, noSchema, noCatalog
}

// TestSchemaFieldsAreCatalogFields is the mirror of liveParityEntries: for
// each catalog widget with a schema entry it lists every schema ConfigFields
// name with no same-named field on the catalog side — the widget's
// AllFields() plus every ChildKinds[].Specs name — and the same for
// BaseWidgetSchema against the catalog's bare BaseWidget entry's AllFields()
// plus CommonFields(). It also lists catalog widgets with no schema entry and
// schema types with no catalog widget.
//
// It is an inventory, not a gate: it never fails on a gap. The log is the
// source of docs/kb/catalog-schema-inventory.md. Skipped in -short (the probe
// instantiates every widget), as TestCatalogFieldsAreSchemaFields is.
func TestSchemaFieldsAreCatalogFields(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in -short; an inventory log that instantiates every widget")
	}
	gaps, noSchema, noCatalog := collectGapInventory()
	perWidget := map[string]int{}
	for _, g := range gaps {
		perWidget[g.widget]++
	}
	t.Logf("schema fields with no same-named catalog field: %d across %d widgets", len(gaps), len(perWidget))
	last := ""
	for _, g := range gaps {
		if g.widget != last {
			t.Logf("== %s (%s): %d", g.widget, g.pkg, perWidget[g.widget])
			last = g.widget
		}
		t.Logf("%s.%s\t%s\t%s", g.widget, g.field.Name, g.field.GoType, gapAccess(g.field))
	}
	t.Logf("catalog widgets with no schema entry: %d", len(noSchema))
	for _, n := range noSchema {
		t.Logf("catalog-only %s", n)
	}
	t.Logf("schema types with no catalog widget: %d", len(noCatalog))
	for _, typ := range noCatalog {
		t.Logf("schema-only %s", typ)
	}
}

// The census below ties a receiver in a *.glimmer.go file to a glimmer widget
// type, so a field write through that receiver counts as a saved use of the
// widget's gap rows. A file is parsed as Go rather than matched line by line:
// a binding holds at the point of the write, only a type the receiver can
// really have is credited, and every write on a bound receiver counts.

// savedUseCensus is one file's census: the package names its imports give it,
// the widget types it constructs under each widget id, its package-level
// receiver bindings, and the "pkg.Type.Field" keys its functions write.
type savedUseCensus struct {
	imports map[string]string
	ids     map[string]map[string]bool
	global  map[string]map[string]bool
	written map[string]bool
}

// savedUses returns the set of "pkg.Type.Field" keys a file writes: for every
// receiver bound to a widget type, a bare assignment (recv.Field =, including
// the compound forms and ++/--), or a recv.SetField( call records that field
// under the type. Getter calls (recv.Field()) and comparisons (recv.Field ==)
// do not count. A receiver is bound by a constructor call, a type assertion, a
// var declaration (single-line or block) or a composite literal, and by the
// parameters of the function it is used in; a binding is the receiver's type
// at the point of the write, and a package qualifier is normalized to the
// package's name so an aliased import binds the same type as a plain one.
func savedUses(lines []string) map[string]bool {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "page.glimmer.go", strings.Join(lines, "\n"), 0)
	if err != nil {
		return map[string]bool{}
	}
	c := &savedUseCensus{
		imports: importNames(f),
		ids:     map[string]map[string]bool{},
		global:  map[string]map[string]bool{},
		written: map[string]bool{},
	}
	c.collectIDs(f)
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				c.decl(c.global, d)
			}
		case *ast.FuncDecl:
			bound := copyBindings(c.global)
			c.fieldList(bound, d.Type.Params)
			if d.Body != nil {
				c.walk(bound, d.Body)
			}
		}
	}
	return c.written
}

// copyBindings is a shallow copy of the binding map: a nested scope rebinds
// by replacing an entry, never by mutating one.
func copyBindings(src map[string]map[string]bool) map[string]map[string]bool {
	dst := make(map[string]map[string]bool, len(src))
	for recv, types := range src {
		dst[recv] = types
	}
	return dst
}

// walk visits n in source order, binding receivers and recording writes.
// Bindings live per scope: a function literal gets a copy of its enclosing
// bindings, so a name it declares does not leak out.
func (c *savedUseCensus) walk(bound map[string]map[string]bool, n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			c.assign(bound, n)
			for _, lhs := range n.Lhs {
				if sel, ok := lhs.(*ast.SelectorExpr); ok {
					c.write(bound, sel.X, sel.Sel.Name)
				}
			}
		case *ast.IncDecStmt:
			if sel, ok := n.X.(*ast.SelectorExpr); ok {
				c.write(bound, sel.X, sel.Sel.Name)
			}
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
				if field := strings.TrimPrefix(sel.Sel.Name, "Set"); field != "" && field != sel.Sel.Name {
					c.write(bound, sel.X, field)
				}
			}
		case *ast.DeclStmt:
			if gd, ok := n.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				c.decl(bound, gd)
			}
		case *ast.FuncLit:
			inner := copyBindings(bound)
			c.fieldList(inner, n.Type.Params)
			c.walk(inner, n.Body)
			return false
		}
		return true
	})
}

// assign binds the receivers of an assignment: each LHS name takes the type of
// its RHS expression, or of the one RHS that produces several values
// (x, _ := pkg.NewT(...), x, ok := expr.(*pkg.T)).
func (c *savedUseCensus) assign(bound map[string]map[string]bool, as *ast.AssignStmt) {
	if as.Tok != token.DEFINE && as.Tok != token.ASSIGN {
		return
	}
	switch {
	case len(as.Rhs) == len(as.Lhs):
		for i, lhs := range as.Lhs {
			c.bindExpr(bound, lhs, as.Rhs[i])
		}
	case len(as.Rhs) == 1:
		c.bindExpr(bound, as.Lhs[0], as.Rhs[0])
	}
}

// bindExpr binds lhs to the widget type rhs gives it: a constructor call, a
// composite literal (with or without &), or a type assertion it can really
// yield.
func (c *savedUseCensus) bindExpr(bound map[string]map[string]bool, lhs, rhs ast.Expr) {
	id, ok := lhs.(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	switch r := rhs.(type) {
	case *ast.CallExpr:
		if typ, ok := c.ctorType(r); ok {
			c.bind(bound, id.Name, typ)
		}
	case *ast.UnaryExpr:
		if r.Op == token.AND {
			c.bindExpr(bound, lhs, r.X)
		}
	case *ast.CompositeLit:
		if typ, ok := c.qualifiedType(r.Type); ok {
			c.bind(bound, id.Name, typ)
		}
	case *ast.TypeAssertExpr:
		if typ, ok := c.qualifiedType(r.Type); ok && c.assertReal(bound, r.X, typ) {
			c.bind(bound, id.Name, typ)
		}
	}
}

// bind makes typ the receiver's binding from here on.
func (c *savedUseCensus) bind(bound map[string]map[string]bool, recv, typ string) {
	bound[recv] = map[string]bool{typ: true}
}

// decl binds a var declaration's names from its type or its values.
func (c *savedUseCensus) decl(bound map[string]map[string]bool, gd *ast.GenDecl) {
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, name := range vs.Names {
			switch {
			case vs.Type != nil:
				if typ, ok := c.qualifiedType(vs.Type); ok {
					c.bind(bound, name.Name, typ)
				}
			case i < len(vs.Values):
				c.bindExpr(bound, name, vs.Values[i])
			}
		}
	}
}

// fieldList binds a parameter list's names to their widget types.
func (c *savedUseCensus) fieldList(bound map[string]map[string]bool, fl *ast.FieldList) {
	if fl == nil {
		return
	}
	for _, f := range fl.List {
		typ, ok := c.qualifiedType(f.Type)
		if !ok {
			continue
		}
		for _, name := range f.Names {
			c.bind(bound, name.Name, typ)
		}
	}
}

// write records field on every type the receiver is bound to.
func (c *savedUseCensus) write(bound map[string]map[string]bool, recv ast.Expr, field string) {
	for typ := range bound[exprKey(recv)] {
		c.written[typ+"."+field] = true
	}
}

// exprKey is the binding name of a receiver expression: an identifier or a
// dotted selector path (page.tree).
func exprKey(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		if k := exprKey(e.X); k != "" {
			return k + "." + e.Sel.Name
		}
	}
	return ""
}

// importNames maps a file's local package qualifiers to the package's name
// (the last element of its import path): an aliased import `in "…/inputs"`
// maps "in" to "inputs".
func importNames(f *ast.File) map[string]string {
	names := map[string]string{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		pkg := path[strings.LastIndex(path, "/")+1:]
		local := pkg
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				continue
			}
			local = imp.Name.Name
		}
		names[local] = pkg
	}
	return names
}

// qualifiedType returns the "pkg.Type" a *pkg.Type or pkg.Type expression
// names, with the package qualifier normalized through the file's imports.
func (c *savedUseCensus) qualifiedType(e ast.Expr) (string, bool) {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	pkg := ident.Name
	if real, ok := c.imports[pkg]; ok {
		pkg = real
	}
	return pkg + "." + sel.Sel.Name, true
}

// ctorType returns the "pkg.Type" a constructor call builds: pkg.NewType(...).
func (c *savedUseCensus) ctorType(call *ast.CallExpr) (string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !strings.HasPrefix(sel.Sel.Name, "New") || sel.Sel.Name == "New" {
		return "", false
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	pkg := ident.Name
	if real, ok := c.imports[pkg]; ok {
		pkg = real
	}
	return pkg + "." + strings.TrimPrefix(sel.Sel.Name, "New"), true
}

// collectIDs records, under each widget id, the widget types the file
// constructs it as: inputs.NewTree("rows") makes "rows" a Tree.
func (c *savedUseCensus) collectIDs(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		typ, ok := c.ctorType(call)
		if !ok {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		id, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		if c.ids[id] == nil {
			c.ids[id] = map[string]bool{}
		}
		c.ids[id][typ] = true
		return true
	})
}

// findID returns the widget id a FindByID(…, "id") call looks up.
func findID(call *ast.CallExpr) (string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "FindByID" || len(call.Args) < 2 {
		return "", false
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	id, err := strconv.Unquote(lit.Value)
	return id, err == nil
}

// assertReal reports whether an assertion expr.(*typ) can really yield typ: it
// cannot when expr is a receiver already bound to another widget type, nor
// when it looks up a widget id the file constructs as another type.
func (c *savedUseCensus) assertReal(bound map[string]map[string]bool, expr ast.Expr, typ string) bool {
	switch e := expr.(type) {
	case *ast.Ident, *ast.SelectorExpr:
		if types := bound[exprKey(expr)]; len(types) > 0 && !types[typ] {
			return false
		}
	case *ast.CallExpr:
		if id, ok := findID(e); ok {
			if types := c.ids[id]; len(types) > 0 && !types[typ] {
				return false
			}
		}
	}
	return true
}

// glimmerGoFiles returns the absolute paths of every *.glimmer.go file,
// skipping .git. The repo root is the nearest ancestor of the working
// directory that holds a go.mod.
func glimmerGoFiles(t *testing.T) []string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod found above the working directory")
		}
		dir = parent
	}
	var files []string
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".glimmer.go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repo for *.glimmer.go: %v", err)
	}
	sort.Strings(files)
	return files
}

// TestSavedUsesBinding pins the census's binding rules: a type is credited
// only where the receiver can really have it, every write on a bound receiver
// counts, and a receiver is bound however it is declared.
func TestSavedUsesBinding(t *testing.T) {
	const preamble = `package page

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

`
	tests := []struct {
		name string
		src  string
		want []string
		not  []string
	}{
		{
			name: "a table looked up and asserted as a tree is not a tree",
			src: `func f(page core.Widget) {
	table := inputs.NewTable("rows")
	tree, _ := core.FindByID(page, "rows").(*inputs.Tree)
	tree.SetColumns(nil)
	table.SetColumns(nil)
}`,
			want: []string{"inputs.Table.Columns"},
			not:  []string{"inputs.Tree.Columns"},
		},
		{
			name: "an id the file constructs as a tree is a tree",
			src: `func f(page core.Widget) {
	tree := inputs.NewTree("rows")
	looked, _ := core.FindByID(page, "rows").(*inputs.Tree)
	looked.SetColumns(nil)
}`,
			want: []string{"inputs.Tree.Columns"},
		},
		{
			name: "a target of a multi-assignment binds like the first",
			src: `func f() {
	btn, group := inputs.NewButton("b", ""), inputs.NewButtonGroup("g", 0)
	btn.Menu = nil
	group.SetSwitchOn(true)
}`,
			want: []string{"inputs.Button.Menu", "inputs.ButtonGroup.SwitchOn"},
		},
		{
			name: "every write on a line counts",
			src: `func f() {
	btn := inputs.NewButton("b", "")
	btn.Text = "x"; btn.Menu = nil
}`,
			want: []string{"inputs.Button.Text", "inputs.Button.Menu"},
		},
		{
			name: "a var block binds",
			src: `var (
	group *inputs.ButtonGroup
)

func f() { group.SetSwitchOn(true) }`,
			want: []string{"inputs.ButtonGroup.SwitchOn"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := savedUses(strings.Split(preamble+tt.src, "\n"))
			for _, key := range tt.want {
				if !got[key] {
					t.Errorf("missing %s; got %v", key, got)
				}
			}
			for _, key := range tt.not {
				if got[key] {
					t.Errorf("unexpected %s", key)
				}
			}
		})
	}
}

// TestGapFieldSavedUses counts, for every gap row and every schema-only type,
// how many *.glimmer.go files in the repo save-use it. A gap row's count is the
// number of files that write that field (assign it, compound-assign it, or call
// its Set<Name>) on a variable bound to that widget's type. A schema-only
// type's count is the number of files that construct it (a New<Name> call, a
// composite literal or a var of it).
//
// It is an inventory, not a gate: it never fails. Skipped in -short (it walks
// the whole repo). The log is the source of the saved-use and construction
// counts in docs/kb/catalog-schema-inventory.md.
func TestGapFieldSavedUses(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in -short; an inventory log that walks every .glimmer.go file")
	}
	gaps, _, noCatalog := collectGapInventory()
	files := glimmerGoFiles(t)
	t.Logf("scanned %d .glimmer.go files", len(files))

	type soleType struct {
		name string
		ctor *regexp.Regexp
		lit  *regexp.Regexp
	}
	soles := make([]soleType, len(noCatalog))
	for i, typ := range noCatalog {
		s := strings.TrimPrefix(typ, "*")
		pkg := schemaPkg(s)
		base := s
		if j := strings.Index(s, "."); j >= 0 {
			base = s[j+1:]
		}
		qp := regexp.QuoteMeta(pkg)
		qt := regexp.QuoteMeta(base)
		soles[i] = soleType{
			name: typ,
			ctor: regexp.MustCompile(`(?:^|[^\w.])` + qp + `\.New` + qt + `\(`),
			lit:  regexp.MustCompile(`(?:^|[^\w.])&?` + qp + `\.` + qt + `\{`),
		}
	}

	uses := make([]int, len(gaps))
	constructed := make([]int, len(soles))
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		lines := strings.Split(string(data), "\n")
		written := savedUses(lines)
		for i, g := range gaps {
			if written[g.pkg+"."+g.widget+"."+g.field.Name] {
				uses[i]++
			}
		}
		for i, sl := range soles {
			for _, line := range lines {
				if sl.ctor.MatchString(line) || sl.lit.MatchString(line) {
					constructed[i]++
					break
				}
			}
		}
	}

	used := 0
	for i, g := range gaps {
		if uses[i] > 0 {
			used++
		}
		t.Logf("uses %s.%s: %d", g.widget, g.field.Name, uses[i])
	}
	t.Logf("gap rows with saved uses: %d of %d", used, len(gaps))

	built := 0
	for i, sl := range soles {
		if constructed[i] > 0 {
			built++
		}
		t.Logf("constructs %s: %d", sl.name, constructed[i])
	}
	t.Logf("schema-only types constructed in .glimmer.go files: %d of %d", built, len(soles))

	for _, typ := range noCatalog {
		var parts []string
		for _, f := range WidgetRegistry[typ].ConfigFields {
			parts = append(parts, f.Name+" "+f.GoType)
		}
		t.Logf("fields %s: %s", typ, strings.Join(parts, ", "))
	}
}
