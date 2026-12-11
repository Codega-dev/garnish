package models

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/predicate"
)

// A widget ref parses from its JSON object shape; anything else is const.
func TestParseSeriesWidgetRef(t *testing.T) {
	r, ok := ParseSeriesWidgetRef(map[string]any{"widget": "pluginPicker", "field": "value"})
	if !ok || r.Widget != "pluginPicker" || r.Field != "value" || r.SkipOnEmpty() {
		t.Fatalf("ref = %+v, %v; want pluginPicker.value drop", r, ok)
	}
	r, ok = ParseSeriesWidgetRef(map[string]any{"widget": "w", "field": "f", "onEmpty": "skip"})
	if !ok || !r.SkipOnEmpty() {
		t.Fatalf("ref = %+v, %v; want skip", r, ok)
	}
	for _, v := range []any{
		nil, "mci", 3.0,
		map[string]any{"widget": "", "field": "value"},
		map[string]any{"widget": "w"},
		map[string]any{"widget": "w", "field": "f", "onEmpty": "bogus"},
	} {
		// An unknown onEmpty degrades to drop rather than failing the leaf.
		if _, ok := ParseSeriesWidgetRef(v); ok && v != nil {
			if m, isMap := v.(map[string]any); !isMap || m["onEmpty"] != "bogus" {
				t.Errorf("value %#v parsed as a widget ref", v)
			}
		}
	}
}

func drivenLeaf(ref, field, onEmpty string) predicate.Node {
	val := map[string]any{"widget": ref, "field": field}
	if onEmpty != "" {
		val["onEmpty"] = onEmpty
	}
	return predicate.Node{Op: predicate.OpEq, Ref: "plugin", Val: val}
}

func constLeaf() predicate.Node {
	return predicate.Node{Op: predicate.OpEq, Ref: "metric", Val: "cpu"}
}

// Driven leaves resolve through the resolver beside const leaves: one
// stored shape for both.
func TestSeriesFilterMapResolvedDriven(t *testing.T) {
	filter := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		constLeaf(),
		drivenLeaf("pluginPicker", "value", ""),
	}}.Canonical()
	resolve := func(r SeriesWidgetRef) any {
		if r.Widget == "pluginPicker" {
			return "git"
		}
		return ""
	}
	m, skip := SeriesFilterMapResolved(filter, resolve)
	if skip {
		t.Fatal("skip set with all values present")
	}
	and, ok := m["_and"].([]any)
	if !ok || len(and) != 2 {
		t.Fatalf("map = %v, want two _and members", m)
	}
}

// A drop-policy empty prunes its leaf; alone that means the whole series.
func TestSeriesFilterMapResolvedDropEmpties(t *testing.T) {
	sole := drivenLeaf("pluginPicker", "value", "").Canonical()
	if m, skip := SeriesFilterMapResolved(sole, func(SeriesWidgetRef) any { return "" }); skip || m != nil {
		t.Errorf("sole dropped leaf = %v, %v; want nil map, no skip", m, skip)
	}
	mixed := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		constLeaf(),
		drivenLeaf("pluginPicker", "value", ""),
	}}.Canonical()
	m, skip := SeriesFilterMapResolved(mixed, func(SeriesWidgetRef) any { return "" })
	if skip {
		t.Fatal("drop must not skip")
	}
	and, ok := m["_and"].([]any)
	if !ok || len(and) != 1 {
		t.Fatalf("map = %v, want the const leaf surviving alone", m)
	}
	clause, ok := and[0].(map[string]any)["metric"].(map[string]any)
	if !ok || clause["_eq"] != "cpu" {
		t.Errorf("map = %v, want metric _eq cpu", m)
	}
}

// A skip-policy empty suppresses the query, even beside const leaves.
func TestSeriesFilterMapResolvedSkipEmpties(t *testing.T) {
	mixed := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		constLeaf(),
		drivenLeaf("pluginPicker", "value", "skip"),
	}}.Canonical()
	if _, skip := SeriesFilterMapResolved(mixed, func(SeriesWidgetRef) any { return "" }); !skip {
		t.Error("skip-policy empty must suppress the query")
	}
	or := predicate.Node{Op: predicate.OpOr, Args: []predicate.Node{
		constLeaf(),
		drivenLeaf("pluginPicker", "value", "skip"),
	}}.Canonical()
	if _, skip := SeriesFilterMapResolved(or, func(SeriesWidgetRef) any { return "" }); !skip {
		t.Error("skip inside an OR must still suppress the query")
	}
}

