package datasetio

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// umlRegistryKey is the Go type a diagram dataset target must resolve to.
const umlRegistryKey = "*uml.Diagram"

// IsUMLTarget reports whether ds renders classes on a diagram rather than
// any rows/graph/board sink: it carries a UML spec and its target is a
// Diagram.
func IsUMLTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if !ds.IsUML() {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	return e != nil && e.RegistryKey() == umlRegistryKey
}

// emitUMLBinding renders the wiring for a Diagram whose classes come from a
// query: the classes source projects the spec's slot fields, each row
// becomes a class, the associations source connects them with typed edges,
// and the underlying graph arranges. Like the graph flow it is snapshot
// binding — user drags are transient — and like it, only constant filter
// clauses can exist, refused otherwise rather than emitted dead.
func emitUMLBinding(ds models.Dataset, bc BindContext, srcVar, targetVar, dsVar, appear, watch string) (string, error) {
	if ds.UML.ClassField == "" {
		return "", fmt.Errorf("databinding bind: diagram %q has no class field — pick one in the Classes step", ds.Target)
	}
	for _, ref := range ds.Filter {
		if ref.Kind != models.RefKindConstant {
			return "", fmt.Errorf("databinding bind: diagram %q supports constant filter clauses only", ds.Target)
		}
	}
	if e := ds.UMLEdges; e != nil && (e.Table != "" || e.FromField != "" || e.ToField != "" || e.KindField != "" || e.LabelField != "") {
		if e.FromField == "" || e.ToField == "" {
			return "", fmt.Errorf("databinding bind: diagram %q names association fields without both endpoints — set From and To in the Associations step", ds.Target)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t// %s ← %s (diagram)\n", ds.Target, dsVar)

	classDecl, classWatch, classPoll := umlClassSource(ds, bc, srcVar, dsVar)
	b.WriteString(classDecl)
	edgeDecl, edgeWatch, edgePoll := umlEdgeSource(ds)
	b.WriteString(edgeDecl)
	fmt.Fprintf(&b, "\tmapping := gqlsource.UMLMapping{ClassField: %s, AttrsField: %s, MethodsField: %s, PackageField: %s, StereoField: %s}\n",
		strconv.Quote(ds.UML.ClassField), strconv.Quote(ds.UML.AttrsField), strconv.Quote(ds.UML.MethodsField),
		strconv.Quote(ds.UML.PackageField), strconv.Quote(ds.UML.StereoField))
	fmt.Fprintf(&b, "\tedgeFields := gqlsource.UMLEdgeFields{FromField: %s, ToField: %s, KindField: %s, LabelField: %s}\n",
		strconv.Quote(umlEdgeFrom(ds)), strconv.Quote(umlEdgeTo(ds)),
		strconv.Quote(umlEdgeKind(ds)), strconv.Quote(umlEdgeLabel(ds)))
	fmt.Fprintf(&b, "\tgqlsource.LiveDiagram(%s, %s, %s, mapping, edgeFields)\n",
		targetVar, classPoll, edgePoll)
	fmt.Fprintf(&b, "\t%s.OnUpdate = func() { gqlsource.PollGraph(%s, %s) }\n", targetVar, classPoll, edgePoll)
	// A function-owned classes source has no Activate/Watch affordance, so
	// the precomputed appear/watch lines (written against a query source) do
	// not apply — the function owns its own state.
	if ds.SourceFunc == nil {
		b.WriteString(appear)
		b.WriteString(classWatch)
	}
	b.WriteString(edgeWatch)
	return b.String(), nil
}

// umlClassSource declares the classes source: a table query through the
// dataset var, or the author's function. Returns the declaration lines, the
// Watch line, and the poll expression for PollGraph.
func umlClassSource(ds models.Dataset, bc BindContext, srcVar, dsVar string) (decl, watch, poll string) {
	if ds.SourceFunc != nil {
		fn := ds.SourceFunc.Name + "()"
		if ds.SourceFunc.Recv != "" {
			recv := bc.RecvVar
			if recv == "" {
				recv = "recv"
			}
			fn = recv + "." + fn
		}
		return fmt.Sprintf("\t%s := %s\n", srcVar, fn), "", srcVar
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames(%s.UML.UMLFields()))\n",
		srcVar, dsVar, dsVar)
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	watch = fmt.Sprintf("\tgo %s.Watch(ctx)\n", srcVar)
	return b.String(), watch, srcVar
}

// umlEdgeSource declares the associations source: a second table query
// through a synthetic dataset. Anything less than a table with both
// endpoints resolves to nil — self-associations read the class rows, and an
// unconfigured step stays inert.
func umlEdgeSource(ds models.Dataset) (decl, watch, arg string) {
	if ds.UMLEdges == nil || ds.UMLEdges.Table == "" || ds.UMLEdges.FromField == "" || ds.UMLEdges.ToField == "" {
		return "", "", "nil"
	}
	base := catalog.VarName(ds.Target)
	synVar := base + "EdgeDs"
	srcVar := base + "Edges"
	fields := ds.UMLEdges.UMLEdgeFields()
	quoted := make([]string, len(fields))
	for i, f := range fields {
		quoted[i] = strconv.Quote(f)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := models.Dataset{Op: ops.TableQuery{Field: %s}}\n", synVar, strconv.Quote(ds.UMLEdges.Table))
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames([]string{%s}))\n",
		srcVar, synVar, strings.Join(quoted, ", "))
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	watch = fmt.Sprintf("\tgo %s.Watch(ctx)\n", srcVar)
	return b.String(), watch, srcVar
}

