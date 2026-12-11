package models

// UMLSpec is the class half of a diagram dataset: which record fields fill
// a ClassNode's slots. Member slots (Attrs, Methods) read list-valued
// fields of member names; a single value reads as one member. Types,
// visibilities, and validators are not mapped in v1 — members render as
// bare names, and typed members are a follow-up, not an overload.
type UMLSpec struct {
	// ClassField names the record field a class's name reads. The one slot
	// a diagram cannot do without.
	ClassField string
	// AttrsField names the record field a class's attribute list reads.
	// Empty hides the attribute compartment.
	AttrsField string
	// MethodsField names the record field a class's method list reads.
	// Empty hides the method compartment.
	MethodsField string
	// PackageField names the record field a class's TenantID reads — the
	// package the class renders inside. Empty leaves classes top-level.
	PackageField string
	// StereoField names the record field a class's stereotype reads.
	// Empty leaves it unset.
	StereoField string
}

// UMLFields returns the record fields the classes query projects, deduped.
func (s UMLSpec) UMLFields() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range []string{s.ClassField, s.AttrsField, s.MethodsField, s.PackageField, s.StereoField} {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// UMLEdge is the association half of a diagram dataset: which rows connect
// which classes, and with what UML edge kind. An empty Table reads edges
// off the class rows themselves (self-edges, like the graph flow).
type UMLEdge struct {
	// Table is the associations query table. Empty reads edges off the
	// class rows. Always a plain table fetch in v1 — there is no edges
	// filter UI.
	Table string
	// FromField names the record field carrying the edge's source class
	// key, ToField the target class key. Both required for an associations
	// table; an edge that names no endpoint is skipped at project time, but
	// a spec missing either is refused at emit time.
	FromField string
	ToField   string
	// KindField names the record field carrying the edge's UML kind
	// (association, inheritance, realization, composition, aggregation,
	// dependency — plural-tolerant, case-insensitive). Unknown kinds are
	// skipped, never guessed.
	KindField string
	// LabelField names the record field an edge's midpoint label reads
	// (composition and aggregation read it as multiplicity). Empty leaves
	// edges unlabeled.
	LabelField string
	// SampleRows snapshots live edge rows for the wizard preview and the
	// canvas stamp, mirroring Dataset.SampleRows for class rows.
	SampleRows []map[string]any
}

// UMLEdgeFields returns the record fields the associations query projects,
// deduped.
func (s UMLEdge) UMLEdgeFields() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range []string{s.FromField, s.ToField, s.KindField, s.LabelField} {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}
