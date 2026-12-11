package gqlsource

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// ticketsSchemaServer answers the two introspection queries for a tickets
// table (text title/kind, uuid assigneeId, timestamptz createdAt, enum
// priority, int points) and hands every list query to page.
func ticketsSchemaServer(t *testing.T, page func(req gqlRequest) string) (srvURL string, queries func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	op := func(name, typ, kind string) string {
		return fmt.Sprintf(`{"name":%q,"type":{"name":%q,"kind":%q}}`, name, typ, kind)
	}
	textOps := strings.Join([]string{op("_eq", "String", "SCALAR"), op("_neq", "String", "SCALAR"), op("_in", "", "LIST"), op("_ilike", "String", "SCALAR"), op("_is_null", "Boolean", "SCALAR"), op("_gt", "String", "SCALAR")}, ",")
	uuidOps := strings.Join([]string{op("_eq", "UUID", "SCALAR"), op("_in", "", "LIST"), op("_ilike", "String", "SCALAR"), op("_is_null", "Boolean", "SCALAR")}, ",")
	timeOps := strings.Join([]string{op("_eq", "Timestamptz", "SCALAR"), op("_gt", "Timestamptz", "SCALAR"), op("_lt", "Timestamptz", "SCALAR"), op("_is_null", "Boolean", "SCALAR")}, ",")
	enumOps := strings.Join([]string{op("_eq", "tickets_priorityEnum", "ENUM"), op("_in", "", "LIST"), op("_is_null", "Boolean", "SCALAR")}, ",")
	intOps := strings.Join([]string{op("_eq", "Int", "SCALAR"), op("_gt", "Int", "SCALAR"), op("_in", "", "LIST")}, ",")
	col := func(name, filterType, ops string) string {
		return fmt.Sprintf(`{"name":%q,"type":{"name":%q,"kind":"INPUT_OBJECT","inputFields":[%s]}}`, name, filterType, ops)
	}
	types := fmt.Sprintf(`{"data":{"f":{"inputFields":[%s,%s,%s,%s,%s,%s,{"name":"_and","type":{"name":null,"kind":"LIST","inputFields":null}}]},`+
		`"o":{"inputFields":[{"name":"field","type":{"kind":"NON_NULL","enumValues":null,"ofType":{"kind":"ENUM","enumValues":[{"name":"TITLE"},{"name":"KIND"},{"name":"CREATED_AT"},{"name":"POINTS"}]}}}]}}}`,
		col("title", "TextFilter", textOps), col("kind", "TextFilter", textOps), col("assigneeId", "UUIDFilter", uuidOps),
		col("createdAt", "TimestamptzFilter", timeOps), col("priority", "tickets_priorityEnumFilter", enumOps), col("points", "IntFilter", intOps))
	root := `{"data":{"__schema":{"queryType":{"fields":[{"name":"tickets","args":[` +
		`{"name":"filter","type":{"name":"TicketsFilter","kind":"INPUT_OBJECT","ofType":null}},` +
		`{"name":"orderBy","type":{"name":null,"kind":"LIST","ofType":{"name":null,"kind":"NON_NULL","ofType":{"name":"TicketsOrderClause","kind":"INPUT_OBJECT"}}}}]}]}}}}`
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		switch {
		case strings.Contains(req.Query, "__schema"):
			return root, 200
		case strings.Contains(req.Query, "__type"):
			return types, 200
		}
		mu.Lock()
		seen = append(seen, req.Query)
		mu.Unlock()
		return page(req), 200
	})
	return srv.URL, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

var ticketFields = []Field{
	{Name: "title", Column: inputs.TreeColumn{Title: "Title"}},
	{Name: "kind", Column: inputs.TreeColumn{Title: "Kind"}},
	{Name: "assignee.name", Column: inputs.TreeColumn{Title: "Assignee"}},
	{Name: "createdAt", Column: inputs.TreeColumn{Title: "Created"}},
	{Name: "priority", Column: inputs.TreeColumn{Title: "Priority"}},
	{Name: "points", Column: inputs.TreeColumn{Title: "Points"}},
	{Name: "ownerUser.name", Column: inputs.TreeColumn{Title: "Owner"}},
}

