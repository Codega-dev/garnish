package gqlsource

import (
	"testing"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/uml"
)

func umlMapping() UMLMapping {
	return UMLMapping{
		ClassField: "name", AttrsField: "attrs", MethodsField: "methods",
		PackageField: "pkg", StereoField: "stereo",
	}
}

func umlEdges() UMLEdgeFields {
	return UMLEdgeFields{FromField: "from", ToField: "to", KindField: "kind", LabelField: "verb"}
}

// TestProjectClass pins the class projection: name, members, package and
// stereotype read their mapped fields; identity rides the row key.
func TestProjectClass(t *testing.T) {
	record := map[string]any{
		"name": "Order", "attrs": []any{"id", "total"}, "methods": "checkout",
		"pkg": "shop", "stereo": "entity",
	}
	c := ProjectClass("c1", record, umlMapping())
	if c.NodeID != "c1" || c.Name != "Order" || c.TenantID != "shop" || c.Stereotype != "entity" {
		t.Fatalf("class = %+v, want c1/Order/shop/entity", c)
	}
	if len(c.Fields) != 2 || c.Fields[0].Name != "id" || c.Fields[1].Name != "total" {
		t.Fatalf("fields = %+v, want [id total]", c.Fields)
	}
	if len(c.Methods) != 1 || c.Methods[0].Name != "checkout" {
		t.Fatalf("methods = %+v, want [checkout]", c.Methods)
	}
}

// TestRefreshDiagramStampsClassesAndEdges pins the snapshot contract: every
// named class row becomes a class, every well-formed association row becomes
// a typed edge, and the diagram arranges.
func TestRefreshDiagramStampsClassesAndEdges(t *testing.T) {
	classes := &fakeRows{rows: []data.Row{
		rowOf("c1", "Order", map[string]any{"name": "Order"}),
		rowOf("c2", "Customer", map[string]any{"name": "Customer"}),
		rowOf("c3", "", map[string]any{}),
	}}
	edges := &fakeRows{rows: []data.Row{
		rowOf("e1", "", map[string]any{"from": "c1", "to": "c2", "kind": "association", "verb": "placed by"}),
		rowOf("e2", "", map[string]any{"from": "c1", "to": "c2", "kind": "inheritance"}),
		rowOf("e3", "", map[string]any{"from": "c1", "to": "nope", "kind": "dependency"}),
		rowOf("e4", "", map[string]any{"from": "c1", "to": "c2", "kind": "teleports"}),
		rowOf("e5", "", map[string]any{"from": "c2", "to": "c1"}),
	}}
	d := uml.NewDiagram("d")
	RefreshDiagram(d, classes, edges, umlMapping(), umlEdges())

	if d.Class("c1") == nil || d.Class("c2") == nil {
		t.Fatal("classes c1/c2 should be stamped (c3 has no name)")
	}
	if d.Class("c3") != nil {
		t.Error("nameless class row must not stamp")
	}
	g := d.Graph()
	if len(g.Edges()) != 3 {
		t.Fatalf("edges = %d, want 3 (unknown endpoint + unknown kind drop; blank kind associates)", len(g.Edges()))
	}
	if len(g.NodePositions()) != 2 {
		t.Error("diagram did not arrange after refresh")
	}
}

// TestNormalizeUMLKind pins the kind vocabulary: six relations,
// case-insensitive and plural-tolerant, everything else unknown.
func TestNormalizeUMLKind(t *testing.T) {
	for _, k := range []string{"association", "Associations", "INHERITANCE", "realization", "composition", "aggregation", "dependency", "dependencies"} {
		if NormalizeUMLKind(k) == "" {
			t.Errorf("kind %q should normalize", k)
		}
	}
	for _, k := range []string{"", "teleports", "extends", "generalization"} {
		if NormalizeUMLKind(k) != "" {
			t.Errorf("kind %q should stay unknown", k)
		}
	}
}
