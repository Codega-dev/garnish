package gqlsource

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// FetchValues lists a table's id + label as filter options, in server order,
// and sends the right query + limit.
func TestFetchValues_ListsIDAndLabel(t *testing.T) {
	var gotQuery string
	var gotVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery, gotVars = req.Query, req.Variables
		return `{"data":{"groupRoles":[{"id":"r1","name":"admin"},{"id":"r2","name":"viewer"}]}}`, 200
	})

	opts, err := FetchValues(context.Background(), nil, srv.URL, "",
		ValueQuery{Table: "groupRoles", LabelField: "name", Limit: 201})
	if err != nil {
		t.Fatalf("FetchValues: %v", err)
	}
	want := []Option{{Value: "r1", Label: "admin"}, {Value: "r2", Label: "viewer"}}
	if len(opts) != len(want) || opts[0] != want[0] || opts[1] != want[1] {
		t.Errorf("opts = %+v, want %+v", opts, want)
	}
	if !strings.Contains(gotQuery, "groupRoles(limit: $limit) { id name }") {
		t.Errorf("query shape wrong: %q", gotQuery)
	}
	if gotVars["limit"] != float64(201) {
		t.Errorf("limit var = %v, want 201", gotVars["limit"])
	}
}

// An empty labelField labels each option by its id (no extra selection).
func TestFetchValues_IDOnly(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return `{"data":{"groups":[{"id":"g1"}]}}`, 200
	})

	opts, err := FetchValues(context.Background(), nil, srv.URL, "",
		ValueQuery{Table: "groups", Limit: 50})
	if err != nil {
		t.Fatalf("FetchValues: %v", err)
	}
	if len(opts) != 1 || opts[0] != (Option{Value: "g1", Label: "g1"}) {
		t.Errorf("opts = %+v, want [{g1 g1}]", opts)
	}
	if !strings.Contains(gotQuery, "groups(limit: $limit) { id }") {
		t.Errorf("id-only query shape wrong: %q", gotQuery)
	}
}

// TestFetchValues_FallsBackForNullLabels is the regression for a user picker
// that came back as a list of blank rows. omni's Users.name is a nullable
// "Display name" that is unset on every account, so labelling by it named
// nothing — and a blank option can't be read or chosen. The fallback field
// carries it, and the id is the last resort.
func TestFetchValues_FallsBackForNullLabels(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return `{"data":{"users":[
			{"id":"u1","name":null,"email":"ricochet2200@gmail.com"},
			{"id":"u2","name":"  ","email":"plugin-triage@localhost"},
			{"id":"u3","name":"Ada Lovelace","email":"ada@localhost"},
			{"id":"u4","name":null,"email":null}
		]}}`, 200
	})

	opts, err := FetchValues(context.Background(), nil, srv.URL, "",
		ValueQuery{Table: "users", LabelField: "name", Fallback: "email", Limit: 201})
	if err != nil {
		t.Fatalf("FetchValues: %v", err)
	}
	// Both label candidates have to be selected, or the fallback has no value to
	// read on the client.
	if !strings.Contains(gotQuery, "users(limit: $limit) { id name email }") {
		t.Errorf("query must select both label candidates: %q", gotQuery)
	}
	want := []Option{
		{Value: "u1", Label: "ricochet2200@gmail.com"},  // null name → email
		{Value: "u2", Label: "plugin-triage@localhost"}, // blank name → email
		{Value: "u3", Label: "Ada Lovelace"},            // name present → name
		{Value: "u4", Label: "u4"},                      // neither → id, never blank
	}
	if len(opts) != len(want) {
		t.Fatalf("opts = %+v, want %+v", opts, want)
	}
	for i := range want {
		if opts[i] != want[i] {
			t.Errorf("opts[%d] = %+v, want %+v", i, opts[i], want[i])
		}
	}
}

// A fallback equal to the label field must not be selected twice — a duplicated
// selection is a GraphQL error, which would empty the picker outright.
func TestFetchValues_FallbackSameAsLabelSelectedOnce(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return `{"data":{"users":[{"id":"u1","email":"a@b"}]}}`, 200
	})
	if _, err := FetchValues(context.Background(), nil, srv.URL, "",
		ValueQuery{Table: "users", LabelField: "email", Fallback: "email", Limit: 10}); err != nil {
		t.Fatalf("FetchValues: %v", err)
	}
	if !strings.Contains(gotQuery, "{ id email }") {
		t.Errorf("label and fallback are the same field; select it once: %q", gotQuery)
	}
}

