package datasetio

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// opsTable builds a plain table fetch for fixtures.
func opsTable(field string) ops.TableQuery { return ops.TableQuery{Field: field} }

// umlContext is the BindContext the emitter tests share: a Diagram target
// resolving through the real catalog. Diagrams need no item template, so no
// EmitItemTemplate stub — the typed adds construct their own widgets.
func umlContext() BindContext {
	return bindContext(map[string]string{"diagram": "Diagram"})
}

// umlDataset is the fixture the emitter tests share: classes with members
// connected by typed associations.
func umlDataset() models.Dataset {
	return models.Dataset{
		Name:   "schemaDiagram",
		Target: "diagram",
		Op:     opsTable("classes"),
		UML: &models.UMLSpec{
			ClassField: "name", AttrsField: "attrs",
			MethodsField: "methods", PackageField: "pkg",
		},
		UMLEdges: &models.UMLEdge{
			Table: "associations", FromField: "from", ToField: "to",
			KindField: "kind", LabelField: "verb",
			SampleRows: []map[string]any{
				{"id": "e1", "from": "a", "to": "b", "kind": "association", "verb": "owns"},
			},
		},
	}
}

// TestEmitParse_UMLRoundTrip pins the diagram persistence contract: the spec
// and the associations (with samples) survive the dataset-var round trip. A
// diagram that loses its mapping on save is the failure this guards.
func TestEmitParse_UMLRoundTrip(t *testing.T) {
	want := umlDataset()
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].UML, want.UML) {
		t.Errorf("UML = %#v, want %#v", got[0].UML, want.UML)
	}
	if !reflect.DeepEqual(got[0].UMLEdges, want.UMLEdges) {
		t.Errorf("UMLEdges = %#v, want %#v", got[0].UMLEdges, want.UMLEdges)
	}
}

// TestEmitUMLBinding asserts the diagram wiring: a classes source projecting
// the slot fields, an associations source, the typed mapping literals, and
// the live refresh.
func TestEmitUMLBinding(t *testing.T) {
	out, err := EmitBindData([]models.Dataset{umlDataset()}, umlContext())
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, out)
	for _, want := range []string{
		`gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), SchemaDiagramDataset, gqlsource.FieldsFromNames(SchemaDiagramDataset.UML.UMLFields()))`,
		`models.Dataset{Op: ops.TableQuery{Field: "associations"}}`,
		`mapping := gqlsource.UMLMapping{ClassField: "name", AttrsField: "attrs", MethodsField: "methods", PackageField: "pkg", StereoField: ""}`,
		`edgeFields := gqlsource.UMLEdgeFields{FromField: "from", ToField: "to", KindField: "kind", LabelField: "verb"}`,
		`gqlsource.LiveDiagram(diagram, schemaDiagramSrc, diagramEdges, mapping, edgeFields)`,
		`diagram.OnUpdate = func() { gqlsource.PollGraph(schemaDiagramSrc, diagramEdges) }`,
		`go schemaDiagramSrc.Watch(ctx)`,
		`go diagramEdges.Watch(ctx)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
}

// TestEmitUMLBindingRejectsIncompleteDatasets asserts the emitter refuses a
// diagram it cannot render rather than emitting boxes without names: no
// class field, association halves without endpoints, dynamic filters.
func TestEmitUMLBindingRejectsIncompleteDatasets(t *testing.T) {
	noClass := umlDataset()
	noClass.UML.ClassField = ""
	if _, err := EmitBindData([]models.Dataset{noClass}, umlContext()); err == nil {
		t.Error("a diagram without a class field must be refused")
	}

	noEndpoints := umlDataset()
	noEndpoints.UMLEdges.ToField = ""
	if _, err := EmitBindData([]models.Dataset{noEndpoints}, umlContext()); err == nil {
		t.Error("associations without both endpoints must be refused")
	}

	dynamic := umlDataset()
	dynamic.Filter = map[string]models.Ref{"kind": {Kind: models.RefKindWidget, Source: "kind-box", Field: "value"}}
	if _, err := EmitBindData([]models.Dataset{dynamic}, umlContext()); err == nil {
		t.Error("dynamic filter operands must be refused")
	}
}

// TestIsUMLTarget pins the target rule: a UML spec on a Diagram is a diagram
// binding; the same spec on a Graph, or a Diagram without one, is not.
func TestIsUMLTarget(t *testing.T) {
	bc := umlContext()
	if !IsUMLTarget(umlDataset(), bc.Reg, bc.NodeType) {
		t.Error("a UML spec on a Diagram must read as a diagram target")
	}
	noSpec := umlDataset()
	noSpec.UML = nil
	if IsUMLTarget(noSpec, bc.Reg, bc.NodeType) {
		t.Error("a Diagram without a UML spec must not read as a diagram target")
	}
	graphBound := umlDataset()
	graphBound.Target = "flow"
	if IsUMLTarget(graphBound, bc.Reg, func(string) string { return "Graph" }) {
		t.Error("a UML spec on a Graph must not read as a diagram target")
	}
}
