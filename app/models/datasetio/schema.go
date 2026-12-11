package datasetio

import (
	"fmt"
	"go/ast"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// IsSchemaTarget reports whether ds is a field-list dataset driving a widget
// that declares it builds comparisons against a schema (catalog
// DataShapeSchema — glimmer's Condition). Routed by the widget's declaration,
// not its type name, so a second schema consumer arrives already routed.
func IsSchemaTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if !ds.IsSchema() {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	return e != nil && e.DataShape == glimcat.DataShapeSchema
}

// emitSchemaBinding renders the binding for a field-list dataset: the chosen
// columns as a static predicate.SliceSchema handed to the target's SetSchema.
// No source, no query, no poll — a schema is metadata the author captured from
// the server when they picked the fields, so the generated page needs nothing
// at runtime to know what it can compare.
func emitSchemaBinding(ds models.Dataset, targetVar string) (string, error) {
	if len(ds.Schema.Fields) == 0 {
		return "", fmt.Errorf("databinding bind: %q offers no fields — pick at least one in the Fields step", ds.Target)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s.SetSchema(predicate.SliceSchema{\n", targetVar)
	for _, f := range ds.Schema.Fields {
		fmt.Fprintf(&b, "\t\t%s,\n", predicateFieldLiteral(f))
	}
	b.WriteString("\t})\n")
	return b.String(), nil
}

// predicateFieldLiteral renders one runtime field: `{Ref: …, Label: …, Kind:
// predicate.KindX, Options: …}`, the kind resolved from its stored name the
// same way models.SchemaSpec.Predicate resolves it for the canvas preview.
func predicateFieldLiteral(f models.SchemaField) string {
	parts := []string{"Ref: " + strconv.Quote(f.Field)}
	if f.Label != "" {
		parts = append(parts, "Label: "+strconv.Quote(f.Label))
	}
	parts = append(parts, "Kind: predicate."+predicateKindIdent(f.Kind))
	if len(f.Options) > 0 {
		opts := make([]string, len(f.Options))
		for i, o := range f.Options {
			q := strconv.Quote(o)
			opts[i] = "{Value: " + q + ", Label: " + q + "}"
		}
		parts = append(parts, "Options: []predicate.Option{"+strings.Join(opts, ", ")+"}")
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// predicateKindIdent names the predicate.Kind constant for a stored kind; an
// unknown name is text, matching models.PredicateKind.
func predicateKindIdent(kind string) string {
	switch kind {
	case models.SchemaKindNumber:
		return "KindNumber"
	case models.SchemaKindChoice:
		return "KindChoice"
	case models.SchemaKindDate:
		return "KindDate"
	case models.SchemaKindFlag:
		return "KindFlag"
	}
	return "KindText"
}

// schemaSpecLiteral renders the dataset var's `models.SchemaSpec{…}` — the
// authored form decodeSchemaSpec reads back.
func schemaSpecLiteral(s models.SchemaSpec) string {
	var b strings.Builder
	b.WriteString("models.SchemaSpec{Fields: []models.SchemaField{\n")
	for _, f := range s.Fields {
		parts := []string{"Field: " + strconv.Quote(f.Field)}
		if f.Label != "" {
			parts = append(parts, "Label: "+strconv.Quote(f.Label))
		}
		if f.Kind != "" {
			parts = append(parts, "Kind: "+strconv.Quote(f.Kind))
		}
		if len(f.Options) > 0 {
			opts := make([]string, len(f.Options))
			for i, o := range f.Options {
				opts[i] = strconv.Quote(o)
			}
			parts = append(parts, "Options: []string{"+strings.Join(opts, ", ")+"}")
		}
		fmt.Fprintf(&b, "\t\t{%s},\n", strings.Join(parts, ", "))
	}
	b.WriteString("\t}}")
	return b.String()
}

// decodeSchemaSpec reads a `&models.SchemaSpec{…}` literal — the shape
// schemaSpecLiteral writes. Unknown keys are skipped so a newer field
// vocabulary still loads.
func decodeSchemaSpec(e ast.Expr) (*models.SchemaSpec, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "SchemaSpec") {
		return nil, fmt.Errorf("datasetio: Schema is not a models.SchemaSpec literal")
	}
	spec := &models.SchemaSpec{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if id, ok := kv.Key.(*ast.Ident); !ok || id.Name != "Fields" {
			continue
		}
		list, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			return nil, fmt.Errorf("datasetio: Schema.Fields is not a slice literal")
		}
		for _, fe := range list.Elts {
			fcl, ok := fe.(*ast.CompositeLit)
			if !ok {
				continue
			}
			var f models.SchemaField
			for _, pe := range fcl.Elts {
				pkv, ok := pe.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				pid, ok := pkv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				switch pid.Name {
				case "Field", "Label", "Kind":
					v, err := decodeString(pkv.Value)
					if err != nil {
						return nil, fmt.Errorf("datasetio: SchemaField.%s: %w", pid.Name, err)
					}
					switch pid.Name {
					case "Field":
						f.Field = v
					case "Label":
						f.Label = v
					default:
						f.Kind = v
					}
				case "Options":
					f.Options = decodeStringSlice(pkv.Value)
				}
			}
			spec.Fields = append(spec.Fields, f)
		}
	}
	return spec, nil
}
