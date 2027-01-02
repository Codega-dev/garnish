package gqlsource

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/ratelimited"
)

// maxResponse caps the response body read into memory. One page of rows is
// small; anything larger is a misbehaving server.
const maxResponse = 8 << 20 // 8 MiB

// AuthError is returned by doGraphQL when the server responds with HTTP 401.
// Callers (Source.Page, AggregateSource.Fetch, …) can type-check for it to
// trigger re-authentication rather than surfacing a generic data error.
type AuthError string

func (e AuthError) Error() string { return "gqlsource: auth: " + string(e) }

// RateLimitedError reports an HTTP 429 from the GraphQL endpoint. Callers
// that fetch in a loop (Source.Page, ticketchat) must back off for at least
// RetryAfter instead of retrying immediately: immediate retries hold the
// server's rate budget at zero and turn one slow client into a log flood.
// RetryAfter is <= 0 when the server sent no usable Retry-After header.
type RateLimitedError struct {
	RetryAfter time.Duration
	Body       string
}

func (e RateLimitedError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("gqlsource: rate limited (HTTP 429), retry after %s: %s",
			e.RetryAfter.Round(time.Second), e.Body)
	}
	return fmt.Sprintf("gqlsource: rate limited (HTTP 429): %s", e.Body)
}

// parseRetryAfter reads a Retry-After header value: delta-seconds, or an
// HTTP date. Unparseable and past values yield 0 — the caller falls back
// to its own backoff.
func parseRetryAfter(h http.Header) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// gqlRequest is the GraphQL-over-HTTP request body.
type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

// gqlResponse is the GraphQL-over-HTTP response envelope.
type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

type gqlError struct {
	Message string `json:"message"`
}

// buildQuery assembles the list query for queryField selecting id plus the
// named fields. id is always selected — it is the RowKey. The query takes
// a $limit (required) and $offset (zero on first page) and returns a flat
// array of rows, matching the codegen engine's `<plural>(limit, offset)`
// shape.
//
// When filter is non-empty, an inline GraphQL object literal is emitted
// in the `filter:` arg position — the codegen engine builds a typed
// FilterInput per table whose fields are camelCase column names, so the
// caller must pass keys already in that form (e.g. groupId, not group_id).
// String values are JSON-quoted; numbers and booleans render bare;
// anything else falls back to fmt.Sprint (callers should stick to the
// engine's actual filter types: scalar strings/ints/bools/UUIDs).
//
// When orderBy is non-empty, an inline list literal is emitted in the
// `orderBy:` arg. Field names appear unquoted (they're GraphQL enum
// values, one per camelCase column). Directions ASC/DESC are also enum
// values; empty Direction is omitted so the engine applies its default.
func buildQuery(queryField string, fieldNames, extraFields []string, filter map[string]any, orderBy []OrderClause, withAccess ...bool) string {
	q, err := buildQueryChecked(queryField, fieldNames, extraFields, filter, orderBy, withAccess...)
	if err != nil {
		return encodeInvalidQuery(err)
	}
	return q
}

// buildQueryChecked is buildQuery with name validation: every caller-supplied
// name rendered into the document is checked and the error returned before a
// query string is produced.
func buildQueryChecked(queryField string, fieldNames, extraFields []string, filter map[string]any, orderBy []OrderClause, withAccess ...bool) (string, error) {
	if err := ValidateGraphQLName("table", queryField); err != nil {
		return "", err
	}
	paths := append(append([]string{}, fieldNames...), extraFields...)
	if len(withAccess) > 0 && withAccess[0] {
		paths = append(paths, "_access { writable delete moves }")
	}
	sel, err := buildSelectionChecked(paths)
	if err != nil {
		return "", err
	}
	args := []string{}
	if len(filter) > 0 {
		literal, err := gqlObjectLiteralChecked(filter)
		if err != nil {
			return "", err
		}
		args = append(args, "filter: "+literal)
	}
	if len(orderBy) > 0 {
		list, err := gqlOrderByListChecked(orderBy)
		if err != nil {
			return "", err
		}
		args = append(args, "orderBy: "+list)
	}
	args = append(args, "limit: $limit", "offset: $offset")
	return fmt.Sprintf(
		"query Page($limit: Int!, $offset: Int) { %s(%s) { %s } }",
		queryField, strings.Join(args, ", "), sel), nil
}

