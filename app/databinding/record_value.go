package databinding

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
)

// RecordValueFor reads one column of the row w's record scope is showing — the
// value a "record.<column>" condition compares. A dotted column walks nested
// relationship maps ("assignee.name"). Nil when w carries no scope, the scope
// holds no row yet, or the column is absent: a condition reading it sees an
// unset value.
func RecordValueFor(w core.Widget, column string) any {
	var cur any = RecordFor(w).Row()
	for _, part := range strings.Split(column, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[part]
	}
	return cur
}
