package widgetschema

import (
	"fmt"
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
	var gaps []schemaGap
	var noSchema []string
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

	sort.Strings(noSchema)
	t.Logf("catalog widgets with no schema entry: %d", len(noSchema))
	for _, n := range noSchema {
		t.Logf("catalog-only %s", n)
	}

	var noCatalog []string
	for typ := range WidgetRegistry {
		if !matched[typ] {
			noCatalog = append(noCatalog, typ)
		}
	}
	sort.Strings(noCatalog)
	t.Logf("schema types with no catalog widget: %d", len(noCatalog))
	for _, typ := range noCatalog {
		t.Logf("schema-only %s", typ)
	}
}