// buildSelection assembles a query's selection set from the column field
// paths. "id" is always selected. A plain name emits as a scalar; a dotted
// path "rel.field" emits a nested relationship block, and fields sharing a
// relationship are grouped into one block ("groupRole.name" + "groupRole.path"
// → "groupRole { name path }"). Arbitrary depth nests recursively. The
// relationship name is the GraphQL field omni exposes for the FK (the FK
// column minus its Id suffix); the column's Field stores the full path.
func buildSelection(fieldNames []string) string {
	sel, err := buildSelectionChecked(fieldNames)
	if err != nil {
		return encodeInvalidQuery(err)
	}
	return sel
}

func buildSelectionChecked(fieldNames []string) (string, error) {
	return selectionSetChecked(append([]string{"id"}, fieldNames...))
}

// selectionSet renders one level of a selection: deduped scalars in order,
// then one nested block per relationship (recursing on the remaining path).
func selectionSet(paths []string) string {
	sel, err := selectionSetChecked(paths)
	if err != nil {
		return encodeInvalidQuery(err)
	}
	return sel
}

func selectionSetChecked(paths []string) (string, error) {
	var scalars, rels []string
	var raw []string
	scalarSeen := map[string]bool{}
	relPaths := map[string][]string{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if p == "_access { writable delete moves }" {
			// The pre-rendered `_access` sub-selection buildQueryChecked
			// appends: carried through verbatim, after the scalars and
			// relation blocks. Only this exact literal is trusted.
			raw = append(raw, p)
			continue
		}
		if err := validateGraphQLPath("field", p); err != nil {
			return "", err
		}
		head, rest, nested := strings.Cut(p, ".")
		if !nested {
			if !scalarSeen[head] {
				scalarSeen[head] = true
				scalars = append(scalars, head)
			}
			continue
		}
		if _, ok := relPaths[head]; !ok {
			rels = append(rels, head)
		}
		relPaths[head] = append(relPaths[head], rest)
	}
	parts := append([]string{}, scalars...)
	for _, rel := range rels {
		sub, err := selectionSetChecked(relPaths[rel])
		if err != nil {
			return "", err
		}
		parts = append(parts, rel+" { "+sub+" }")
	}
	parts = append(parts, raw...)
	return strings.Join(parts, " "), nil
}

