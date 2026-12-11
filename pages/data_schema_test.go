package pages

import "testing"

// TestProjectSchemaColumnsFindsRealTables scans the actual garnish repo (this
// test runs from the pages/ dir) and confirms the DSL scan resolves real
// tables to their camelCase filter columns — the suggestions the Field picker
// offers. persons is a framework table (app/codegen/schema/Persons.dsl);
// groups is a project table (pages/schema/Groups.dsl) — covering both roots.
func TestProjectSchemaColumnsFindsRealTables(t *testing.T) {
	cols := projectSchemaColumns(".")
	if len(cols) == 0 {
		t.Skip("no schema found from the test working dir; scan is best-effort")
	}
	groups, ok := cols["groups"]
	if !ok {
		t.Fatalf("groups table not found in scanned schema; keys=%v", keysOf(cols))
	}
	// "name" is a stable column; "createdAt" (from created_at via @timestamps)
	// proves the snake_case → camelCase filter-key conversion.
	if !contains(groups, "name") || !contains(groups, "createdAt") {
		t.Errorf("groups columns = %v, want camelCase name + createdAt", groups)
	}
}

// TestProjectSchemaFieldsSurfacesTypes confirms the scan keeps each column's
// DSL type (not just its name) — the metadata the column binder needs to offer
// only compatible cell widgets. "name" is text; "createdAt" (created_at via
// @timestamps) is a timestamptz, proving the type travels through the scan.
func TestProjectSchemaFieldsSurfacesTypes(t *testing.T) {
	fields := projectSchemaFields(".")
	if len(fields) == 0 {
		t.Skip("no schema found from the test working dir; scan is best-effort")
	}
	groups, ok := fields["groups"]
	if !ok {
		t.Fatalf("groups table not found; keys=%v", fieldKeysOf(fields))
	}
	byName := map[string]schemaColumn{}
	for _, c := range groups {
		byName[c.Name] = c
	}
	if got := byName["name"].Base; got != "text" {
		t.Errorf("name.Base = %q, want text", got)
	}
	if got := byName["createdAt"].Base; got != "timestamptz" {
		t.Errorf("createdAt.Base = %q, want timestamptz", got)
	}
}

func TestDslBaseToGoType(t *testing.T) {
	cases := map[string]string{
		"text":        "string",
		"uuid":        "string",
		"enum":        "string",
		"ltree":       "string",
		"int":         "int",
		"decimal":     "float64",
		"bool":        "bool",
		"date":        "time.Time",
		"timestamptz": "time.Time",
	}
	for base, want := range cases {
		if got := dslBaseToGoType(base); got != want {
			t.Errorf("dslBaseToGoType(%q) = %q, want %q", base, got, want)
		}
	}
}

func fieldKeysOf(m map[string][]schemaColumn) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestCamelGQL(t *testing.T) {
	cases := map[string]string{
		"group_id":   "groupId",
		"name":       "name",
		"created_at": "createdAt",
		"id":         "id",
	}
	for in, want := range cases {
		if got := camelGQL(in); got != want {
			t.Errorf("camelGQL(%q) = %q, want %q", in, got, want)
		}
	}
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func keysOf(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