func newTicketsSource(url string, filter map[string]any) *Source {
	return New(Config{
		Endpoint: url, Query: "tickets", Eager: true, Fields: ticketFields, Filter: filter,
		OrderBy:      []OrderClause{{Field: "createdAt", Direction: "ASC"}},
		RelationKeys: map[string]string{"assignee.name": "assigneeId"},
	})
}

// waitSchema polls until the background introspection has landed.
func waitSchema(t *testing.T, s *Source) {
	t.Helper()
	probe := predicate.Node{Op: predicate.OpEq, Ref: "title", Val: "x"}
	deadline := time.Now().Add(3 * time.Second)
	for !s.SupportsRule(0, probe) {
		if time.Now().After(deadline) {
			t.Fatal("introspection never landed")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func leaf(op, ref string, val any) predicate.Node { return predicate.Node{Op: op, Ref: ref, Val: val} }

// Lowering: each supported rule's filter literal, and every refusal.
func TestPushdown_LowersRulesExactly(t *testing.T) {
	url, _ := ticketsSchemaServer(t, func(gqlRequest) string { return listJSON("tickets", "") })
	s := newTicketsSource(url, nil)
	waitSchema(t, s)
	ts := s.tableSchemaFor()

	for _, tc := range []struct {
		name string
		rule predicate.Node
		want string // gqlObjectLiteral of the lowered filter; "" = refused
	}{
		{"text equals is case-insensitive", leaf(predicate.OpEq, "kind", "Tasks"), `{kind: {_ilike: "Tasks"}}`},
		{"text equals escapes LIKE metacharacters", leaf(predicate.OpEq, "title", "50%_off"), `{title: {_ilike: "50\\%\\_off"}}`},
		{"contains", leaf(predicate.OpContains, "title", "plan"), `{title: {_ilike: "%plan%"}}`},
		{"starts with", leaf(predicate.OpStartsWith, "title", "Plan 6"), `{title: {_ilike: "Plan 6%"}}`},
		{"text one-of", leaf(predicate.OpIn, "kind", []any{"tasks", "bugs"}), `{_or: [{kind: {_ilike: "tasks"}}, {kind: {_ilike: "bugs"}}]}`},
		{"not equal keeps nulls", leaf(predicate.OpNe, "kind", "tasks"), `{_or: [{kind: {_is_null: true}}, {_not: {kind: {_ilike: "tasks"}}}]}`},
		{"text empty", leaf(predicate.OpEmpty, "title", nil), `{_or: [{title: {_is_null: true}}, {title: {_eq: ""}}]}`},
		{"relation one-of filters the foreign key", leaf(predicate.OpIn, "assignee.name", []any{"u-1", "u-2"}), `{assigneeId: {_in: ["u-1", "u-2"]}}`},
		{"enum equality is a bare literal", leaf(predicate.OpEq, "priority", "high"), `{priority: {_eq: high}}`},
		{"int ordering", leaf(predicate.OpGt, "points", "3"), `{points: {_gt: 3}}`},
		{"time after", leaf(predicate.OpAfter, "createdAt", "2026-10-01"), `{createdAt: {_gt: "2026-10-01"}}`},
		{"nested and/or", predicate.Node{Op: predicate.OpOr, Args: []predicate.Node{
			leaf(predicate.OpEq, "kind", "tasks"),
			{Op: predicate.OpAnd, Args: []predicate.Node{leaf(predicate.OpContains, "title", "x"), leaf(predicate.OpGt, "points", "1")}},
		}}, `{_or: [{kind: {_ilike: "tasks"}}, {_and: [{title: {_ilike: "%x%"}}, {points: {_gt: 1}}]}]}`},
		{"not", predicate.Node{Op: predicate.OpNot, Arg: &predicate.Node{Op: predicate.OpEq, Ref: "kind", Val: "tasks"}}, `{_not: {kind: {_ilike: "tasks"}}}`},

		{"regex is refused", leaf(predicate.OpRegex, "title", "^P"), ""},
		{"text ordering is refused (lexical vs numeric)", leaf(predicate.OpGt, "title", "5"), ""},
		{"relation text search is refused", leaf(predicate.OpContains, "assignee.name", "Rick"), ""},
		{"dotted path without a foreign key is refused", leaf(predicate.OpEq, "ownerUser.name", "Rick"), ""},
		{"unknown column is refused", leaf(predicate.OpEq, "nope", "x"), ""},
		{"enum substring is refused", leaf(predicate.OpContains, "priority", "hi"), ""},
		{"non-numeric int operand is refused", leaf(predicate.OpGt, "points", "lots"), ""},
		{"a refused leaf refuses the whole rule", predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
			leaf(predicate.OpEq, "kind", "tasks"), leaf(predicate.OpRegex, "title", "x"),
		}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := s.lowerRule(ts, tc.rule)
			if tc.want == "" {
				if ok {
					t.Fatalf("want refused, lowered to %s", gqlObjectLiteral(m))
				}
				if s.SupportsRule(0, tc.rule) {
					t.Fatal("SupportsRule accepted a rule lowerRule refuses")
				}
				return
			}
			if !ok {
				t.Fatal("refused, want lowered")
			}
			if got := gqlObjectLiteral(m); got != tc.want {
				t.Fatalf("lowered = %s\n want   %s", got, tc.want)
			}
		})
	}
}

// stubLabels is a RelationLabels keyed on assigneeId; a nil ids map is the
// unloaded state.
type stubLabels struct{ ids map[string][]string }

func (l stubLabels) KeysByLabel(fk string) bool { return fk == "assigneeId" }

func (l stubLabels) RelationIDs(fk, label string) ([]string, bool) {
	ids := l.ids[strings.ToLower(label)]
	return ids, l.ids != nil && len(ids) > 0
}

// A label-keyed relation lowers each label to every id carrying it — one
// picked "Rick" covers both Rick accounts — and refuses while the ids are
// unknown, so the Tree filters the complete set meanwhile.
func TestPushdown_LabelKeyedRelation(t *testing.T) {
	url, _ := ticketsSchemaServer(t, func(gqlRequest) string { return listJSON("tickets", "") })
	s := newTicketsSource(url, nil)
	s.SetRelationLabels(stubLabels{ids: map[string][]string{"rick": {"u-1", "u-2"}, "ann": {"u-3"}}})
	waitSchema(t, s)
	ts := s.tableSchemaFor()

	for _, tc := range []struct {
		name string
		rule predicate.Node
		want string
	}{
		{"equals covers every id with the label", leaf(predicate.OpEq, "assignee.name", "Rick"), `{assigneeId: {_in: ["u-1", "u-2"]}}`},
		{"not equal keeps nulls", leaf(predicate.OpNe, "Assignee", "rick"), `{_or: [{assigneeId: {_is_null: true}}, {_not: {assigneeId: {_in: ["u-1", "u-2"]}}}]}`},
		{"one-of unions the labels", leaf(predicate.OpIn, "assignee.name", []any{"rick", "ann"}), `{assigneeId: {_in: ["u-1", "u-2", "u-3"]}}`},
		{"empty still tests the key", leaf(predicate.OpEmpty, "assignee.name", nil), `{assigneeId: {_is_null: true}}`},
		{"an unknown label is refused", leaf(predicate.OpEq, "assignee.name", "nobody"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := s.lowerRule(ts, tc.rule)
			if tc.want == "" {
				if ok {
					t.Fatalf("want refused, lowered to %s", gqlObjectLiteral(m))
				}
				return
			}
			if !ok {
				t.Fatal("refused, want lowered")
			}
			if got := gqlObjectLiteral(m); got != tc.want {
				t.Fatalf("lowered = %s\n want   %s", got, tc.want)
			}
		})
	}

	s.SetRelationLabels(stubLabels{})
	if _, ok := s.lowerRule(ts, leaf(predicate.OpEq, "assignee.name", "Rick")); ok {
		t.Fatal("a label rule must be refused while its ids are unloaded")
	}
}

// Before introspection lands the source refuses (the Tree's fallback is
// correct meanwhile), and asking never blocks.
func TestPushdown_RefusesUntilSchemaKnown(t *testing.T) {
	release := make(chan struct{})
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		<-release
		return `{"data":{}}`, 200
	})
	defer close(release)
	s := New(Config{Endpoint: srv.URL, Query: "tickets", Fields: ticketFields})
	start := time.Now()
	if s.SupportsRule(0, leaf(predicate.OpEq, "title", "x")) {
		t.Fatal("accepted a rule before the schema was known")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("SupportsRule blocked on introspection")
	}
}

