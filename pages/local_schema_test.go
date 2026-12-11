package pages

import (
	"reflect"
	"testing"
)

// sampleDSL mirrors the omni schema.dsl shape: `table Name {` blocks with
// snake_case columns, relation arrows, directives, and comments.
const sampleDSL = `# Code generated. DO NOT EDIT.

table Users {
  id          uuid     pk  default(gen_random_uuid())
  email       text         unique filter   "Login email"
  created_at  timestamptz  default(now()) sort
}

table Tickets {
  id          uuid  pk  default(gen_random_uuid())
  group_id    uuid      ->Groups.id  filter
  title       text      filter sort
  story_points int  ?   filter

  @timestamps
}
`

func TestLocalSchemaTablesFrom(t *testing.T) {
	got := localSchemaTablesFrom(sampleDSL)
	want := []string{"tickets", "users"} // lowerFirst, sorted
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tables = %v, want %v", got, want)
	}
}

func TestLocalSchemaColumnsFrom(t *testing.T) {
	got := localSchemaColumnsFrom(sampleDSL, "tickets")
	want := []string{"id", "groupId", "title", "storyPoints"} // snake→camel, @-line skipped
	if !reflect.DeepEqual(got, want) {
		t.Errorf("columns = %v, want %v", got, want)
	}
	if cols := localSchemaColumnsFrom(sampleDSL, "nope"); cols != nil {
		t.Errorf("unknown table should yield nil, got %v", cols)
	}
}

func TestSnakeToCamel(t *testing.T) {
	cases := map[string]string{
		"id":           "id",
		"created_at":   "createdAt",
		"story_points": "storyPoints",
		"group_id":     "groupId",
	}
	for in, want := range cases {
		if got := snakeToCamel(in); got != want {
			t.Errorf("snakeToCamel(%q) = %q, want %q", in, got, want)
		}
	}
}
