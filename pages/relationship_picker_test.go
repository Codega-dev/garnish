package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

// An FK column offers the referenced table's plain fields as relationship paths
// (groupRoleId → groupRole.name), and skips the related id and the related
// table's own FKs.
func TestCellFieldOptions_ExpandsForeignKeys(t *testing.T) {
	schemaFields := map[string][]schemaColumn{
		"rolePermissions": {
			{Name: "action", Base: "text"},
			{Name: "groupRoleId", Base: "uuid", IsFK: true, FKTable: "groupRoles"},
		},
		"groupRoles": {
			{Name: "id", Base: "uuid"},
			{Name: "name", Base: "text"},
			{Name: "groupId", Base: "uuid", IsFK: true, FKTable: "groups"},
		},
	}
	names := map[string]bool{}
	for _, o := range cellFieldOptions(schemaFields["rolePermissions"], schemaFields) {
		names[o.Name] = true
	}
	for _, want := range []string{"action", "groupRoleId", "groupRole.name"} {
		if !names[want] {
			t.Errorf("missing option %q; got %v", want, names)
		}
	}
	if names["groupRole.id"] {
		t.Error("offered groupRole.id — the related id should be skipped")
	}
	if names["groupRole.groupId"] {
		t.Error("offered groupRole.groupId — the related table's FK should be skipped")
	}
}

// Each field option carries the filter value-picker source the designer derived
// from the schema: enum → its values; a foreign-key column and its relationship
// paths → the related table (value=id, label=name, FKField for push-down); a
// plain column → nil (free text).
func TestCellFieldOptions_FilterSource(t *testing.T) {
	schemaFields := map[string][]schemaColumn{
		"users": {
			{Name: "name", Base: "text"},
			{Name: "kind", Base: "enum", EnumValues: []string{"human", "plugin"}},
			{Name: "groupRoleId", Base: "uuid", IsFK: true, FKTable: "groupRoles"},
		},
		"groupRoles": {
			{Name: "id", Base: "uuid"},
			{Name: "name", Base: "text"},
		},
	}
	bySrc := map[string]*models.ColumnFilterSource{}
	for _, o := range cellFieldOptions(schemaFields["users"], schemaFields) {
		bySrc[o.Name] = o.FilterSource
	}
	if fs := bySrc["name"]; fs != nil {
		t.Errorf("plain column should have nil FilterSource, got %+v", fs)
	}
	if fs := bySrc["kind"]; fs == nil || fs.Kind != "enum" || len(fs.EnumValues) != 2 {
		t.Errorf("enum FilterSource = %+v, want enum [human plugin]", fs)
	}
	// Both the raw FK column and the relationship path filter by the FK id.
	for _, name := range []string{"groupRoleId", "groupRole.name"} {
		fs := bySrc[name]
		if fs == nil || fs.Kind != "relation" || fs.Table != "groupRoles" || fs.FKField != "groupRoleId" {
			t.Errorf("%s FilterSource = %+v, want relation groupRoles fk=groupRoleId", name, fs)
		}
	}
	if fs := bySrc["groupRole.name"]; fs != nil && fs.LabelField != "name" {
		t.Errorf("relationship path label = %q, want name", fs.LabelField)
	}
}

func TestRelationshipName(t *testing.T) {
	for in, want := range map[string]string{
		"groupRoleId": "groupRole",
		"planId":      "plan",
		"weird":       "weird", // no Id suffix → unchanged
	} {
		if got := relationshipName(in); got != want {
			t.Errorf("relationshipName(%q) = %q, want %q", in, got, want)
		}
	}
}