// Without a resolver a driven leaf fails open to the whole series, and a
// widget value in a presence operator fails rather than guessing.
func TestSeriesFilterMapResolvedNeedsResolver(t *testing.T) {
	driven := drivenLeaf("pluginPicker", "value", "").Canonical()
	if m := SeriesFilterMap(driven); m != nil {
		t.Errorf("unresolved driven leaf = %v, want nil", m)
	}
	empty := predicate.Node{Op: predicate.OpEmpty, Ref: "plugin", Val: map[string]any{"widget": "w", "field": "f"}}
	if m, _ := SeriesFilterMapResolved(empty.Canonical(), func(SeriesWidgetRef) any { return "x" }); m != nil {
		t.Errorf("presence op with widget value = %v, want nil", m)
	}
}

// A column-pinned ref reaches the resolver whole: the resolver decides
// what the column means, the model just carries it.
func TestSeriesFilterMapResolvedRowColumn(t *testing.T) {
	filter := predicate.Node{Op: predicate.OpEq, Ref: "plugin",
		Val: map[string]any{"widget": "Tree1", "field": "selectedRow", "column": "name"}}.Canonical()
	var got SeriesWidgetRef
	m, skip := SeriesFilterMapResolved(filter, func(r SeriesWidgetRef) any {
		got = r
		return "git"
	})
	if skip {
		t.Fatal("skip set with a value present")
	}
	if got.Widget != "Tree1" || got.Field != "selectedRow" || got.Column != "name" {
		t.Fatalf("resolver saw %+v, want the full triple", got)
	}
	clause, ok := m["plugin"].(map[string]any)
	if !ok || clause["_eq"] != "git" {
		t.Errorf("map = %v, want plugin _eq git", m)
	}
	if s := SummarizeSeriesFilter(filter, nil); s != "plugin is Tree1.selectedRow.name" {
		t.Errorf("summary = %q", s)
	}
}

// The driven summary names the widget output instead of its JSON.
func TestSummarizeSeriesFilterDriven(t *testing.T) {
	filter := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		constLeaf(),
		drivenLeaf("pluginPicker", "value", ""),
	}}.Canonical()
	got := SummarizeSeriesFilter(filter, nil)
	want := "metric is cpu and plugin is pluginPicker.value"
	if got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

// A stored equality lowers to the column shape the series endpoint takes.
func TestSeriesFilterMapEquality(t *testing.T) {
	m := SeriesFilterMap(SeriesFilterCanonical("objectiveId", "obj-1"))
	clause, ok := m["objectiveId"].(map[string]any)
	if !ok || clause["_eq"] != "obj-1" {
		t.Fatalf("map = %v, want objectiveId _eq obj-1", m)
	}
}

// Every leaf operator the rule editor offers must lower to the engine
// operator the series endpoint accepts.
func TestSeriesFilterMapOperators(t *testing.T) {
	cases := []struct {
		op   string
		val  any
		want map[string]any
	}{
		{predicate.OpNe, "cpu", map[string]any{"_neq": "cpu"}},
		{predicate.OpContains, "cp", map[string]any{"_search": "cp"}},
		{predicate.OpStartsWith, "cp", map[string]any{"_ilike": "cp%"}},
		{predicate.OpGt, "3", map[string]any{"_gt": 3.0}},
		{predicate.OpGte, "3", map[string]any{"_gte": 3.0}},
		{predicate.OpLt, "3", map[string]any{"_lt": 3.0}},
		{predicate.OpLte, "3", map[string]any{"_lte": 3.0}},
		{predicate.OpBefore, "2026-01-01", map[string]any{"_lt": "2026-01-01"}},
		{predicate.OpAfter, "2026-01-01", map[string]any{"_gt": "2026-01-01"}},
		{predicate.OpIn, []string{"cpu", "rss"}, map[string]any{"_in": []string{"cpu", "rss"}}},
		{predicate.OpNotIn, []string{"cpu"}, map[string]any{"_nin": []string{"cpu"}}},
		{predicate.OpEmpty, nil, map[string]any{"_is_null": true}},
		{predicate.OpNotEmpty, nil, map[string]any{"_is_null": false}},
	}
	for _, c := range cases {
		n := predicate.Node{Op: c.op, Ref: "metric", Val: c.val}
		if c.op == predicate.OpEmpty || c.op == predicate.OpNotEmpty {
			n.Val = nil
		}
		m := SeriesFilterMap(n.Canonical())
		clause, ok := m["metric"].(map[string]any)
		if !ok {
			t.Errorf("op %s: map = %v, want a metric clause", c.op, m)
			continue
		}
		for k, want := range c.want {
			if !reflect.DeepEqual(clause[k], want) {
				t.Errorf("op %s: clause = %v, want %v", c.op, clause, c.want)
			}
		}
	}
}

