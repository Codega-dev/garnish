package pages

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Filter step and a bound table's own column funnel author the same idea —
// a column compared against a value — so they share one operator vocabulary:
// glimmer's inputs.FilterOp, offered per column kind by inputs.FilterOpsFor and
// labelled by inputs.FilterOpLabel. This file is the seam between that
// vocabulary and the design-time model (models.FilterOp, which IS the engine's
// operator string). Keeping the list on glimmer's side is what stops the
// wizard from offering "greater than" on a text column while the funnel over
// the same column offers "contains".

// queryOp maps a glimmer operator to the engine operator a clause persists. ok
// is false for an operator a models.Ref cannot carry: the set operators (Source
// is one value, not a list) and starts-with (whose engine form is an _ilike
// pattern the stored value would have to carry). clauseOps drops those from
// what a clause offers, so a clause can never hold one.
func queryOp(op inputs.FilterOp) (models.FilterOp, bool) {
	switch op {
	case inputs.FilterEquals:
		return models.OpEq, true
	case inputs.FilterNotEquals:
		return models.OpNeq, true
	case inputs.FilterContains:
		return models.OpSearch, true
	case inputs.FilterGreaterThan:
		return models.OpGt, true
	case inputs.FilterLessThan:
		return models.OpLt, true
	}
	return "", false
}

// widgetOp maps a persisted engine operator back to the one the editor shows.
// The substring-ish operators all read as "contains"; anything else — including
// the zero value, which Ref.Operator already resolves to _eq — reads as equals.
func widgetOp(op models.FilterOp) inputs.FilterOp {
	switch op {
	case models.OpNeq:
		return inputs.FilterNotEquals
	case models.OpSearch, models.OpILike, models.OpLike:
		return inputs.FilterContains
	case models.OpGt:
		return inputs.FilterGreaterThan
	case models.OpLt:
		return inputs.FilterLessThan
	}
	return inputs.FilterEquals
}

// clauseOps is the operator set a clause on a column of this kind offers: the
// funnel's own set for that kind, minus the operators a Ref cannot carry.
func clauseOps(kind inputs.FilterKind) []inputs.FilterOp {
	ops := inputs.FilterOpsFor(kind)
	out := make([]inputs.FilterOp, 0, len(ops))
	for _, op := range ops {
		if _, ok := queryOp(op); ok {
			out = append(out, op)
		}
	}
	return out
}

// opSlot returns op's position in ops, or 0 (the first operator, always
// "equals" or "contains") when the set no longer offers it — the same fallback
// the funnel's editor makes when a stored operator doesn't fit a column.
func opSlot(ops []inputs.FilterOp, op inputs.FilterOp) int {
	for i, o := range ops {
		if o == op {
			return i
		}
	}
	return 0
}

// dslBaseIsNumeric reports whether a DSL base type compares as a number, so a
// column of that type offers greater/less-than and types its operand instead of
// picking it. Derived from dslBaseToGoType rather than a second list of type
// names, so a new numeric base only has to be classified once.
func dslBaseIsNumeric(base string) bool {
	switch dslBaseToGoType(base) {
	case "int", "float64":
		return true
	}
	return false
}
