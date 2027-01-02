package servedpage

import "encoding/json"

// A list in a card can have its rows from the card's own row (List.Column): a handler that
// answers pages with the places in them says all at once.

// within is the answer that the column of the card's row is, and its window.
func (s *scope) within(column string, offset, limit int) json.RawMessage {
	var all []any
	if s.row != nil && s.row.Node != nil {
		all, _ = s.row.Node.Record[column].([]any)
	}
	from := min(offset, len(all))
	to := len(all)
	if limit > 0 {
		to = min(to, from+limit)
	}
	raw, err := json.Marshal(map[string]any{"rows": all[from:to], "total": len(all)})
	if err != nil {
		return json.RawMessage(`{}`) // it was JSON before
	}
	return raw
}
