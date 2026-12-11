package pages

import (
	"strings"

	"example.com/garnish/app/models"
)

// DescribeNonEditableRef renders the Filter step's one-line text for a
// dataset filter clause the user cannot edit inline: a record-scope operand,
// a page-set (Derived) clause, or any other page-configured ref. The wording
// is fixed by the product owner; row renderers must not invent their own.
func DescribeNonEditableRef(field string, ref models.Ref) string {
	title := readOnlyFilterTitle(field)
	switch ref.Kind {
	case models.RefKindRecord:
		return "Record scope: the open record's id (known at runtime)"
	case models.RefKindDerived:
		op := string(ref.Op)
		if op == "" {
			op = string(models.OpNin)
		}
		if len(ref.Derived) > 0 {
			parts := make([]string, 0, len(ref.Derived))
			for _, p := range ref.Derived {
				part := p.Field + " = " + p.Value
				if p.Gate != "" {
					part += " when " + p.Gate
				}
				parts = append(parts, part)
			}
			return title + " " + readOnlyOpPhrase(op) + ": " + strings.Join(parts, ", ") + " (set by the page)"
		}
		switch ref.OnEmpty {
		case models.EmptyDropClause:
			return title + " " + readOnlyOpPhrase(op) + " (set by the page) (no filter while empty)"
		case models.EmptySkipQuery:
			return title + " " + readOnlyOpPhrase(op) + " (set by the page) (no rows while empty)"
		default: // EmptyUseValue
			text := strings.TrimSpace(title + " = " + ref.Source)
			if text == title { // empty Source: keep the comparison visible
				text += " ="
			}
			return text + " (set by the page)"
		}
	default:
		return title + " (set by the page)"
	}
}

// readOnlyFilterTitle titles a filter field for the read-only text: the
// humanized field with a trailing Id/ID stripped (stateId → "State"). A field
// equal to "id" in any case keeps its raw form; an empty field reads
// "Page-set clause".
func readOnlyFilterTitle(field string) string {
	if field == "" {
		return "Page-set clause"
	}
	if strings.EqualFold(field, "id") {
		return field
	}
	base := field
	if len(base) > 2 && (strings.HasSuffix(base, "ID") || strings.HasSuffix(base, "Id")) {
		base = base[:len(base)-2]
	}
	t := strings.TrimSpace(humanizeField(base))
	if t == "" {
		return field
	}
	return t
}

// readOnlyOpPhrase renders a filter operator for the read-only text: the four
// set operators read as words, anything else shows its raw op string.
func readOnlyOpPhrase(op string) string {
	switch op {
	case string(models.OpEq):
		return "is"
	case string(models.OpNeq):
		return "is not"
	case string(models.OpIn):
		return "is in"
	case string(models.OpNin):
		return "is not in"
	default:
		return op
	}
}