// OrderEnumValue maps a column name to the engine's order-enum value. omni
// names each `<Table>OrderField` value after the column's snake_case DSL name
// in upper case (created_at → CREATED_AT), while datasets and callers name
// columns in camelCase (createdAt) or snake_case. Sending the camelCase name
// is a validation error for the whole query, so a sorted table would load no
// rows at all. A value that is already upper case passes through.
func OrderEnumValue(field string) string {
	var b strings.Builder
	for i, r := range field {
		switch {
		case r >= 'A' && r <= 'Z':
			if i > 0 && field[i-1] != '_' && !(field[i-1] >= 'A' && field[i-1] <= 'Z') {
				b.WriteByte('_')
			}
			b.WriteRune(r)
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'A')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// gqlOrderByList renders an OrderClause slice as a GraphQL list of
// inline objects. Field and Direction render unquoted because they are
// enum values, not strings.
func gqlOrderByList(clauses []OrderClause) string {
	list, err := gqlOrderByListChecked(clauses)
	if err != nil {
		return encodeInvalidQuery(err)
	}
	return list
}

func gqlOrderByListChecked(clauses []OrderClause) (string, error) {
	var b strings.Builder
	b.WriteByte('[')
	for i, c := range clauses {
		if i > 0 {
			b.WriteString(", ")
		}
		if err := ValidateGraphQLName("orderBy field", c.Field); err != nil {
			return "", err
		}
		field := OrderEnumValue(c.Field)
		if err := ValidateGraphQLName("orderBy field", field); err != nil {
			return "", err
		}
		if d := c.Direction; d != "" {
			if err := ValidateGraphQLName("orderBy direction", d); err != nil {
				return "", err
			}
		}
		b.WriteString("{field: ")
		b.WriteString(field)
		if d := c.Direction; d != "" {
			b.WriteString(", direction: ")
			b.WriteString(d)
		}
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return b.String(), nil
}

// gqlObjectLiteral renders a Go map as a GraphQL object literal:
// `{key1: value1, key2: value2}`. Keys are sorted for deterministic
// output (cache stability, test diffability). Before rendering, a
// multi-element _nin list is rewritten (see hoistMultiNin) because the
// engine silently drops _nin with more than one element. Values:
//   - string → JSON-quoted; this preserves backslash and double-quote
//     escapes, matching GraphQL's StringValue grammar
//   - int / int64 / float64 → rendered bare
//   - bool → true/false
//   - everything else → fmt.Sprint (defensive; callers shouldn't hit it)
func gqlObjectLiteral(m map[string]any) string {
	literal, err := gqlObjectLiteralChecked(m)
	if err != nil {
		return encodeInvalidQuery(err)
	}
	return literal
}

func gqlObjectLiteralChecked(m map[string]any) (string, error) {
	m = hoistMultiNin(m)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteString(", ")
		}
		if err := ValidateGraphQLName("filter key", k); err != nil {
			return "", err
		}
		b.WriteString(k)
		b.WriteString(": ")
		if err := writeGQLValueChecked(&b, m[k]); err != nil {
			return "", err
		}
	}
	b.WriteByte('}')
	return b.String(), nil
}

// hoistMultiNin rewrites every `{col: {_nin: [>1 ids]}}` in the filter into
// `{_not: {col: {_in: ids}}}`, collected into a top-level `_and` clause.
// The engine honours a single-element _nin and any _in, but silently ignores
// a multi-element _nin — the whole filter behaves as if the clause were not
// there, so the bugs page showed dismissed rows with Hide done on. The _not
// form is exactly equivalent (verified live: identical row sets) and every
// render site flows through gqlObjectLiteral, so this one rewrite covers the
// paging, aggregate, and option queries. Single-element _nin is left alone;
// combinators (_and/_or/_not) recurse so block-authored filters are covered
// too. A pre-existing _and list is extended, never replaced.
func hoistMultiNin(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	var extra []any
	for k, v := range m {
		switch k {
		case "_and", "_or":
			if lst, ok := v.([]any); ok {
				nl := make([]any, len(lst))
				for i, e := range lst {
					if em, ok := e.(map[string]any); ok {
						nl[i] = hoistMultiNin(em)
					} else {
						nl[i] = e
					}
				}
				out[k] = nl
				continue
			}
		case "_not":
			if em, ok := v.(map[string]any); ok {
				out[k] = hoistMultiNin(em)
				continue
			}
		}
		if om, ok := v.(map[string]any); ok && len(om) == 1 {
			if ids, ok := om["_nin"]; ok && sliceLen(ids) > 1 {
				extra = append(extra, map[string]any{"_not": map[string]any{k: map[string]any{"_in": ids}}})
				continue
			}
		}
		out[k] = v
	}
	if len(extra) == 0 {
		return out
	}
	if prev, ok := out["_and"].([]any); ok {
		extra = append(prev, extra...)
	} else if _, has := out["_and"]; has {
		return m
	}
	out["_and"] = extra
	return out
}

// sliceLen reports the length of a listed slice value (the []string behind a
// derived exclusion, the []any behind a JSON-decoded block filter), or -1 for
// a non-slice. asList is the one list of the slice types this package handles;
// an unlisted slice type reads -1 here rather than being inspected by reflect.
func sliceLen(v any) int {
	if l, ok := asList(v); ok {
		return len(l)
	}
	return -1
}

// gqlEnum is a value that must render as a bare GraphQL enum literal rather
// than a quoted string. omni types an enum column's filter operators to the
// column's own enum type (Users_kindEnum), and a quoted string fails validation
// against it — the query errors rather than returning nothing, so the
// distinction is load-bearing, not cosmetic.
//
// The literal is the enum's NAME, which omni takes exactly as the DSL writes
// the value (schema.enumType), so it is the stored value unchanged ("page", not
// "PAGE"); only the quoting differs from a string operand.
type gqlEnum string

// writeGQLList renders a GraphQL list literal, recursing through writeGQLValue
// so element types (strings, numbers, nested objects) format the same as
// anywhere else.
func writeGQLList(b *strings.Builder, xs []any) {
	_ = writeGQLListChecked(b, xs)
}

func writeGQLListChecked(b *strings.Builder, xs []any) error {
	b.WriteByte('[')
	for i, e := range xs {
		if i > 0 {
			b.WriteString(", ")
		}
		if err := writeGQLValueChecked(b, e); err != nil {
			return err
		}
	}
	b.WriteByte(']')
	return nil
}

func writeGQLValue(b *strings.Builder, v any) {
	_ = writeGQLValueChecked(b, v)
}

func writeGQLValueChecked(b *strings.Builder, v any) error {
	switch x := v.(type) {
	case gqlEnum:
		// Bare, unquoted: an enum value is a GraphQL identifier, not a string.
		// The plain-string case below JSON-quotes, which fails validation against
		// an enum-typed argument.
		if err := ValidateGraphQLName("enum value", string(x)); err != nil {
			return err
		}
		b.WriteString(string(x))
	case map[string]any:
		// A nested operator object, e.g. {_eq: "Ada"} — the codegen
		// engine's per-column filter shape. Rendered recursively so a
		// flat scalar still emits flat for callers that pass one.
		literal, err := gqlObjectLiteralChecked(x)
		if err != nil {
			return err
		}
		b.WriteString(literal)
	case []any:
		// A list-valued operator, e.g. {_in: ["a", "b"]}. JSON-parsed filters
		// (the block's `filter:` line) decode arrays as []any, so this is the
		// shape list operators arrive in. Without it the default branch would
		// stringify the whole slice ("[a b]") and _in would match nothing.
		return writeGQLListChecked(b, x)
	case []string:
		lst := make([]any, len(x))
		for i, s := range x {
			lst[i] = s
		}
		return writeGQLListChecked(b, lst)
	case string:
		q, _ := json.Marshal(x)
		b.Write(q)
	case int:
		fmt.Fprintf(b, "%d", x)
	case int64:
		fmt.Fprintf(b, "%d", x)
	case float64:
		fmt.Fprintf(b, "%g", x)
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	default:
		q, _ := json.Marshal(fmt.Sprint(v))
		b.Write(q)
	}
	return nil
}

// sortStrings is a tiny local sort to keep gqlObjectLiteral output
// deterministic without dragging sort.Strings into the import set when
// gqlsource is already tight on dependencies.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// doGraphQL POSTs a GraphQL operation to endpoint and returns the
// response's raw "data" payload. A GraphQL-level error (the response
// "errors" array) and a transport/HTTP error both come back as a non-nil
// Go error. It is the shared transport behind both fetchPage (queries)
// and Source.Execute (mutations).
func doGraphQL(ctx context.Context, client *http.Client, endpoint, apiKey, query string, vars map[string]any) (json.RawMessage, error) {
	if err := decodeInvalidQuery(query); err != nil {
		return nil, err
	}
	body, err := json.Marshal(gqlRequest{Query: query, Variables: vars})
	if err != nil {
		return nil, fmt.Errorf("gqlsource: encoding request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("gqlsource: building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gqlsource: contacting %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return nil, fmt.Errorf("gqlsource: reading response: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, AuthError(strings.TrimSpace(string(raw)))
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		retry := parseRetryAfter(resp.Header)
		ratelimited.Refused(retry)
		return nil, RateLimitedError{
			RetryAfter: retry,
			Body:       strings.TrimSpace(string(raw)),
		}
	}
	var gr gqlResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return nil, fmt.Errorf("gqlsource: HTTP %d with an unreadable body: %s",
			resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if len(gr.Errors) > 0 {
		return nil, fmt.Errorf("gqlsource: %s", gr.Errors[0].Message)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gqlsource: server returned HTTP %d", resp.StatusCode)
	}
	return gr.Data, nil
}

// fetchPage POSTs the list query to the GraphQL endpoint and returns the
// rows in the response. The caller decides when the stream is exhausted
// (a returned count less than the requested limit).
func fetchPage(ctx context.Context, client *http.Client, endpoint, apiKey, queryField, queryText string, limit, offset int) ([]map[string]any, error) {
	if err := ValidateGraphQLName("table", queryField); err != nil {
		return nil, err
	}
	vars := map[string]any{"limit": limit, "offset": offset}
	data, err := doGraphQL(ctx, client, endpoint, apiKey, queryText, vars)
	if err != nil {
		return nil, err
	}
	var byField map[string]json.RawMessage
	if err := json.Unmarshal(data, &byField); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding response data: %w", err)
	}
	rowsRaw, ok := byField[queryField]
	if !ok {
		return nil, fmt.Errorf("gqlsource: response has no %q field", queryField)
	}
	var rows []map[string]any
	if err := json.Unmarshal(rowsRaw, &rows); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding %s rows: %w", queryField, err)
	}
	return rows, nil
}
