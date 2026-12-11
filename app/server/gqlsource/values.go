package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ricochet2200/glimmer/inputs"
)

// Option is one selectable filter value: the underlying Value the query filters
// on (a row id, or an enum value) and the Label shown to the user (a related
// row's name). A relationship funnel lets the user pick by Label but filters by
// Value — so the two are tracked together.
type Option struct {
	Value string // what the filter compares against (FK id, enum value)
	Label string // what the user sees (related name, enum value)

	// Detail is the option's supporting text, shown as the muted second line of
	// its dropdown row; "" leaves the option single-line. It carries what the
	// source already knows about a choice the label alone doesn't explain — a
	// workflow state beside what being in it means.
	Detail string
}

// ComboOptions adapts a slice of Options to the glimmer ComboBox's option-pair
// type — the bridge the generated in-cell dropdown uses to feed ColumnOptions /
// TransitionOptions results into inputs.CellDropdown. Nil in, nil out.
func ComboOptions(opts []Option) []inputs.ComboOption {
	if opts == nil {
		return nil
	}
	out := make([]inputs.ComboOption, len(opts))
	for i, o := range opts {
		out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label, Detail: o.Detail}
	}
	return out
}

// ValueQuery describes one relation option list: which table's rows are
// offered, how each is labelled, and which rows are eligible at all.
//
// Fallback is a second label field, used for a row whose LabelField came back
// null or empty; "" for none. It exists because conventional display columns are
// routinely nullable — omni's Users.name is "Display name" and unset on every
// account — and a picker of blank rows names nothing and can't be used. The id
// is the last resort, so an option always reads as something.
//
// FilterField/FilterValue narrow the list to rows whose enum column equals a
// value: a Users table holding both people and service accounts offers only the
// people as an assignee. Both empty lists every row. FilterValue is the DSL enum
// value (what the database holds); the query renders omni's enum NAME for it.
// The pair is deliberately not a general predicate — a picker's eligibility rule
// is a classification, and an arbitrary expression here would be a query builder
// nobody asked for.
type ValueQuery struct {
	Table       string
	LabelField  string
	Fallback    string
	FilterField string
	FilterValue string
	Limit       int
}

// FetchValues lists up to q.Limit rows of q.Table as filter options: each row's
// "id" becomes Option.Value and its label field becomes Option.Label (for a
// "filter by related name" funnel — e.g. table "groupRoles", label "name").
// An empty LabelField labels each option by its id. Rows come back in server
// order; the caller treats "more than my cap" (request Limit = cap+1) as
// "too many to list — switch to search". httpc may be nil (a default client is
// used). It is the option source behind a relationship column's filter combobox.
func FetchValues(ctx context.Context, httpc *http.Client, endpoint, apiKey string, q ValueQuery) ([]Option, error) {
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	sel := "id"
	for _, f := range []string{q.LabelField, q.Fallback} {
		if f != "" && f != "id" && !strings.Contains(sel, " "+f) {
			sel += " " + f
		}
	}
	args := ""
	if q.FilterField != "" && q.FilterValue != "" {
		args = "filter: " + gqlObjectLiteral(map[string]any{
			q.FilterField: map[string]any{"_eq": gqlEnum(q.FilterValue)},
		}) + ", "
	}
	query := fmt.Sprintf("query Values($limit: Int!) { %s(%slimit: $limit) { %s } }", q.Table, args, sel)
	data, err := doGraphQL(ctx, httpc, endpoint, apiKey, query, map[string]any{"limit": q.Limit})
	if err != nil {
		return nil, err
	}
	var byField map[string]json.RawMessage
	if err := json.Unmarshal(data, &byField); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding values response: %w", err)
	}
	raw, ok := byField[q.Table]
	if !ok {
		return nil, fmt.Errorf("gqlsource: values response has no %q field", q.Table)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding %s rows: %w", q.Table, err)
	}
	out := make([]Option, 0, len(rows))
	for _, r := range rows {
		id, _ := r["id"].(string)
		out = append(out, Option{Value: id, Label: rowLabel(r, id, q.LabelField, q.Fallback)})
	}
	return out, nil
}

// rowLabel names one related row: its label field, else the fallback field, else
// its id. Each candidate has to be non-empty to win — a null display column is
// exactly the case the fallback exists for.
func rowLabel(row map[string]any, id, labelField, fallback string) string {
	for _, f := range []string{labelField, fallback} {
		if f == "" || f == "id" {
			continue
		}
		if v := strings.TrimSpace(formatValue(row[f])); v != "" {
			return v
		}
	}
	return id
}

// FetchDistinct returns up to limit distinct values of a plain (non-relationship)
// column — the option source behind that column's filter combobox, where the
// value the filter compares against IS the value the user sees (so no separate
// label, unlike FetchValues). It groups the table on the one column via omni's
// <table>GroupedBy query, which runs through the engine's scope hook, so the
// values respect @scoped just like the table's own rows. field is the GraphQL
// (camelCase) column name as held by the dataset; the group-by enum literal is
// its SCREAMING_SNAKE form. limit is the caller's cap+1, so len(result) > cap
// means "too many to list — switch to search-as-you-type". httpc may be nil.
func FetchDistinct(ctx context.Context, httpc *http.Client, endpoint, apiKey, table, field string, limit int) ([]string, error) {
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	queryField := table + "GroupedBy"
	query := fmt.Sprintf("query Distinct($limit: Int!) { %s(by: [%s], limit: $limit) { key { %s } } }",
		queryField, camelToScreamingSnake(field), field)
	data, err := doGraphQL(ctx, httpc, endpoint, apiKey, query, map[string]any{"limit": limit})
	if err != nil {
		return nil, err
	}
	var byField map[string]json.RawMessage
	if err := json.Unmarshal(data, &byField); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding distinct response: %w", err)
	}
	raw, ok := byField[queryField]
	if !ok {
		return nil, fmt.Errorf("gqlsource: distinct response has no %q field", queryField)
	}
	var groups []struct {
		Key map[string]any `json:"key"`
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding %s groups: %w", queryField, err)
	}
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, formatValue(g.Key[field]))
	}
	return out, nil
}

// camelToScreamingSnake converts a GraphQL camelCase column name to the
// SCREAMING_SNAKE enum literal omni's GroupedBy `by` argument expects
// (groupId → GROUP_ID, kind → KIND) — the inverse of omni's snake→camel
// field naming.
func camelToScreamingSnake(camel string) string {
	var b strings.Builder
	for i, r := range camel {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r)
		} else if r >= 'a' && r <= 'z' {
			b.WriteRune(r - 'a' + 'A')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
