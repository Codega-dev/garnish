package models

import "github.com/ricochet2200/glimmer/predicate"

// SchemaSpec is the field-list half of a Dataset: which of the source table's
// columns a condition-building widget (glimmer's inputs.Condition) offers, and
// what kind each one is. It is the designer-authored form of a
// predicate.Schema, so the runtime gets exactly the fields the author picked.
//
// Kinds and choice values are captured from the server schema when the author
// picks the fields, not re-read at build time: a page builds the same way
// offline, and a schema change surfaces in the wizard (re-pick) rather than
// silently changing a built page.
type SchemaSpec struct {
	Fields []SchemaField
}

// SchemaField is one offered column.
type SchemaField struct {
	// Field is the camelCase GraphQL field — the predicate ref a condition
	// stores.
	Field string
	// Label is what the field picker shows. Empty shows Field.
	Label string
	// Kind is one of the SchemaKind* names; it decides the operators and the
	// value editor.
	Kind string
	// Options are a choice field's values (an enum's, in schema order).
	// Empty for every other kind.
	Options []string
}

// The SchemaField.Kind names, one per predicate.Kind. Stored as words so a
// saved page reads plainly and survives a reordering of the predicate enum.
const (
	SchemaKindText   = "text"
	SchemaKindNumber = "number"
	SchemaKindChoice = "choice"
	SchemaKindDate   = "date"
	SchemaKindFlag   = "flag"
)

// PredicateKind maps a stored kind name to its predicate.Kind; an unknown or
// empty name reads as text, the kind every value can be compared as.
func PredicateKind(kind string) predicate.Kind {
	switch kind {
	case SchemaKindNumber:
		return predicate.KindNumber
	case SchemaKindChoice:
		return predicate.KindChoice
	case SchemaKindDate:
		return predicate.KindDate
	case SchemaKindFlag:
		return predicate.KindFlag
	}
	return predicate.KindText
}

// Predicate builds the runtime schema the spec describes — what the canvas
// preview hands a Condition, and what the generated binding emits as a literal.
func (s SchemaSpec) Predicate() predicate.SliceSchema {
	out := make(predicate.SliceSchema, 0, len(s.Fields))
	for _, f := range s.Fields {
		pf := predicate.Field{Ref: f.Field, Label: f.Label, Kind: PredicateKind(f.Kind)}
		for _, o := range f.Options {
			pf.Options = append(pf.Options, predicate.Option{Value: o, Label: o})
		}
		out = append(out, pf)
	}
	return out
}

// clone deep-copies the spec so a document snapshot shares no field slices.
func (s SchemaSpec) clone() *SchemaSpec {
	out := &SchemaSpec{Fields: make([]SchemaField, len(s.Fields))}
	for i, f := range s.Fields {
		out.Fields[i] = f
		out.Fields[i].Options = append([]string(nil), f.Options...)
	}
	return out
}