// Nested groups lower recursively: the "+ group" adder the Full-density
// editor offers produces trees the query, emit, and rename paths already
// walk.
func TestSeriesFilterMapNestedGroups(t *testing.T) {
	nested := predicate.Node{Op: predicate.OpOr, Args: []predicate.Node{
		{Op: predicate.OpAnd, Args: []predicate.Node{
			{Op: predicate.OpEq, Ref: "plugin", Val: "git"},
			{Op: predicate.OpEq, Ref: "metric", Val: "cpu"},
		}},
		{Op: predicate.OpEq, Ref: "metric", Val: "rss"},
	}}.Canonical()
	m, skip := SeriesFilterMapResolved(nested, nil)
	if skip {
		t.Fatal("skip set with all values present")
	}
	or, ok := m["_or"].([]any)
	if !ok || len(or) != 2 {
		t.Fatalf("map = %v, want two _or members", m)
	}
	and, ok := or[0].(map[string]any)["_and"].([]any)
	if !ok || len(and) != 2 {
		t.Errorf("nested group = %v, want two _and members", or[0])
	}
}

// Combinators lower to the endpoint's _and/_or/_not shape.
func TestSeriesFilterMapCombinators(t *testing.T) {
	and := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "a", Val: "1"},
		{Op: predicate.OpEq, Ref: "b", Val: "2"},
	}}
	m := SeriesFilterMap(and.Canonical())
	parts, ok := m["_and"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("and map = %v, want two _and members", m)
	}
	or := predicate.Node{Op: predicate.OpOr, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "a", Val: "1"},
		{Op: predicate.OpEq, Ref: "b", Val: "2"},
	}}
	if m := SeriesFilterMap(or.Canonical()); m["_or"] == nil {
		t.Errorf("or map = %v, want _or", m)
	}
	none := predicate.None([]predicate.Node{{Op: predicate.OpEq, Ref: "a", Val: "1"}})
	if m := SeriesFilterMap(none.Canonical()); m["_not"] == nil {
		t.Errorf("none map = %v, want _not", m)
	}
}

// A damaged predicate fails open to the whole series, never to a
// silently empty chart.
func TestSeriesFilterMapFailsOpen(t *testing.T) {
	for _, in := range []string{
		"",
		"nonsense",
		predicate.Node{Op: predicate.OpEq, Ref: "", Val: "x"}.Canonical(),
		predicate.Node{Op: predicate.OpEq, Ref: "a", Val: ""}.Canonical(),
		predicate.Node{Op: predicate.OpRegex, Ref: "a", Val: "x.*"}.Canonical(),
		predicate.Node{Op: predicate.OpAnd}.Canonical(),
	} {
		if m := SeriesFilterMap(in); m != nil {
			t.Errorf("filter %q lowered to %v, want nil", in, m)
		}
	}
}

// Only a single equality feeds the single-slice readers; anything
// richer rides FilterExpr instead.
func TestSingleSeriesSlice(t *testing.T) {
	col, val, ok := SingleSeriesSlice(SeriesFilterCanonical("objectiveId", "obj-1"))
	if !ok || col != "objectiveId" || val != "obj-1" {
		t.Fatalf("slice = %q, %q, %v; want objectiveId, obj-1, true", col, val, ok)
	}
	and := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "a", Val: "1"},
		{Op: predicate.OpEq, Ref: "b", Val: "2"},
	}}
	if _, _, ok := SingleSeriesSlice(and.Canonical()); ok {
		t.Error("a two-condition tree must not read as a single slice")
	}
	if _, _, ok := SingleSeriesSlice(""); ok {
		t.Error("an empty filter must not read as a single slice")
	}
	ne := predicate.Node{Op: predicate.OpNe, Ref: "a", Val: "1"}
	if _, _, ok := SingleSeriesSlice(ne.Canonical()); ok {
		t.Error("a not-equals leaf must not read as a single slice")
	}
}