// The binding's filter and the Tree's rules are ANDed — neither replaces
// the other — and the Tree's sort leads the dataset order.
func TestPushdown_QueryCombinesBindingFilterRulesAndSort(t *testing.T) {
	url, queries := ticketsSchemaServer(t, func(gqlRequest) string { return listJSON("tickets", "") })
	s := newTicketsSource(url, map[string]any{"stateId": map[string]any{"_in": []string{"open-1", "open-2"}}})
	waitSchema(t, s)

	s.SetRules(map[int]predicate.Node{1: leaf(predicate.OpEq, "kind", "tasks")}, inputs.FilterLogicAnd)
	if !s.SupportsSort(3) || s.SupportsSort(2) {
		t.Fatalf("SupportsSort: createdAt=%v assignee.name=%v, want true/false", s.SupportsSort(3), s.SupportsSort(2))
	}
	s.SetSort(3, inputs.SortDesc)
	if _, err := fetch(t, s, "", 0, 50); err != nil {
		t.Fatal(err)
	}
	q := queries()
	got := q[len(q)-1]
	for _, want := range []string{
		`filter: {_and: [{stateId: {_in: ["open-1", "open-2"]}}, {kind: {_ilike: "tasks"}}]}`,
		`orderBy: [{field: CREATED_AT, direction: DESC}]`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("page query lacks %s:\n%s", want, got)
		}
	}

	// A new binding filter keeps the rules ANDed in.
	s.SetFilter(map[string]any{"stateId": map[string]any{"_eq": "open-3"}})
	if _, err := fetch(t, s, "", 0, 50); err != nil {
		t.Fatal(err)
	}
	q = queries()
	if got := q[len(q)-1]; !strings.Contains(got, `{_and: [{stateId: {_eq: "open-3"}}, {kind: {_ilike: "tasks"}}]}`) {
		t.Fatalf("SetFilter dropped the Tree's rules:\n%s", got)
	}

	// Clearing rules and sort restores the binding's filter and the dataset order.
	s.SetRules(nil, inputs.FilterLogicAnd)
	s.SetSort(-1, inputs.SortNone)
	if _, err := fetch(t, s, "", 0, 50); err != nil {
		t.Fatal(err)
	}
	q = queries()
	got = q[len(q)-1]
	if strings.Contains(got, "_and") || !strings.Contains(got, `orderBy: [{field: CREATED_AT, direction: ASC}]`) {
		t.Fatalf("cleared query still carries rules or the override:\n%s", got)
	}
}

