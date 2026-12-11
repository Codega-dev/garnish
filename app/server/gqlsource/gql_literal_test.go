package gqlsource

import "testing"

// TestGQLObjectLiteral_ListOperator guards the filter serialization for
// list-valued operators like _in. JSON-parsed filters (a block's `filter:` line)
// decode arrays as []any; before the []any case, writeGQLValue stringified the
// whole slice, so `{_in: ["a","b"]}` emitted `_in: "[a b]"` — a string the
// server rejects, which silently emptied the requirements table.
func TestGQLObjectLiteral_ListOperator(t *testing.T) {
	got := gqlObjectLiteral(map[string]any{
		"component": map[string]any{"_in": []any{"glimmer", "glimmer/display", "glimmer/display/alert"}},
	})
	want := `{component: {_in: ["glimmer", "glimmer/display", "glimmer/display/alert"]}}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// TestGQLObjectLiteral_MixedList checks a list of non-strings and a []string
// both render as GraphQL list literals with correctly-typed elements.
func TestGQLObjectLiteral_MixedList(t *testing.T) {
	if got := gqlObjectLiteral(map[string]any{"n": map[string]any{"_in": []any{1, 2, 3}}}); got != `{n: {_in: [1, 2, 3]}}` {
		t.Errorf("[]any ints: got %s", got)
	}
	if got := gqlObjectLiteral(map[string]any{"s": map[string]any{"_in": []string{"a", "b"}}}); got != `{s: {_in: ["a", "b"]}}` {
		t.Errorf("[]string: got %s", got)
	}
}

// TestGQLObjectLiteral_MultiNinRewritten pins the engine workaround: a
// multi-element _nin is silently ignored by the server (the bugs exclusion
// showed dismissed rows with Hide done on), so it renders as an equivalent
// _not/_in clause inside _and. A single-element _nin is honoured as-is and
// stays untouched.
func TestGQLObjectLiteral_MultiNinRewritten(t *testing.T) {
	got := gqlObjectLiteral(map[string]any{"stateId": map[string]any{"_nin": []string{"a", "b"}}})
	want := `{_and: [{_not: {stateId: {_in: ["a", "b"]}}}]}`
	if got != want {
		t.Errorf("multi _nin: got  %s\nwant %s", got, want)
	}
	if got := gqlObjectLiteral(map[string]any{"stateId": map[string]any{"_nin": []string{"a"}}}); got != `{stateId: {_nin: ["a"]}}` {
		t.Errorf("single _nin should pass through: got %s", got)
	}
}

// TestGQLObjectLiteral_MultiNinBesideOtherClause proves the hoisted _and
// coexists with untouched sibling predicates (top-level keys AND together,
// so semantics are preserved).
func TestGQLObjectLiteral_MultiNinBesideOtherClause(t *testing.T) {
	got := gqlObjectLiteral(map[string]any{
		"groupId": "g-1",
		"stateId": map[string]any{"_nin": []any{"a", "b"}},
	})
	want := `{_and: [{_not: {stateId: {_in: ["a", "b"]}}}], groupId: "g-1"}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