// The empty policy defaults to drop, flips to skip per leaf, and
// normalizes back by removing the key.
func TestSeriesEmptyPolicyRoundTrip(t *testing.T) {
	if got := SeriesEmptyPolicy(""); got != "drop" {
		t.Errorf("empty policy = %q, want drop", got)
	}
	if got := SeriesEmptyPolicy(SeriesFilterCanonical("a", "1")); got != "drop" {
		t.Errorf("const policy = %q, want drop", got)
	}
	driven := drivenLeaf("pluginPicker", "value", "").Canonical()
	if got := SeriesEmptyPolicy(driven); got != "drop" {
		t.Errorf("unstamped policy = %q, want drop", got)
	}
	skipped := SetSeriesEmptyPolicy(driven, "skip")
	if got := SeriesEmptyPolicy(skipped); got != "skip" {
		t.Errorf("flipped policy = %q, want skip", got)
	}
	if refs := SeriesWidgetRefs(skipped); len(refs) != 1 || !refs[0].SkipOnEmpty() {
		t.Errorf("flipped refs = %+v, want one skip ref", refs)
	}
	if got := SetSeriesEmptyPolicy(skipped, "drop"); SeriesEmptyPolicy(got) != "drop" {
		t.Errorf("unflipped policy = %q, want drop", SeriesEmptyPolicy(got))
	} else if strings.Contains(got, "onEmpty") {
		t.Errorf("unflipped filter = %q, want no onEmpty key", got)
	}
	if got := SetSeriesEmptyPolicy("nonsense", "skip"); got != "nonsense" {
		t.Errorf("invalid filter rewritten to %q, want it kept", got)
	}
}

// Renaming a widget rewrites driven leaves naming it, leaving const
// leaves and other drivers alone.
func TestRewriteSeriesWidgetRefs(t *testing.T) {
	filter := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "metric", Val: "cpu"},
		{Op: predicate.OpEq, Ref: "plugin", Val: map[string]any{"widget": "old", "field": "value"}},
		{Op: predicate.OpEq, Ref: "plugin", Val: map[string]any{"widget": "other", "field": "value"}},
	}}.Canonical()
	got := RewriteSeriesWidgetRefs(filter, "old", "new")
	refs := SeriesWidgetRefs(got)
	if len(refs) != 2 || refs[0].Widget != "new" || refs[1].Widget != "other" {
		t.Errorf("rewritten refs = %+v, want new + other", refs)
	}
	if got == filter {
		t.Error("rewrite must change the stored string")
	}
	if same := RewriteSeriesWidgetRefs(filter, "ghost", "new"); same != filter {
		t.Errorf("no-match rewrite changed the filter to %q", same)
	}
}

// Deleting a widget strips its driven leaves, pruning emptied groups; a
// filter with nothing projectable left clears.
func TestStripSeriesWidgetRefs(t *testing.T) {
	mixed := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "metric", Val: "cpu"},
		{Op: predicate.OpEq, Ref: "plugin", Val: map[string]any{"widget": "gone", "field": "value"}},
	}}.Canonical()
	got := StripSeriesWidgetRefs(mixed, map[string]bool{"gone": true})
	m, skip := SeriesFilterMapResolved(got, nil)
	if skip {
		t.Fatal("stripped filter must not skip")
	}
	and, ok := m["_and"].([]any)
	if !ok || len(and) != 1 {
		t.Fatalf("stripped map = %v, want the const leaf alone", m)
	}
	sole := predicate.Node{Op: predicate.OpEq, Ref: "plugin",
		Val: map[string]any{"widget": "gone", "field": "value"}}.Canonical()
	if got := StripSeriesWidgetRefs(sole, map[string]bool{"gone": true}); got != "" {
		t.Errorf("stripped sole leaf = %q, want empty", got)
	}
	constOnly := SeriesFilterCanonical("metric", "cpu")
	if got := StripSeriesWidgetRefs(constOnly, map[string]bool{"gone": true}); got != constOnly {
		t.Errorf("const filter rewritten to %q, want it kept", got)
	}
}
