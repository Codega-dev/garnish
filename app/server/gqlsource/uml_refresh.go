package gqlsource

import (
	"strings"

	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/uml"
)

// UMLMapping names the record fields a class row projects through: the
// class name plus the optional member lists, package, and stereotype.
type UMLMapping struct {
	ClassField   string
	AttrsField   string
	MethodsField string
	PackageField string
	StereoField  string
}

// UMLEdgeFields names the record fields an association row resolves
// through: the endpoint class keys, the edge kind, and the midpoint label
// (which composition and aggregation read as multiplicity).
type UMLEdgeFields struct {
	FromField  string
	ToField    string
	KindField  string
	LabelField string
}

// RefreshDiagram reseeds a diagram from row snapshots: every class row
// becomes a class, every association row becomes a typed edge between
// stamped classes, then the underlying graph arranges. Snapshot binding,
// like RefreshGraph: user drags are transient, positions re-derive on every
// refresh.
//
// classes and edges are data.PagedSource[data.Row] so table queries and Go
// function sources bind identically; a nil edges reads associations off the
// class rows. Rows with empty names never become classes, and associations
// naming unknown classes — or an unknown kind — are skipped rather than
// guessed: a mistyped kind rendering as the wrong UML relation is worse
// than a missing edge.
func RefreshDiagram(d *uml.Diagram, classes, edges data.PagedSource[data.Row], mapping UMLMapping, edge UMLEdgeFields) {
	fetchAll(classes, func(classRows []data.Row) {
		stamped := map[string]bool{}
		for _, r := range classRows {
			c := ProjectClass(string(r.Key), r.Record, mapping)
			if c.Name == "" {
				continue
			}
			if stamped[c.NodeID] {
				continue
			}
			stamped[c.NodeID] = true
			_ = d.AddClass(c)
		}
		arrange := func() {
			d.Graph().AutoArrange(layered.Options{})
		}
		if edges != nil {
			fetchAll(edges, func(edgeRows []data.Row) {
				connectUML(d, edgeRows, stamped, edge)
				arrange()
			})
			return
		}
		connectUML(d, classRows, stamped, edge)
		arrange()
	})
}

// ProjectClass reads one row's Record through mapping into the class the
// diagram renders. Identity is the row key; member slots read list-valued
// fields (one member per entry) or single values (one member).
func ProjectClass(key string, record map[string]any, m UMLMapping) uml.ClassNode {
	return uml.ClassNode{
		NodeID:     key,
		Name:       FormatRecordValue(record, m.ClassField),
		Stereotype: FormatRecordValue(record, m.StereoField),
		Fields:     memberFields(record, m.AttrsField),
		Methods:    memberMethods(record, m.MethodsField),
		TenantID:   FormatRecordValue(record, m.PackageField),
	}
}

// memberFields reads an attribute list: one Field per entry, bare names
// (types are not mapped in v1).
func memberFields(record map[string]any, field string) []uml.Field {
	var out []uml.Field
	for _, name := range stringList(record, field) {
		if name != "" {
			out = append(out, uml.Field{Name: name})
		}
	}
	return out
}

// memberMethods reads a method list the same way.
func memberMethods(record map[string]any, field string) []uml.Method {
	var out []uml.Method
	for _, name := range stringList(record, field) {
		if name != "" {
			out = append(out, uml.Method{Name: name})
		}
	}
	return out
}

// NormalizeUMLKind folds an edge-kind value onto the six known relations:
// case-insensitive, plural-tolerant. Anything else is unknown — skipped,
// never guessed. Exported so the designer canvas (which stamps imperatively
// rather than through RefreshDiagram) applies the same rule.
func NormalizeUMLKind(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasSuffix(s, "ies") {
		s = s[:len(s)-3] + "y"
	} else {
		s = strings.TrimSuffix(s, "s")
	}
	switch s {
	case "association", "inheritance", "realization", "composition", "aggregation", "dependency":
		return s
	}
	return ""
}

// connectUML resolves association rows into typed edges between stamped
// classes. Unknown endpoints are skipped, as are unrecognized kinds — but a
// blank kind reads as an association (the default UML relation), so an
// associations step that never names a kind still connects.
func connectUML(d *uml.Diagram, rows []data.Row, stamped map[string]bool, edge UMLEdgeFields) {
	for _, r := range rows {
		from := FormatRecordValue(r.Record, edge.FromField)
		to := FormatRecordValue(r.Record, edge.ToField)
		if from == "" || to == "" || !stamped[from] || !stamped[to] {
			continue
		}
		raw := FormatRecordValue(r.Record, edge.KindField)
		kind := "association"
		if raw != "" {
			kind = NormalizeUMLKind(raw)
			if kind == "" {
				continue
			}
		}
		label := FormatRecordValue(r.Record, edge.LabelField)
		switch kind {
		case "association":
			_ = d.AddAssociation(from, to, label)
		case "inheritance":
			_ = d.AddInheritance(from, to)
		case "realization":
			_ = d.AddRealization(from, to)
		case "composition":
			_ = d.AddComposition(from, to, label)
		case "aggregation":
			_ = d.AddAggregation(from, to, label)
		case "dependency":
			_ = d.AddDependency(from, to, label)
		}
	}
}
