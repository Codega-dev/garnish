package gqlsource

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// SpecsFromDataset is the shared derivation: enum/relation columns from their
// FilterSource, other plain scalars as a capped distinct lookup against the
// query field; "id" and relationship paths are skipped.
func TestSpecsFromDataset(t *testing.T) {
	ds := models.Dataset{
		Op: ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{
			{Field: "id"},   // skipped (unique)
			{Field: "name"}, // plain → distinct
			{Field: "kind", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"human", "plugin"}}},
			{Field: "groupRole.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "groupRoles", LabelField: "name", FKField: "groupRoleId"}},
		},
	}
	specs := SpecsFromDataset(ds)

	if _, ok := specs[0]; ok {
		t.Error("id column should be skipped")
	}
	if got := specs[1]; got.Kind != OptionsDistinct || got.Table != "users" || got.Field != "name" {
		t.Errorf("name spec = %+v, want distinct users/name", got)
	}
	if got := specs[2]; got.Kind != OptionsEnum || len(got.EnumValues) != 2 {
		t.Errorf("kind spec = %+v, want enum [human plugin]", got)
	}
	if got := specs[3]; got.Kind != OptionsRelation || got.Table != "groupRoles" || got.Field != "name" {
		t.Errorf("relation spec = %+v, want relation groupRoles/name", got)
	}
}

// A relation FilterSource carries its label fallback and eligibility filter
// through to the emitted spec: users with no display name still list (by
// email), and service accounts can be excluded from people pickers.
func TestSpecsFromDataset_RelationCarriesFallbackAndFilter(t *testing.T) {
	ds := models.Dataset{
		Op: ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{
			{Field: "ownerUser.name", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name",
				LabelFallback: "email", FKField: "ownerUserId",
				OptionFilterField: "kind", OptionFilterValue: "human",
			}},
		},
	}
	specs := SpecsFromDataset(ds)
	got, ok := specs[0]
	if !ok {
		t.Fatal("relation column should emit a spec")
	}
	if got.Kind != OptionsRelation || got.Table != "users" || got.Field != "name" {
		t.Errorf("spec = %+v, want relation users/name", got)
	}
	if got.Fallback != "email" {
		t.Errorf("Fallback = %q, want email", got.Fallback)
	}
	if got.FilterField != "kind" || got.FilterValue != "human" {
		t.Errorf("filter = %q/%q, want kind/human", got.FilterField, got.FilterValue)
	}
	// The referencing column switches the filter to labels the table uses.
	if got.FKTable != "tickets" || got.FKField != "ownerUserId" {
		t.Errorf("FK = %q.%q, want tickets.ownerUserId", got.FKTable, got.FKField)
	}
}

// A relationship path with no FilterSource is skipped (can't be grouped on
// directly), and a dataset with no list query yields no distinct lookups.
func TestSpecsFromDataset_SkipsUnusable(t *testing.T) {
	specs := SpecsFromDataset(models.Dataset{
		Op:      ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{{Field: "groupRole.name"}},
	})
	if len(specs) != 0 {
		t.Errorf("relationship path without FilterSource should be skipped, got %+v", specs)
	}
	// No list query → no query field → no distinct specs.
	noQuery := SpecsFromDataset(models.Dataset{Columns: []models.ColumnBinding{{Field: "name"}}})
	if len(noQuery) != 0 {
		t.Errorf("no list query → no distinct specs, got %+v", noQuery)
	}
}
