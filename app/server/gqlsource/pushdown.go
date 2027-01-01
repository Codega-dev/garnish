package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// Push-down — Source as an inputs.FilteringSource and inputs.SortingSource.
//
// A bound Tree hands its column rules and sort to the source so they apply
// to every row the query serves, never only the rows the Tree has paged in
// (glimmer's bound-filter contract, inputs/tree_query.go). The source
// translates a rule into the engine's `<Table>Filter` input and a sort into
// its `orderBy` argument, then re-pages from the top.
//
// What it can translate is decided by the table's own schema, learned once
// by introspection (tableSchema): each column's filter input names the
// operators it accepts and whether its values are enum literals, and the
// order-field enum names the sortable columns. A rule the source cannot
// translate exactly — an unknown column, an operator the column's filter
// type lacks, a regex, a dotted path with no foreign key — is refused, and
// the Tree loads every row and filters in memory instead. Refusing is
// always correct; translating approximately never is.
//
// Text comparisons mirror the in-memory matcher, which is case-insensitive:
// equality and set membership on a text column use escaped _ilike, never
// the case-sensitive _eq/_in.
//
// **invariant:** the query filter is the binding's filter (SetFilter) AND
// the Tree's rules (SetRules), combined under _and — neither ever replaces
// the other.
// **invariant:** SupportsRule never blocks: before the schema is known it
// starts a background introspection and refuses, so the Tree's fallback
// stays correct and the next refresh delegates.

var (
	_ inputs.FilteringSource = (*Source)(nil)
	_ inputs.SortingSource   = (*Source)(nil)
)

// tableSchema is what introspection learns about one list query.
type tableSchema struct {
	// filter maps a filter input field (camelCase column) to its operators.
	filter map[string]filterColumn
	// order holds the order-field enum values (OrderEnumValue spelling).
	order map[string]bool
	// hasAccess reports whether the row type carries `_access`.
	hasAccess bool
}

// filterColumn describes one column's filter input type.
type filterColumn struct {
	ops  map[string]bool // operator fields: _eq, _ilike, _gt, …
	enum bool            // _eq takes an enum literal, not a string
	typ  string          // the scalar the operators take: UUID, Int, Timestamptz, …
}

// schemaCache shares introspection across every Source for the same
// endpoint and list query; a stale entry only makes a rule fall back.
var schemaCache sync.Map // endpoint+"\x00"+query → *tableSchema

// schemaState is a Source's view of its table schema.
type schemaState struct {
	schema   *tableSchema
	inflight bool
	failed   bool
}

// tableSchemaFor returns the cached schema, or nil while it is unknown —
// starting one background introspection the first time it is asked.
func (s *Source) tableSchemaFor() *tableSchema {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.schema.schema != nil {
		return s.schema.schema
	}
	if v, ok := schemaCache.Load(endpointKey(s.endpoint, s.query)); ok {
		s.schema.schema = v.(*tableSchema)
		return s.schema.schema
	}
	if s.schema.inflight || s.schema.failed || s.query == "" {
		return nil
	}
	s.schema.inflight = true
	go func() {
		ts, err := introspectTable(context.Background(), s, s.query)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.schema.inflight = false
		if err != nil {
			s.schema.failed = true
			return
		}
		schemaCache.Store(endpointKey(s.endpoint, s.query), ts)
		s.schema.schema = ts
	}()
	return nil
}

// accessKnown reports whether the row type carries `_access`, fetching
// only the one `__type` probe when the answer is not already known. Page
// calls it from its fetch goroutine, never the UI goroutine. The first page therefore selects `_access` when the
// server has it; a server without the field reports false and the query
// stays byte for byte the one sent today. The probe's answer is shared
// through accessCache (a second Source for the same endpoint and query
// does not refetch) and through a known table schema, which already
// learned it. Callers must not hold s.mu: the probe is a network
// round-trip. Synchronous probes are serialised by schemaMu; the
// background full introspection may run concurrently — both may store
// the same answer, and a failed probe is not cached, so a later page
// retries.
func (s *Source) accessKnown() bool {
	if s.shownOnly {
		return false
	}
	s.schemaMu.Lock()
	defer s.schemaMu.Unlock()
	s.mu.Lock()
	if s.schema.schema != nil {
		has := s.schema.schema.hasAccess
		s.mu.Unlock()
		return has
	}
	if s.accessProbed {
		has := s.accessOK
		s.mu.Unlock()
		return has
	}
	s.mu.Unlock()
	if v, ok := accessCache.Load(endpointKey(s.endpoint, s.query)); ok {
		s.mu.Lock()
		s.accessProbed, s.accessOK = true, v.(bool)
		s.mu.Unlock()
		return v.(bool)
	}
	has, answered := rowTypeHasAccess(context.Background(), s, s.query)
	if !answered {
		// A transient failure says nothing about the server: do not
		// remember it, so a later page probes again.
		return false
	}
	accessCache.Store(endpointKey(s.endpoint, s.query), has)
	s.mu.Lock()
	s.accessProbed, s.accessOK = true, has
	s.mu.Unlock()
	return has
}

