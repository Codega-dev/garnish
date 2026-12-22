package gqlpage

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// StateIDsNamed maps wanted state names to the ids of the workflow states
// carrying them — the half of "resolve the wanted states" each feed does
// with its own workflow lookup. An empty names selects every state in
// states. ok is false when nothing matched: a mis-seeded workflow must read
// as an empty queue, never as every state. ids come back sorted so the
// filter literal is stable across runs.
func StateIDsNamed(states map[string]string, names []string) (ids []string, ok bool) {
	if len(names) == 0 {
		for id := range states {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		return ids, len(ids) > 0
	}
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[n] = true
	}
	for id, name := range states {
		if want[name] {
			ids = append(ids, id)
			ok = true
		}
	}
	sort.Strings(ids) // stable filter order across runs
	return ids, ok
}

// DefaultPageSize is the fixed page size the feeds read with. It is chosen
// so one reply stays well under the 8 MiB gql.Client body cap even for rows
// whose `data` column is large: a 200-row page of a few-kilobyte side-channel
// is a few hundred KiB, and a feed that still needs `data` relies on this
// page size (never on a whole-table reply) to stay under the cap.
const DefaultPageSize = 200

// DefaultMaxRows is the safety-net bound a read keeps so a misbehaving
// server cannot page forever. Reaching it is NOT silent: Complete reports
// false and RowsRead says how many rows arrived, so the caller must show or
// log once that the feed is incomplete.
const DefaultMaxRows = 20000

// Read describes one paged, state-filtered read of a table's rows.
type Read struct {
	// Field is the table's GraphQL root field, e.g. "bugs".
	Field string
	// Fields is the selection set — only the columns the caller uses. The
	// feeds that no longer need a row's `data` keep it out of here; a feed
	// that still needs one or two values out of `data` keeps it, and
	// relies on PageSize to keep the reply well under the body cap.
	Fields []string
	// StateIDs are the state ids the rows must be in — the feed resolved
	// wanted state names to ids through its own workflow lookup. Empty
	// means no state filter, which is never what a feed wants.
	StateIDs []string
	// PageSize is one page's row cap; 0 selects DefaultPageSize.
	PageSize int
	// MaxRows bounds the whole read; 0 selects DefaultMaxRows.
	MaxRows int
}

// Result is one ReadAll's outcome.
type Result struct {
	// Rows are every matching row, in the server's stable order
	// (CREATED_AT asc, then ID asc).
	Rows []json.RawMessage
	// Complete reports whether the server ran out of rows. False means
	// the read hit MaxRows: it is truncated, and the caller must show or
	// log that once — never drop it silently.
	Complete bool
	// RowsRead is len(Rows).
	RowsRead int
}

// ReadAll pages through a table until the server has no more rows the
// filter matches. No matching row is dropped, every request carries the
// state filter and a limit no larger than the page size, and the order is
// stable so a page boundary can neither shuffle nor skip a row.
//
// It stops when a page comes back short, when MaxRows is reached
// (Complete == false), or when ctx ends (ctx's error is returned).
func ReadAll(ctx context.Context, exec Executor, r Read) (Result, error) {
	if exec == nil {
		return Result{}, fmt.Errorf("gqlpage: no executor")
	}
	if strings.TrimSpace(r.Field) == "" {
		return Result{}, fmt.Errorf("gqlpage: read without a field")
	}
	if len(r.Fields) == 0 {
		return Result{}, fmt.Errorf("gqlpage: read of %s without columns", r.Field)
	}
	page := r.PageSize
	if page <= 0 {
		page = DefaultPageSize
	}
	maxRows := r.MaxRows
	if maxRows <= 0 {
		maxRows = DefaultMaxRows
	}
	res := Result{}
	for {
		want := min(page, maxRows-len(res.Rows))
		if want <= 0 {
			return res, nil // res.Complete stays false: truncated at MaxRows
		}
		rows, err := onePage(ctx, exec, r, len(res.Rows), want)
		if err != nil {
			return Result{}, err
		}
		res.Rows = append(res.Rows, rows...)
		res.RowsRead = len(res.Rows)
		// A short page means the table is exhausted. A server that ignores
		// limit still makes progress, because offset moves past every row
		// seen, so a full page alone never loops forever.
		if len(rows) < want {
			res.Complete = true
			return res, nil
		}
		if len(res.Rows) >= maxRows {
			return res, nil // Complete false: the safety net caught it
		}
	}
}

// onePage asks for one page: the state filter, the stable order, limit and
// offset. The limit argument is the page size (never more), so no request
// asks for more rows than the page size.
func onePage(ctx context.Context, exec Executor, r Read, offset, want int) ([]json.RawMessage, error) {
	var sb strings.Builder
	sb.WriteString(`query($ids: [String!], $off: Int!, $lim: Int!) { `)
	sb.WriteString(r.Field)
	sb.WriteString(`(filter: {stateId: {_in: $ids}}, orderBy: [{field: CREATED_AT, direction: ASC}, {field: ID, direction: ASC}], limit: $lim, offset: $off) { `)
	sb.WriteString(strings.Join(r.Fields, " "))
	sb.WriteString(` } }`)
	vars := map[string]any{"ids": r.StateIDs, "off": offset, "lim": want}
	raw, err := exec.Execute(ctx, sb.String(), vars)
	if err != nil {
		return nil, fmt.Errorf("gqlpage: reading %s: %w", r.Field, err)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("gqlpage: decoding the %s page: %w", r.Field, err)
	}
	listRaw, ok := data[r.Field]
	if !ok || len(listRaw) == 0 || string(listRaw) == "null" {
		return nil, nil
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(listRaw, &rows); err != nil {
		return nil, fmt.Errorf("gqlpage: decoding the %s rows: %w", r.Field, err)
	}
	return rows, nil
}