// End to end — the Tickets-page bug. A bound Tree filters its Kind column;
// the matches sit past the first page. The rule must reach the query, so
// every match comes back without the Tree paging through the table.
func TestPushdown_BoundTreeFindsEveryMatch(t *testing.T) {
	row := func(i int, kind string) string {
		return fmt.Sprintf(`{"id":"t%03d","title":"t%03d","kind":%q}`, i, i, kind)
	}
	url, queries := ticketsSchemaServer(t, func(req gqlRequest) string {
		if strings.Contains(req.Query, `kind: {_ilike: "tasks"}`) {
			var rows []string
			for _, i := range []int{3, 70, 95, 118} {
				rows = append(rows, row(i, "tasks"))
			}
			return listJSON("tickets", strings.Join(rows, ","))
		}
		off, _ := req.Variables["offset"].(float64)
		lim, _ := req.Variables["limit"].(float64)
		var rows []string
		for i := int(off); i < int(off+lim) && i < 119; i++ {
			rows = append(rows, row(i, "requirements"))
		}
		return listJSON("tickets", strings.Join(rows, ","))
	})
	s := newTicketsSource(url, nil)
	waitSchema(t, s)

	tt := inputs.NewTable("tickets")
	tt.PageLimit = 50
	tt.SetSource(s)
	pump := func(until func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !until() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out; visible=%d", len(tt.VisibleNodes()))
			}
			tt.Update()
			time.Sleep(2 * time.Millisecond)
		}
	}
	loaded := func() int {
		n := 0
		for _, node := range tt.VisibleNodes() {
			if node.Record != nil {
				n++
			}
		}
		return n
	}
	pump(func() bool { return loaded() == 50 })

	tt.SetColumnFilter(1, inputs.ColumnFilter{Op: inputs.FilterEquals, Value: "tasks"})
	pump(func() bool { return loaded() == 4 })
	for _, q := range queries() {
		if strings.Contains(q, "_ilike") {
			return // the rule reached the server
		}
	}
	t.Fatal("no page query carried the rule")
}

