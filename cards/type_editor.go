package cards

import (
	"strings"

	"example.com/garnish/app/models"
)

// KnownGoTypes is the Go types the field grid's Type column always offers;
// the DSL round-trips exactly these plus `uuid.UUID`.
var KnownGoTypes = []string{
	"string", "int", "int64", "float64", "bool", "time.Time", "[]byte",
}

// fieldTypeOptions is the Type column's choice list: KnownGoTypes, then
// uuid.UUID (imported foreign keys carry it), then every other non-empty
// type the fields already use, in field order, each once. A field's type is
// therefore always among the options, so its cell never shows blank.
func fieldTypeOptions(fields []models.TableField) []string {
	out := append([]string{}, KnownGoTypes...)
	out = append(out, "uuid.UUID")
	seen := map[string]bool{}
	for _, o := range out {
		seen[o] = true
	}
	for _, f := range fields {
		if f.Type == "" || seen[f.Type] {
			continue
		}
		seen[f.Type] = true
		out = append(out, f.Type)
	}
	return out
}

// ParseEnumList splits the committed enum text on commas, strips the
// "values: " prefix the row shows in display mode, and discards empty
// tokens so "values: a, b , c" produces [a b c]. Whitespace inside a
// value is preserved.
//
// Exported: the format is shared designer display syntax — widgets
// renders it (domain_nodes attr rows) and this editor parses it back.
func ParseEnumList(committed string) []string {
	committed = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(committed), "values:"))
	if committed == "" {
		return nil
	}
	parts := strings.Split(committed, ",")
	out := parts[:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