// A relation option list narrowed by a classifying column sends an enum filter.
// The enum value must render as a BARE literal in its omni spelling (the enum's
// name is strings.ToUpper of the DSL value): quoted, it fails validation against
// the enum-typed _eq and the whole query errors, which reads downstream as an
// empty picker rather than as a bug.
func TestFetchValues_NarrowsByEnumClassifier(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return `{"data":{"users":[{"id":"u1","name":"Rick Smith"}]}}`, 200
	})

	opts, err := FetchValues(context.Background(), nil, srv.URL, "", ValueQuery{
		Table: "users", LabelField: "name", FilterField: "kind", FilterValue: "human", Limit: 201,
	})
	if err != nil {
		t.Fatalf("FetchValues: %v", err)
	}
	if want := `filter: {kind: {_eq: human}}`; !strings.Contains(gotQuery, want) {
		t.Errorf("query = %q, want it to contain %s", gotQuery, want)
	}
	if strings.Contains(gotQuery, `"human"`) {
		t.Errorf("enum value must not be quoted: %q", gotQuery)
	}
	if len(opts) != 1 || opts[0].Label != "Rick Smith" {
		t.Errorf("opts = %+v, want one Rick Smith", opts)
	}
}

// A half-specified scope (a field with no value, or a value with no field) must
// not narrow anything. Emitting `{kind: {_eq: }}` would be a malformed query, and
// silently dropping every row would be worse than offering all of them.
func TestFetchValues_IgnoresIncompleteScope(t *testing.T) {
	for _, c := range []struct{ name, field, value string }{
		{"field-only", "kind", ""},
		{"value-only", "", "human"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var gotQuery string
			srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
				gotQuery = req.Query
				return `{"data":{"users":[{"id":"u1","name":"a"}]}}`, 200
			})
			if _, err := FetchValues(context.Background(), nil, srv.URL, "", ValueQuery{
				Table: "users", LabelField: "name", FilterField: c.field, FilterValue: c.value, Limit: 10,
			}); err != nil {
				t.Fatalf("FetchValues: %v", err)
			}
			if strings.Contains(gotQuery, "filter:") {
				t.Errorf("incomplete scope must not filter: %q", gotQuery)
			}
			if !strings.Contains(gotQuery, "users(limit: $limit)") {
				t.Errorf("unfiltered query shape wrong: %q", gotQuery)
			}
		})
	}
}

// FetchDistinct groups a plain column to get its distinct values, sends the
// SCREAMING_SNAKE enum literal + cap, and reads each value out of key.<field>.
func TestFetchDistinct_GroupsColumn(t *testing.T) {
	var gotQuery string
	var gotVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery, gotVars = req.Query, req.Variables
		return `{"data":{"usersGroupedBy":[{"key":{"kind":"human"}},{"key":{"kind":"plugin"}}]}}`, 200
	})

	vals, err := FetchDistinct(context.Background(), nil, srv.URL, "", "users", "kind", 201)
	if err != nil {
		t.Fatalf("FetchDistinct: %v", err)
	}
	if len(vals) != 2 || vals[0] != "human" || vals[1] != "plugin" {
		t.Errorf("vals = %v, want [human plugin]", vals)
	}
	if !strings.Contains(gotQuery, "usersGroupedBy(by: [KIND], limit: $limit) { key { kind } }") {
		t.Errorf("query shape wrong: %q", gotQuery)
	}
	if gotVars["limit"] != float64(201) {
		t.Errorf("limit var = %v, want 201", gotVars["limit"])
	}
}

// A multi-word camelCase column maps to a SCREAMING_SNAKE enum literal while the
// key selection keeps the camelCase name.
func TestFetchDistinct_CamelColumn(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return `{"data":{"ordersGroupedBy":[{"key":{"groupId":"g1"}}]}}`, 200
	})

	vals, err := FetchDistinct(context.Background(), nil, srv.URL, "", "orders", "groupId", 50)
	if err != nil {
		t.Fatalf("FetchDistinct: %v", err)
	}
	if len(vals) != 1 || vals[0] != "g1" {
		t.Errorf("vals = %v, want [g1]", vals)
	}
	if !strings.Contains(gotQuery, "ordersGroupedBy(by: [GROUP_ID], limit: $limit) { key { groupId } }") {
		t.Errorf("query shape wrong: %q", gotQuery)
	}
}

func TestCamelToScreamingSnake(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"kind", "KIND"},
		{"groupId", "GROUP_ID"},
		{"id", "ID"},
		{"createdAtUtc", "CREATED_AT_UTC"},
	} {
		if got := camelToScreamingSnake(c.in); got != c.want {
			t.Errorf("camelToScreamingSnake(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
