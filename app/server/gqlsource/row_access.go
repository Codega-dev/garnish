package gqlsource

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// rowTypeName names the row type a list query returns: the plural field
// singularised to the engine's type name ("tickets" → "Ticket", "users" →
// "User"). The engine names types after the table, singular — the same
// capitalisation typeRoot uses for mutations.
func rowTypeName(query string) string {
	root := typeRoot(query)
	if strings.Contains(query, "_") {
		// typeRoot leaves a prefixed table's name as written.
		return root
	}
	if len(root) > 1 && root[len(root)-1] == 's' {
		root = root[:len(root)-1]
	}
	return root
}

// fillRowAccess fills a built row from its record's `_access`, when present:
// each bound column's FieldAccess is write when the column's write field is
// in `writable` and read otherwise (a column with no write field is read),
// the row is read when `writable` is empty, and NoDelete is set when
// `delete` is false. A record with no `_access` leaves the row as built.
func (s *Source) fillRowAccess(row inputs.Row) inputs.Row {
	acc, ok := AccessOf(row.Record)
	if !ok {
		return row
	}
	writable := map[string]bool{}
	for _, f := range acc.Writable {
		writable[f] = true
	}
	fa := make(map[string]core.Access, len(s.fields))
	for i, f := range s.fields {
		wf := f.Name
		if i < len(s.writeFields) {
			wf = s.writeFields[i]
		}
		if wf == "" {
			fa[f.Name] = core.AccessRead
		} else if writable[wf] {
			fa[f.Name] = core.AccessWrite
		} else {
			fa[f.Name] = core.AccessRead
		}
	}
	row.FieldAccess = fa
	if len(acc.Writable) == 0 {
		row.Access = core.AccessRead
	}
	if !acc.Delete {
		row.NoDelete = true
	}
	return row
}

// RowAccess is the server's per-row answer to what the caller may change on
// this row as it is stored now (omni docs/kb/row-access.md): the update-input
// field names the caller may change, whether the row may be deleted, and the
// workflow state ids the caller may move this ticket to now.
type RowAccess struct {
	Writable []string
	Delete   bool
	Moves    []string
}

// AccessOf decodes the `_access` object a row carries, or reports false when
// the record carries no `_access` — a server without the field, or a row
// fetched before the source learned the row type has it.
func AccessOf(record map[string]any) (RowAccess, bool) {
	raw, ok := record["_access"].(map[string]any)
	if !ok || raw == nil {
		return RowAccess{}, false
	}
	acc := RowAccess{Delete: raw["delete"] == true}
	if ws, ok := raw["writable"].([]any); ok {
		for _, v := range ws {
			if s, ok := v.(string); ok {
				acc.Writable = append(acc.Writable, s)
			}
		}
	}
	if ms, ok := raw["moves"].([]any); ok {
		for _, v := range ms {
			if s, ok := v.(string); ok {
				acc.Moves = append(acc.Moves, s)
			}
		}
	}
	return acc, true
}

// AllowedMoves keeps, in opts order, the options whose value is in the
// record's `moves`. A record with no `_access` answer is unchanged: the
// options the caller already computed are the best available.
func AllowedMoves(record map[string]any, opts []Option) []Option {
	acc, ok := AccessOf(record)
	if !ok {
		return opts
	}
	allowed := map[string]bool{}
	for _, m := range acc.Moves {
		allowed[m] = true
	}
	out := make([]Option, 0, len(opts))
	for _, o := range opts {
		if allowed[o.Value] {
			out = append(out, o)
		}
	}
	return out
}
