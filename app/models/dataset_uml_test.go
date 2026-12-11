package models

import (
	"reflect"
	"testing"
)

// TestUMLFields pins the classes projection: slots deduped, empties dropped.
func TestUMLFields(t *testing.T) {
	s := UMLSpec{ClassField: "name", AttrsField: "attrs", MethodsField: "name", PackageField: "pkg"}
	if got := s.UMLFields(); !reflect.DeepEqual(got, []string{"name", "attrs", "pkg"}) {
		t.Errorf("UMLFields = %v, want [name attrs pkg]", got)
	}
}

// TestUMLEdgeFields pins the associations projection.
func TestUMLEdgeFields(t *testing.T) {
	s := UMLEdge{FromField: "from", ToField: "to", KindField: "from", LabelField: "verb"}
	if got := s.UMLEdgeFields(); !reflect.DeepEqual(got, []string{"from", "to", "verb"}) {
		t.Errorf("UMLEdgeFields = %v, want [from to verb]", got)
	}
}

// TestDatasetIsUML pins the presence rule: a UML spec reads as a diagram
// dataset; absence reads as unconfigured.
func TestDatasetIsUML(t *testing.T) {
	if (Dataset{}).IsUML() {
		t.Error("zero Dataset must not read as a diagram")
	}
	if !(Dataset{UML: &UMLSpec{}}).IsUML() {
		t.Error("present UML spec must read as a diagram")
	}
}
