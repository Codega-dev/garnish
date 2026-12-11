package cards

import (
	"fmt"
	"sort"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
)

// StateIDLookup resolves workflow-state ids at design time for the Filter
// step's match count. *gqlsource.WorkflowStateIDs satisfies it.
type StateIDLookup interface {
	// Matching returns the ids of the states whose column field equals
	// value, or nil while the lookup is in flight or nothing matches.
	Matching(field, value string) []string
	// States returns every cached workflow state, or nil while the lookup
	// is in flight.
	States() []gqlsource.WorkflowState
	// Drain reports whether the background fetch completed since the last
	// call, clearing the flag.
	Drain() bool
}

// derivedStateField is the workflow-state column the count resolves Derived
// clauses against; a Derived clause on any other key is a page-set clause
// the count cannot resolve.
const derivedStateField = "stateId"

// DerivedCountFilter resolves the dataset's Derived clauses into the count's
// filter literal. A Derived clause on derivedStateField with a loaded
// lookup, no gates, and every predicate matching resolves to its
// deduplicated state-id union under the clause's operator (an empty Op is
// _nin). Every unresolved Derived clause and every record-scope clause
// counts in excluded; the count's caption notes them. An empty union
// follows the clause's empty policy: EmptySkipQuery skips the count,
// EmptyUseValue passes the empty set through, and any other policy excludes
// the clause. Constant, widget and context clauses contribute nothing, as
// they never did. lit is nil when no key resolved.
func DerivedCountFilter(filter map[string]models.Ref, states StateIDLookup) (lit map[string]any, excluded int, skip bool) {
	keys := make([]string, 0, len(filter))
	for key := range filter {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		ref := filter[key]
		if ref.Kind != models.RefKindDerived {
			if ref.Kind == models.RefKindRecord {
				excluded++
			}
			continue
		}
		op := string(ref.Op)
		if op == "" {
			op = string(models.OpNin)
		}
		unresolvable := key != derivedStateField || states == nil ||
			states.States() == nil || len(ref.Derived) == 0
		for _, pred := range ref.Derived {
			if pred.Gate != "" || pred.Field == "" {
				unresolvable = true
				break
			}
		}
		if unresolvable {
			excluded++
			continue
		}
		matches := make([][]string, len(ref.Derived))
		emptyPreds := 0
		for i, pred := range ref.Derived {
			matches[i] = states.Matching(pred.Field, pred.Value)
			if len(matches[i]) == 0 {
				emptyPreds++
			}
		}
		if emptyPreds == len(ref.Derived) {
			switch ref.OnEmpty {
			case models.EmptySkipQuery:
				return nil, excluded, true
			case models.EmptyUseValue:
				if lit == nil {
					lit = map[string]any{}
				}
				lit[key] = map[string]any{op: []string{}}
			default:
				excluded++
			}
			continue
		}
		if emptyPreds > 0 {
			excluded++
			continue
		}
		var ids []string
		seen := map[string]bool{}
		for _, m := range matches {
			for _, id := range m {
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
		if lit == nil {
			lit = map[string]any{}
		}
		lit[key] = map[string]any{op: ids}
	}
	if len(lit) == 0 {
		lit = nil
	}
	return lit, excluded, skip
}

// countCaption words the match-count caption, noting the page-set clauses
// the count excluded: none reads as the bare count, and one or more note
// how many clauses are not resolved or depend on the open record.
func countCaption(n, excluded int) string {
	switch {
	case excluded == 0:
		return fmt.Sprintf("%d rows match", n)
	case excluded == 1:
		return fmt.Sprintf("%d rows match — excludes 1 page-set clause that is not resolved or depends on the open record", n)
	default:
		return fmt.Sprintf("%d rows match — excludes %d page-set clauses that are not resolved or depend on the open record", n, excluded)
	}
}