// umlEdgeFrom/To/Kind/Label read the association mapping, tolerating a
// classes-only (empty) edge source.
func umlEdgeFrom(ds models.Dataset) string {
	if ds.UMLEdges == nil {
		return ""
	}
	return ds.UMLEdges.FromField
}

// umlEdgeTo reads the association target field.
func umlEdgeTo(ds models.Dataset) string {
	if ds.UMLEdges == nil {
		return ""
	}
	return ds.UMLEdges.ToField
}

// umlEdgeKind reads the association kind field.
func umlEdgeKind(ds models.Dataset) string {
	if ds.UMLEdges == nil {
		return ""
	}
	return ds.UMLEdges.KindField
}

// umlEdgeLabel reads the association label field.
func umlEdgeLabel(ds models.Dataset) string {
	if ds.UMLEdges == nil {
		return ""
	}
	return ds.UMLEdges.LabelField
}

// umlSpecLiteral renders a `&models.UMLSpec{…}` value — the shape the
// dataset var carries. Empty slots are omitted; the parser tolerates every
// absence.
func umlSpecLiteral(s models.UMLSpec) string {
	var f []string
	add := func(name, v string) {
		if v != "" {
			f = append(f, fmt.Sprintf("%s: %s", name, strconv.Quote(v)))
		}
	}
	add("ClassField", s.ClassField)
	add("AttrsField", s.AttrsField)
	add("MethodsField", s.MethodsField)
	add("PackageField", s.PackageField)
	add("StereoField", s.StereoField)
	return "models.UMLSpec{" + strings.Join(f, ", ") + "}"
}

// umlEdgeLiteral renders a `&models.UMLEdge{…}` value.
func umlEdgeLiteral(s models.UMLEdge) string {
	var f []string
	add := func(name, v string) {
		if v != "" {
			f = append(f, fmt.Sprintf("%s: %s", name, strconv.Quote(v)))
		}
	}
	add("Table", s.Table)
	add("FromField", s.FromField)
	add("ToField", s.ToField)
	add("KindField", s.KindField)
	add("LabelField", s.LabelField)
	if len(s.SampleRows) > 0 {
		var rows []string
		for _, row := range s.SampleRows {
			rows = append(rows, emitSampleMap(row))
		}
		f = append(f, "SampleRows: []map[string]any{"+strings.Join(rows, ", ")+"}")
	}
	return "models.UMLEdge{" + strings.Join(f, ", ") + "}"
}
