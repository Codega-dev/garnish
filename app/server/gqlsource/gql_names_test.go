package gqlsource

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestQueryRejectsNonIdentifierNames(t *testing.T) {
	badNames := []struct{ name, value string }{
		{"filter breakout", `x: 1}) { id } secrets: users(filter: {a`},
		{"selection breakout", `name } secrets: users { id`},
		{"leading digit", `1users`},
		{"space", `user name`},
		{"hyphen", `bad-name`},
		{"colon", `a:b`},
		{"newline", "users\nquery { secrets }"},
		{"dotted hostile", `rel.bad-name`},
		{"empty", ``},
	}
	for _, tc := range badNames {
		t.Run("table/"+tc.name, func(t *testing.T) {
			q, err := buildQueryChecked(tc.value, []string{"name"}, nil, nil, nil)
			if err == nil {
				t.Fatalf("accepted table name %q: %s", tc.value, q)
			}
			if q != "" {
				t.Fatalf("rejected table still built query %q", q)
			}
			var invalid InvalidNameError
			if !errors.As(err, &invalid) || invalid.Param != "table" || invalid.Name != tc.value {
				t.Fatalf("error = %#v, want InvalidNameError{table, %q}", err, tc.value)
			}
		})
		if tc.value != "" {
			t.Run("field/"+tc.name, func(t *testing.T) {
				_, err := buildQueryChecked("users", []string{"name", tc.value}, nil, nil, nil)
				if err == nil {
					t.Fatalf("accepted field name %q", tc.value)
				}
			})
			t.Run("extraField/"+tc.name, func(t *testing.T) {
				_, err := buildQueryChecked("users", []string{"name"}, []string{tc.value}, nil, nil)
				if err == nil {
					t.Fatalf("accepted extra field name %q", tc.value)
				}
			})
		}
		t.Run("filterKey/"+tc.name, func(t *testing.T) {
			_, err := buildQueryChecked("users", []string{"name"}, nil, map[string]any{
				tc.value: map[string]any{"_eq": "v"},
			}, nil)
			if err == nil {
				t.Fatalf("accepted filter key %q", tc.value)
			}
		})
		t.Run("nestedFilterKey/"+tc.name, func(t *testing.T) {
			_, err := buildQueryChecked("users", []string{"name"}, nil, map[string]any{
				"_and": []any{map[string]any{tc.value: map[string]any{"_eq": "v"}}},
			}, nil)
			if err == nil {
				t.Fatalf("accepted nested filter key %q", tc.value)
			}
		})
		t.Run("orderField/"+tc.name, func(t *testing.T) {
			_, err := buildQueryChecked("users", []string{"name"}, nil, nil,
				[]OrderClause{{Field: tc.value}})
			if err == nil {
				t.Fatalf("accepted order-by field %q", tc.value)
			}
		})
		if tc.value != "" {
			t.Run("orderDirection/"+tc.name, func(t *testing.T) {
				_, err := buildQueryChecked("users", []string{"name"}, nil, nil,
					[]OrderClause{{Field: "createdAt", Direction: tc.value}})
				if err == nil {
					t.Fatalf("accepted order-by direction %q", tc.value)
				}
			})
		}
		t.Run("enumValue/"+tc.name, func(t *testing.T) {
			_, err := gqlObjectLiteralChecked(map[string]any{
				"kind": map[string]any{"_eq": gqlEnum(tc.value)},
			})
			if err == nil {
				t.Fatalf("accepted bare enum value %q", tc.value)
			}
		})
	}

	for _, path := range []string{"rel.", ".name", "rel..name"} {
		if _, err := buildQueryChecked("users", []string{path}, nil, nil, nil); err == nil {
			t.Errorf("accepted empty path segment %q", path)
		}
	}

	// The legacy string builder must not splice the hostile text into a query,
	// and the transport rejects its marker before making a request.
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"users":[]}}`))
	}))
	t.Cleanup(srv.Close)

	hostile := badNames[0].value
	if q := buildQuery(hostile, []string{"name"}, nil, nil, nil); strings.Contains(q, hostile) {
		t.Fatalf("legacy builder spliced hostile table name into query: %q", q)
	}
	if _, err := doGraphQL(context.Background(), srv.Client(), srv.URL, "", buildQuery(hostile, nil, nil, nil, nil), nil); err == nil {
		t.Fatal("doGraphQL sent a query carrying an invalid-name marker")
	}
	s := New(Config{Endpoint: srv.URL, Query: hostile, Eager: true})
	if _, err := fetch(t, s, "", 0, 0); err == nil {
		t.Fatal("Source.Page accepted an invalid table name")
	}
	valid := New(Config{Endpoint: srv.URL, Query: "users", Eager: true})
	valid.SetFilter(map[string]any{hostile: "v"})
	if _, err := fetch(t, valid, "", 0, 0); err == nil {
		t.Fatal("Source.Page accepted an invalid SetFilter key")
	}
	if hits.Load() != 0 {
		t.Fatalf("server received %d request(s) for rejected names, want 0", hits.Load())
	}

	t.Run("valid nested filters and relation paths", TestValidQueryRendersExactlyAsBefore)
}

func TestValidQueryRendersExactlyAsBefore(t *testing.T) {
	filter := map[string]any{
		"groupId": map[string]any{"_in": []any{"g-1", "g-2"}},
		"_and": []any{
			map[string]any{"stateId": map[string]any{"_eq": "s-1"}},
			map[string]any{"_or": []any{
				map[string]any{"kind": map[string]any{"_eq": "bug"}},
				map[string]any{"_not": map[string]any{"archived": map[string]any{"_eq": true}}},
			}},
		},
	}
	orderBy := []OrderClause{
		{Field: "createdAt", Direction: "DESC"},
		{Field: "path"},
	}
	got, err := buildQueryChecked("tickets",
		[]string{"title", "state.name", "assignee.group.path"},
		[]string{"stateId"}, filter, orderBy)
	if err != nil {
		t.Fatalf("valid query rejected: %v", err)
	}
	want := `query Page($limit: Int!, $offset: Int) { tickets(filter: {_and: [{stateId: {_eq: "s-1"}}, {_or: [{kind: {_eq: "bug"}}, {_not: {archived: {_eq: true}}}]}], groupId: {_in: ["g-1", "g-2"]}}, orderBy: [{field: CREATED_AT, direction: DESC}, {field: PATH}], limit: $limit, offset: $offset) { id title stateId state { name } assignee { group { path } } } }`
	if got != want {
		t.Fatalf("query text changed:\ngot:  %s\nwant: %s", got, want)
	}
	if legacy := buildQuery("tickets",
		[]string{"title", "state.name", "assignee.group.path"},
		[]string{"stateId"}, filter, orderBy); legacy != want {
		t.Fatalf("legacy buildQuery changed:\ngot:  %s\nwant: %s", legacy, want)
	}
}
