package widgetschema

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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

// The binding forms below tie a receiver in a *.glimmer.go file to a glimmer
// widget type, so a field write through that receiver counts as a saved use of
// the widget's gap rows. The receiver may be a dotted path (page.tree).
var (
	recvRe = `[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*`

	// X := pkg.NewT(...) or X, _ := pkg.NewT(...)
	bindCtor = regexp.MustCompile(`(` + recvRe + `)\s*(?:,\s*[_A-Za-z][A-Za-z0-9_]*)?\s*:?=\s*([A-Za-z_][A-Za-z0-9_]*)\.New([A-Z][A-Za-z0-9_]*)\(`)
	// X, _ := expr.(*pkg.T) or page.tree, _ = expr.(*pkg.T)
	bindAssert = regexp.MustCompile(`(` + recvRe + `)\s*(?:,\s*[_A-Za-z][A-Za-z0-9_]*)?\s*:?=[^\n]*\)\.\(\*([A-Za-z_][A-Za-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)\)`)
	// var X *pkg.T or var X pkg.T on one line; var-block entries are not bound
	bindVar = regexp.MustCompile(`\bvar\s+(` + recvRe + `)\s+\*?([A-Za-z_][A-Za-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)\b`)
	// X := &pkg.T{} or X := pkg.T{}
	bindLit = regexp.MustCompile(`(` + recvRe + `)\s*(?:,\s*[_A-Za-z][A-Za-z0-9_]*)?\s*:?=\s*&?([A-Za-z_][A-Za-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)\{`)
)

// widgetBindings returns, for each receiver in lines, the "pkg.Type" widget
// types it is bound to. A receiver is bound by a constructor call, a type
// assertion, a single-line var declaration or a composite literal.
func widgetBindings(lines []string) map[string][]string {
	sets := map[string]map[string]bool{}
	add := func(recv, pkg, typ string) {
		if recv == "" || pkg == "" || typ == "" {
			return
		}
		if sets[recv] == nil {
			sets[recv] = map[string]bool{}
		}
		sets[recv][pkg+"."+typ] = true
	}
	for _, line := range lines {
		for _, m := range bindCtor.FindAllStringSubmatch(line, -1) {
			add(m[1], m[2], m[3])
		}
		for _, m := range bindAssert.FindAllStringSubmatch(line, -1) {
			add(m[1], m[2], m[3])
		}
		for _, m := range bindVar.FindAllStringSubmatch(line, -1) {
			add(m[1], m[2], m[3])
		}
		for _, m := range bindLit.FindAllStringSubmatch(line, -1) {
			add(m[1], m[2], m[3])
		}
	}
	out := make(map[string][]string, len(sets))
	for recv, set := range sets {
		for key := range set {
			out[recv] = append(out[recv], key)
		}
	}
	return out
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

// writtenFields returns the set of "pkg.Type.Field" keys a file writes: for
// every receiver bound to a widget type, a bare assignment (recv.Field =,
// including the compound forms) or a recv.SetField( call records that field
// under each type the receiver is bound to. Getter calls (recv.Field()) and
// comparisons (recv.Field ==) do not count.
func writtenFields(lines []string, bindings map[string][]string) map[string]bool {
	written := map[string]bool{}
	for recv, types := range bindings {
		q := regexp.QuoteMeta(recv)
		assign := regexp.MustCompile(`(?:^|[^\w.])` + q + `\.([A-Z][A-Za-z0-9_]*)\s*[-+*/]?=(?:[^=]|$)`)
		setter := regexp.MustCompile(`(?:^|[^\w.])` + q + `\.Set([A-Z][A-Za-z0-9_]*)\(`)
		for _, line := range lines {
			if !strings.Contains(line, "=") && !strings.Contains(line, ".Set") {
				continue
			}
			if m := assign.FindStringSubmatch(line); m != nil {
				for _, typ := range types {
					written[typ+"."+m[1]] = true
				}
			}
			if m := setter.FindStringSubmatch(line); m != nil {
				for _, typ := range types {
					written[typ+"."+m[1]] = true
				}
			}
		}
	}
	return written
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
		written := writtenFields(lines, widgetBindings(lines))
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