// rowTypeHasAccess probes whether the row type named after query
// carries `_access`. The row type is named after the query field
// (tickets → Ticket). answered is false when the probe failed (transport
// error, bad JSON); a server that answers but has no such type or field
// reports has=false, answered=true.
func rowTypeHasAccess(ctx context.Context, s *Source, query string) (has, answered bool) {
	raw, err := doGraphQL(ctx, s.http, s.endpoint, s.resolveKey(),
		`query RowType($f: String!) { __type(name: $f) { fields { name } } }`,
		map[string]any{"f": rowTypeName(query)})
	if err != nil {
		return false, false
	}
	var resp struct {
		Type *struct {
			Fields []struct {
				Name string `json:"name"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return false, false
	}
	if resp.Type == nil {
		return false, true
	}
	for _, f := range resp.Type.Fields {
		if f.Name == "_access" {
			return true, true
		}
	}
	return false, true
}

var accessCache sync.Map // endpoint+"\x00"+query → bool

// introspectTable learns query's filter and order schema in two requests:
// the root field's argument types, then both input types' fields.
func introspectTable(ctx context.Context, s *Source, query string) (*tableSchema, error) {
	const rootQ = `{ __schema { queryType { fields { name args { name type { name kind ofType { name kind ofType { name kind } } } } } } } }`
	// Learn whether the row type carries `_access` in the same pass.
	accessOK, _ := rowTypeHasAccess(ctx, s, query)
	raw, err := doGraphQL(ctx, s.http, s.endpoint, s.resolveKey(), rootQ, nil)
	if err != nil {
		return nil, err
	}
	var root struct {
		Schema struct {
			QueryType struct {
				Fields []struct {
					Name string `json:"name"`
					Args []struct {
						Name string  `json:"name"`
						Type typeRef `json:"type"`
					} `json:"args"`
				} `json:"fields"`
			} `json:"queryType"`
		} `json:"__schema"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("gqlsource: introspection: %w", err)
	}
	var filterType, orderType string
	for _, f := range root.Schema.QueryType.Fields {
		if f.Name != query {
			continue
		}
		for _, a := range f.Args {
			switch a.Name {
			case "filter":
				filterType = a.Type.named()
			case "orderBy":
				orderType = a.Type.named()
			}
		}
	}
	ts := &tableSchema{filter: map[string]filterColumn{}, order: map[string]bool{}, hasAccess: accessOK}
	if filterType == "" && orderType == "" {
		return ts, nil
	}
	const typeQ = `query T($f: String!, $o: String!) {
  f: __type(name: $f) { inputFields { name type { name kind inputFields { name type { name kind ofType { name kind } } } } } }
  o: __type(name: $o) { inputFields { name type { name kind ofType { name kind enumValues { name } } enumValues { name } } } }
}`
	raw, err = doGraphQL(ctx, s.http, s.endpoint, s.resolveKey(), typeQ, map[string]any{"f": filterType, "o": orderType})
	if err != nil {
		return nil, err
	}
	var types struct {
		F *struct {
			InputFields []struct {
				Name string `json:"name"`
				Type struct {
					Name        string `json:"name"`
					Kind        string `json:"kind"`
					InputFields []struct {
						Name string  `json:"name"`
						Type typeRef `json:"type"`
					} `json:"inputFields"`
				} `json:"type"`
			} `json:"inputFields"`
		} `json:"f"`
		O *struct {
			InputFields []struct {
				Name string `json:"name"`
				Type struct {
					Kind       string `json:"kind"`
					EnumValues []struct {
						Name string `json:"name"`
					} `json:"enumValues"`
					OfType *struct {
						Kind       string `json:"kind"`
						EnumValues []struct {
							Name string `json:"name"`
						} `json:"enumValues"`
					} `json:"ofType"`
				} `json:"type"`
			} `json:"inputFields"`
		} `json:"o"`
	}
	if err := json.Unmarshal(raw, &types); err != nil {
		return nil, fmt.Errorf("gqlsource: introspection: %w", err)
	}
	if types.F != nil {
		for _, in := range types.F.InputFields {
			if strings.HasPrefix(in.Name, "_") || in.Type.Kind != "INPUT_OBJECT" {
				continue // combinators and the ltree helper strings
			}
			col := filterColumn{ops: map[string]bool{}}
			for _, op := range in.Type.InputFields {
				col.ops[op.Name] = true
				if op.Name == "_eq" {
					col.typ = op.Type.named()
					col.enum = op.Type.namedKind() == "ENUM"
				}
			}
			ts.filter[in.Name] = col
		}
	}
	if types.O != nil {
		for _, in := range types.O.InputFields {
			if in.Name != "field" {
				continue
			}
			vals := in.Type.EnumValues
			if len(vals) == 0 && in.Type.OfType != nil {
				vals = in.Type.OfType.EnumValues
			}
			for _, v := range vals {
				ts.order[v.Name] = true
			}
		}
	}
	return ts, nil
}

// typeRef is an introspected type reference, possibly wrapped in
// NON_NULL / LIST.
type typeRef struct {
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	OfType *typeRef `json:"ofType"`
}

func (t typeRef) innermost() typeRef {
	for t.OfType != nil {
		t = *t.OfType
	}
	return t
}

func (t typeRef) named() string     { return t.innermost().Name }
func (t typeRef) namedKind() string { return t.innermost().Kind }

// columnFilterKey resolves a rule reference (a column's Field, or its
// Title when unbound) to the filter input field it filters on, and whether
// its values are foreign-key ids. ok is false for a reference no column
// binds, and for a dotted relationship path with no declared foreign key.
func (s *Source) columnFilterKey(ref string) (key string, relation bool, ok bool) {
	for _, f := range s.fields {
		field := f.Column.Field
		if strings.TrimSpace(field) == "" {
			field = f.Name
		}
		if ref != field && ref != f.Column.Title {
			continue
		}
		if fk, isRel := s.relationKeys[f.Name]; isRel {
			return fk, true, true
		}
		if f.Name == "" || strings.Contains(f.Name, ".") {
			return "", false, false
		}
		return f.Name, false, true
	}
	return "", false, false
}

// SupportsRule reports whether rule on col translates exactly into the
// engine's filter (see the push-down notes above). It never blocks.
func (s *Source) SupportsRule(_ int, rule predicate.Node) bool {
	ts := s.tableSchemaFor()
	if ts == nil {
		return false
	}
	_, ok := s.lowerRule(ts, rule)
	return ok
}

// SetRules replaces the Tree's rules and re-pages from the top. Rules the
// source would refuse are never handed here (the Tree asks SupportsRule
// first); a rule that no longer lowers (schema changed) is dropped from
// the query rather than half-applied — the Tree's next sync re-checks it.
func (s *Source) SetRules(rules map[int]predicate.Node, logic inputs.FilterLogic) {
	ts := s.tableSchemaFor()
	var clauses []any
	if ts != nil {
		cols := make([]int, 0, len(rules))
		for col := range rules {
			cols = append(cols, col)
		}
		sort.Ints(cols)
		for _, col := range cols {
			if m, ok := s.lowerRule(ts, rules[col]); ok {
				clauses = append(clauses, m)
			}
		}
	}
	var ruleFilter map[string]any
	switch {
	case len(clauses) == 1:
		ruleFilter = clauses[0].(map[string]any)
	case len(clauses) > 1 && logic == inputs.FilterLogicOr:
		ruleFilter = map[string]any{"_or": clauses}
	case len(clauses) > 1:
		ruleFilter = map[string]any{"_and": clauses}
	}
	s.mu.Lock()
	if filtersEqual(s.ruleFilter, ruleFilter) {
		s.mu.Unlock()
		return
	}
	s.ruleFilter = ruleFilter
	s.rebuildQueryLocked()
	dormant := s.dormant
	s.mu.Unlock()
	if !dormant {
		s.Reload()
	}
}

// SupportsSort reports whether the engine can order the query by col's
// field: a plain column whose order-enum value the schema lists.
func (s *Source) SupportsSort(col int) bool {
	name := s.sortField(col)
	if name == "" {
		return false
	}
	ts := s.tableSchemaFor()
	return ts != nil && ts.order[OrderEnumValue(name)]
}

// SetSort orders the query by col's field ahead of the dataset's own
// order (which stays as the tie-breaker), or restores the dataset order
// for dir SortNone, and re-pages from the top.
func (s *Source) SetSort(col int, dir inputs.SortDir) {
	var override *OrderClause
	if dir == inputs.SortAsc || dir == inputs.SortDesc {
		if name := s.sortField(col); name != "" {
			d := "ASC"
			if dir == inputs.SortDesc {
				d = "DESC"
			}
			override = &OrderClause{Field: name, Direction: d}
		}
	}
	s.mu.Lock()
	if orderEqual(s.sortOverride, override) {
		s.mu.Unlock()
		return
	}
	s.sortOverride = override
	s.rebuildQueryLocked()
	dormant := s.dormant
	s.mu.Unlock()
	if !dormant {
		s.Reload()
	}
}

// QueryPage fetches one window of the rows matching rule, ANDed with the
// source's current filter, rules and order, without touching the source's
// own paging (a type-to-search query runs beside the bound list). done is
// queued for Poll like a Page result. ok is false — and done is never
// called — when the schema cannot express rule exactly; the caller must
// then search the complete row set itself.
func (s *Source) QueryPage(rule predicate.Node, offset, limit int, done func(inputs.Page, error)) (ok bool) {
	ts := s.tableSchemaFor()
	if ts == nil {
		return false
	}
	m, ok := s.lowerRule(ts, rule)
	if !ok {
		return false
	}
	if limit <= 0 {
		limit = s.pageSize
	}
	s.mu.Lock()
	filter := m
	if base := s.effectiveFilterLocked(); len(base) > 0 {
		filter = map[string]any{"_and": []any{base, m}}
	}
	queryText := buildQuery(s.query, s.fieldNames, s.extraFields, filter, s.effectiveOrderLocked())
	s.mu.Unlock()
	go func() {
		rowsRaw, err := fetchPage(context.Background(), s.http, s.endpoint, s.resolveKey(), s.query, queryText, limit, offset)
		if err != nil {
			s.enqueue(done, inputs.Page{Total: streamingTotal}, err)
			return
		}
		rows := make([]inputs.Row, 0, len(rowsRaw))
		for _, r := range rowsRaw {
			rows = append(rows, s.fillRowAccess(s.buildRow(r)))
		}
		s.enqueue(done, inputs.Page{Items: rows, Total: streamingTotal}, nil)
	}()
	return true
}

// sortField is col's plain field name, or "" for a column the engine
// cannot order by (unbound, or a relationship path).
func (s *Source) sortField(col int) string {
	if col < 0 || col >= len(s.fields) {
		return ""
	}
	name := s.fields[col].Name
	if name == "" || strings.Contains(name, ".") {
		return ""
	}
	return name
}

func orderEqual(a, b *OrderClause) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// effectiveFilterLocked is the binding's filter AND the Tree's rules.
func (s *Source) effectiveFilterLocked() map[string]any {
	switch {
	case len(s.ruleFilter) == 0:
		return s.filter
	case len(s.filter) == 0:
		return s.ruleFilter
	default:
		return map[string]any{"_and": []any{s.filter, s.ruleFilter}}
	}
}

// effectiveOrderLocked is the Tree's sort ahead of the dataset's order,
// with the dataset's clause on the same field dropped.
func (s *Source) effectiveOrderLocked() []OrderClause {
	if s.sortOverride == nil {
		return s.orderBy
	}
	out := []OrderClause{*s.sortOverride}
	for _, c := range s.orderBy {
		if OrderEnumValue(c.Field) != OrderEnumValue(s.sortOverride.Field) {
			out = append(out, c)
		}
	}
	return out
}

// rebuildQueryLocked re-renders the page query from the current filter,
// rules and order. Caller holds s.mu.
func (s *Source) rebuildQueryLocked() {
	hasAccess := s.schema.schema != nil && s.schema.schema.hasAccess
	s.queryText = buildQuery(s.query, s.fieldNames, s.extraFields, s.effectiveFilterLocked(), s.effectiveOrderLocked(), hasAccess)
}

// lowerRule translates a rule into a `<Table>Filter` object, or reports
// false when any part of it has no exact translation.
func (s *Source) lowerRule(ts *tableSchema, n predicate.Node) (map[string]any, bool) {
	switch n.Op {
	case predicate.OpAnd, predicate.OpOr:
		if len(n.Args) == 0 {
			return nil, false
		}
		subs := make([]any, 0, len(n.Args))
		for _, a := range n.Args {
			m, ok := s.lowerRule(ts, a)
			if !ok {
				return nil, false
			}
			subs = append(subs, m)
		}
		if len(subs) == 1 {
			return subs[0].(map[string]any), true
		}
		return map[string]any{"_" + n.Op: subs}, true
	case predicate.OpNot:
		if n.Arg == nil {
			return nil, false
		}
		m, ok := s.lowerRule(ts, *n.Arg)
		if !ok {
			return nil, false
		}
		return map[string]any{"_not": m}, true
	}
	return s.lowerLeaf(ts, n)
}

// lowerLeaf translates one comparison.
func (s *Source) lowerLeaf(ts *tableSchema, n predicate.Node) (map[string]any, bool) {
	// A field-to-field comparison (ValRef) cannot lower to a where-clause
	// on one column; leave it for the compiled Program, like a map Val.
	if n.ValRef != "" {
		return nil, false
	}
	key, relation, ok := s.columnFilterKey(n.Ref)
	if !ok {
		return nil, false
	}
	col, ok := ts.filter[key]
	if !ok {
		return nil, false
	}
	clause := func(op string, v any) map[string]any {
		return map[string]any{key: map[string]any{op: v}}
	}
	if relation && s.labels != nil && s.labels.KeysByLabel(key) {
		switch n.Op {
		case predicate.OpEq, predicate.OpNe, predicate.OpIn, predicate.OpNotIn:
			return s.lowerLabelLeaf(col, key, n, clause)
		}
	}
	// Text columns compare case-insensitively, like the in-memory matcher.
	text := col.ops["_ilike"] && col.typ != "UUID" && !relation
	switch n.Op {
	case predicate.OpEmpty:
		if !col.ops["_is_null"] {
			return nil, false
		}
		if text {
			return map[string]any{"_or": []any{clause("_is_null", true), clause("_eq", "")}}, true
		}
		return clause("_is_null", true), true
	case predicate.OpNotEmpty:
		if !col.ops["_is_null"] {
			return nil, false
		}
		if text {
			return map[string]any{"_and": []any{clause("_is_null", false), clause("_neq", "")}}, true
		}
		return clause("_is_null", false), true
	case predicate.OpEq, predicate.OpNe:
		v, ok := leafScalar(n.Val)
		if !ok {
			return nil, false
		}
		m, ok := s.equality(col, key, text, v, clause)
		if !ok {
			return nil, false
		}
		if n.Op == predicate.OpNe {
			return negateKeepingNull(m, clause), true
		}
		return m, true
	case predicate.OpIn, predicate.OpNotIn:
		vals, ok := leafList(n.Val)
		if !ok || len(vals) == 0 {
			return nil, false
		}
		var m map[string]any
		if text {
			ors := make([]any, 0, len(vals))
			for _, v := range vals {
				ors = append(ors, clause("_ilike", likeEscape(v)))
			}
			m = map[string]any{"_or": ors}
			if len(ors) == 1 {
				m = ors[0].(map[string]any)
			}
		} else {
			if !col.ops["_in"] {
				return nil, false
			}
			lits := make([]any, 0, len(vals))
			for _, v := range vals {
				lit, ok := typedLiteral(col, v)
				if !ok {
					return nil, false
				}
				lits = append(lits, lit)
			}
			m = clause("_in", lits)
		}
		if n.Op == predicate.OpNotIn {
			return negateKeepingNull(m, clause), true
		}
		return m, true
	case predicate.OpContains, predicate.OpStartsWith:
		if relation || !col.ops["_ilike"] {
			return nil, false
		}
		v, ok := leafScalar(n.Val)
		if !ok {
			return nil, false
		}
		pat := likeEscape(v) + "%"
		if n.Op == predicate.OpContains {
			pat = "%" + pat
		}
		return clause("_ilike", pat), true
	case predicate.OpGt, predicate.OpGte, predicate.OpLt, predicate.OpLte, predicate.OpBefore, predicate.OpAfter:
		// Ordering compares numbers and times. A text column orders
		// lexically in SQL but numerically in memory, so it is refused.
		if text || relation || col.enum || col.typ == "UUID" {
			return nil, false
		}
		op := map[string]string{
			predicate.OpGt: "_gt", predicate.OpGte: "_gte", predicate.OpLt: "_lt", predicate.OpLte: "_lte",
			predicate.OpBefore: "_lt", predicate.OpAfter: "_gt",
		}[n.Op]
		if !col.ops[op] {
			return nil, false
		}
		v, ok := leafScalar(n.Val)
		if !ok {
			return nil, false
		}
		lit, ok := typedLiteral(col, v)
		if !ok {
			return nil, false
		}
		return clause(op, lit), true
	}
	// regex and anything unknown: no exact translation.
	return nil, false
}

// lowerLabelLeaf lowers an equality or set rule on a label-keyed relation
// (SetRelationLabels): each operand is a label standing for every related
// id carrying it, so `state = done` reads `stateId _in [each done id]`. A
// label whose ids are unknown refuses the rule — the Tree then filters the
// complete row set by its displayed text instead.
func (s *Source) lowerLabelLeaf(col filterColumn, key string, n predicate.Node, clause func(string, any) map[string]any) (map[string]any, bool) {
	if !col.ops["_in"] {
		return nil, false
	}
	var labels []string
	switch n.Op {
	case predicate.OpEq, predicate.OpNe:
		v, ok := leafScalar(n.Val)
		if !ok {
			return nil, false
		}
		labels = []string{v}
	default:
		vals, ok := leafList(n.Val)
		if !ok || len(vals) == 0 {
			return nil, false
		}
		labels = vals
	}
	var lits []any
	for _, label := range labels {
		ids, ok := s.labels.RelationIDs(key, label)
		if !ok {
			return nil, false
		}
		for _, id := range ids {
			lit, ok := typedLiteral(col, id)
			if !ok {
				return nil, false
			}
			lits = append(lits, lit)
		}
	}
	m := clause("_in", lits)
	if n.Op == predicate.OpNe || n.Op == predicate.OpNotIn {
		return negateKeepingNull(m, clause), true
	}
	return m, true
}

// equality builds `key = v`: escaped _ilike on text (case-insensitive),
// else _eq with the column's literal type.
func (s *Source) equality(col filterColumn, key string, text bool, v string, clause func(string, any) map[string]any) (map[string]any, bool) {
	if text {
		return clause("_ilike", likeEscape(v)), true
	}
	if !col.ops["_eq"] {
		return nil, false
	}
	lit, ok := typedLiteral(col, v)
	if !ok {
		return nil, false
	}
	return clause("_eq", lit), true
}

// negateKeepingNull is NOT m that still matches rows whose column is null,
// as the in-memory matcher does (an empty cell is "not equal").
func negateKeepingNull(m map[string]any, clause func(string, any) map[string]any) map[string]any {
	return map[string]any{"_or": []any{clause("_is_null", true), map[string]any{"_not": m}}}
}

// typedLiteral renders v as the column's operand type: an enum literal,
// a number, a boolean, or a string (ids, times, text).
func typedLiteral(col filterColumn, v string) (any, bool) {
	v = strings.TrimSpace(v)
	switch {
	case col.enum:
		if v == "" {
			return nil, false
		}
		return gqlEnum(v), true
	case col.typ == "Int":
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, false
		}
		return n, true
	case col.typ == "Float":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, false
		}
		return f, true
	case col.typ == "Boolean":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, false
		}
		return b, true
	}
	return v, true
}

// leafScalar reads a leaf's single operand as text.
func leafScalar(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return "", false
		}
		return x, true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case int:
		return strconv.Itoa(x), true
	case bool:
		return strconv.FormatBool(x), true
	}
	return "", false
}

// leafList reads a set leaf's operands as text, skipping blanks.
func leafList(v any) ([]string, bool) {
	var raw []any
	switch x := v.(type) {
	case []any:
		raw = x
	case []string:
		for _, s := range x {
			raw = append(raw, s)
		}
	default:
		return nil, false
	}
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		s, ok := leafScalar(r)
		if !ok {
			continue
		}
		out = append(out, s)
	}
	return out, true
}

// likeEscape escapes LIKE metacharacters so v matches literally.
func likeEscape(v string) string {
	v = strings.TrimSpace(v)
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(v)
}
