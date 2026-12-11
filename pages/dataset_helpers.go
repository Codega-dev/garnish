package pages

import (
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/inputs"
)

// Shared dataset-authoring helpers for the Configure-data wizard and the
// inspector's data-source section.

// datasetName derives a lowerCamel dataset name from a widget id
// ("tickets-table" → "ticketsTable").
func datasetName(id string) string {
	var b strings.Builder
	upNext := false
	for i, r := range id {
		switch {
		case r == '-' || r == '_' || r == ' ':
			upNext = true
		case upNext:
			b.WriteString(strings.ToUpper(string(r)))
			upNext = false
		case i == 0:
			b.WriteString(strings.ToLower(string(r)))
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "dataset"
	}
	return out
}

func walkNodes(n *models.NodeJSON, fn func(*models.NodeJSON)) {
	if n == nil {
		return
	}
	fn(n)
	for i := range n.Children {
		walkNodes(&n.Children[i], fn)
	}
}

func indexOfString(ss []string, want string) int {
	for i, s := range ss {
		if s == want {
			return i
		}
	}
	return -1
}

func sortedFilterKeys(m map[string]models.Ref) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j-1] > keys[j]; j-- {
			keys[j-1], keys[j] = keys[j], keys[j-1]
		}
	}
	return keys
}

// valueOptResult is one completed relation-value fetch for a filter field,
// drained on Poll so the matching clause's value picker rebuilds.
type valueOptResult struct {
	field  string
	opts   []inputs.ComboOption // nil when the fetch overflowed the cap or found no rows (→ free text)
	failed bool                 // the fetch errored (permission, bad label field, network) — don't cache; allow retry
}

func comboOptionsFromValues(values []string) []inputs.ComboOption {
	out := make([]inputs.ComboOption, len(values))
	for i, v := range values {
		out[i] = inputs.ComboOption{Value: v, Label: v}
	}
	return out
}

func comboOptionsFromOptions(opts []gqlsource.Option) []inputs.ComboOption {
	out := make([]inputs.ComboOption, len(opts))
	for i, o := range opts {
		out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
	}
	return out
}
