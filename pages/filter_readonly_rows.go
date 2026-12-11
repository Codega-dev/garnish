package pages

import (
	"sort"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// readOnlyFilterRows renders the Filter step's pass-through entries the user
// cannot edit inline — page-set (Derived) clauses and record-scope operands —
// as read-only caption rows, one per entry in sorted key order, so a
// dataset's conditions all show instead of hiding the ones authored elsewhere.
// Each row is a single Label (no field combo, operator combo, operand editor
// or remove button); nil when pass holds none of them.
func readOnlyFilterRows(prefix string, pass map[string]models.Ref) []*inputs.Label {
	keys := make([]string, 0, len(pass))
	for k := range pass {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var rows []*inputs.Label
	for _, k := range keys {
		ref := pass[k]
		switch ref.Kind {
		case models.RefKindDerived, models.RefKindRecord:
			rows = append(rows, bindCaption(prefix+"-ro-"+k, DescribeNonEditableRef(k, ref)))
		}
	}
	return rows
}