// collectQuery runs a StringAdapter Query to completion, pumping Poll.
func collectQuery(t *testing.T, a *StringAdapter, s *Source, filter string) []string {
	t.Helper()
	var got []string
	done := false
	a.Query(filter, 0, 100, func(p data.Page[string], err error) {
		if err != nil {
			t.Errorf("Query: %v", err)
		}
		got, done = p.Items, true
	})
	deadline := time.Now().Add(3 * time.Second)
	for !done {
		if time.Now().After(deadline) {
			t.Fatal("Query never answered")
		}
		s.Poll()
		time.Sleep(2 * time.Millisecond)
	}
	return got
}

// Regression: the adapter's Query ignored the typed text and returned the
// first page, so an autocomplete searched only that page. The search now
// goes to the server as a contains rule on the label field.
func TestStringAdapter_QueryPushesTheSearch(t *testing.T) {
	url, queries := ticketsSchemaServer(t, func(req gqlRequest) string {
		if strings.Contains(req.Query, `title: {_ilike: "%plan 61%"}`) {
			return listJSON("tickets", `{"id":"t-61","title":"Plan 61"}`)
		}
		return listJSON("tickets", `{"id":"t-1","title":"first page only"}`)
	})
	s := New(Config{Endpoint: url, Query: "tickets", Eager: true, Fields: FieldsFromNames([]string{"title"})})
	waitSchema(t, s)
	a := NewStringAdapter(s)
	defer a.Close()
	if got := collectQuery(t, a, s, "plan 61"); len(got) != 1 || got[0] != "Plan 61" {
		t.Fatalf("Query = %v, want the server's match [Plan 61]", got)
	}
	q := queries()
	if !strings.Contains(q[len(q)-1], "_ilike") {
		t.Fatalf("the search never reached the server: %s", q[len(q)-1])
	}
}

// When the schema is unknown (introspection fails), the adapter searches
// the complete label set itself — every page, not the first.
func TestStringAdapter_QueryFallsBackToTheCompleteSet(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "__schema") || strings.Contains(req.Query, "__type") {
			return `{"errors":[{"message":"introspection disabled"}]}`, 200
		}
		off, _ := req.Variables["offset"].(float64)
		lim, _ := req.Variables["limit"].(float64)
		var rows []string
		for i := int(off); i < int(off+lim) && i < 1200; i++ {
			rows = append(rows, fmt.Sprintf(`{"id":"r%d","title":"row %d"}`, i, i))
		}
		return listJSON("tickets", strings.Join(rows, ",")), 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "tickets", Eager: true, Fields: FieldsFromNames([]string{"title"})})
	a := NewStringAdapter(s)
	defer a.Close()
	got := collectQuery(t, a, s, "row 1199")
	if len(got) != 1 || got[0] != "row 1199" {
		t.Fatalf("Query = %v, want the last row found by searching every page", got)
	}
}
