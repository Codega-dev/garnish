package gqlsource

import (
	"strings"
	"testing"
)

// A dotted column path emits a nested relationship block; fields sharing a
// relationship are grouped; plain columns stay scalar; id is always selected.
func TestBuildQuery_NestsRelationshipFields(t *testing.T) {
	q := buildQuery("rolePermissions",
		[]string{"action", "groupRole.name", "resource", "groupRole.path"}, nil, nil, nil)

	for _, want := range []string{"id", "action", "resource", "groupRole { name path }"} {
		if !strings.Contains(q, want) {
			t.Errorf("query missing %q:\n%s", want, q)
		}
	}
	// The grouped relationship must not also appear as a flat scalar.
	if strings.Contains(q, " groupRole.name") {
		t.Errorf("relationship field leaked as a flat scalar:\n%s", q)
	}
}

func TestSelectionSet_NestsDeeply(t *testing.T) {
	got := selectionSet([]string{"id", "name", "assignee.group.path"})
	if want := "id name assignee { group { path } }"; got != want {
		t.Errorf("selectionSet = %q, want %q", got, want)
	}
}

func TestValueAtPath(t *testing.T) {
	node := map[string]any{
		"name":      "Ada",
		"groupRole": map[string]any{"name": "admin", "group": map[string]any{"path": "system"}},
	}
	cases := map[string]any{
		"name":                 "Ada",
		"groupRole.name":       "admin",
		"groupRole.group.path": "system",
		"missing":              nil,
		"groupRole.missing":    nil,
		"name.x":               nil, // scalar intermediate, not an object
	}
	for path, want := range cases {
		if got := valueAtPath(node, path); got != want {
			t.Errorf("valueAtPath(%q) = %v, want %v", path, got, want)
		}
	}
}

// End-to-end: a relationship-bound column flattens the nested response into its
// cell text, alongside a plain scalar column.
func TestBuildRow_FlattensRelationship(t *testing.T) {
	s := New(Config{
		Endpoint: "http://x/query",
		Query:    "rolePermissions",
		Fields:   []Field{{Name: "action"}, {Name: "groupRole.name"}},
	})
	row := s.buildRow(map[string]any{
		"id":        "r1",
		"action":    "read",
		"groupRole": map[string]any{"name": "admin"},
	})
	if len(row.Texts) != 2 || row.Texts[0] != "read" || row.Texts[1] != "admin" {
		t.Errorf("row.Texts = %v, want [read admin]", row.Texts)
	}
}
