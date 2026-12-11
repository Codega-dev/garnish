package datasetio

import (
	"fmt"
	"strings"

	"example.com/garnish/app/models"
)

// maxChainLevels mirrors inputs.MaxChainLevels: the Configure-data Hierarchy
// step authors at most four depths. Deeper nesting belongs in a dedicated
// view, not a tree.
const maxChainLevels = 4

// ValidateLevels checks a chained-levels binding structurally, before
// anything emits it: 1–4 levels, every level naming a table and a label,
// the root unscoped and every deeper level carrying the foreign-key field
// that scopes it to its parent. A dataset without Levels always validates:
// flat bindings are unaffected.
func ValidateLevels(ds models.Dataset) error {
	return ValidateLevelsWith(ds, nil)
}

// ValidateLevelsWith is ValidateLevels plus the schema check: when fieldsOf is
// non-nil, every entry of a level's Columns must be a field of that level's
// table (a dotted path "group.name" is checked by its first segment, the
// relationship field). fieldsOf is the same lookup the Columns step uses; a
// table it knows nothing about (nil result) is not checked, so an offline
// schema never blocks authoring. Empty column entries are blank slots.
func ValidateLevelsWith(ds models.Dataset, fieldsOf func(table string) []string) error {
	if len(ds.Levels) == 0 {
		return nil
	}
	if len(ds.Levels) > maxChainLevels {
		return fmt.Errorf("levels: need 1..%d levels, got %d", maxChainLevels, len(ds.Levels))
	}
	for i, l := range ds.Levels {
		where := fmt.Sprintf("level %d", i)
		if strings.TrimSpace(l.Table) == "" {
			return fmt.Errorf("%s: no table", where)
		}
		if strings.TrimSpace(l.Label) == "" {
			return fmt.Errorf("%s: no label field", where)
		}
		if err := validateLevelColumns(where, l, fieldsOf); err != nil {
			return err
		}
		if i == 0 {
			if strings.TrimSpace(l.ParentField) != "" {
				return fmt.Errorf("%s: root level must not scope to a parent", where)
			}
			continue
		}
		if strings.TrimSpace(l.ParentField) == "" {
			return fmt.Errorf("%s: no parent field scoping it to level %d", where, i-1)
		}
	}
	return nil
}

// emitChainBinding renders the chained-levels wiring for a rows dataset
// targeting a Tree: one inputs.ChainedSource built from the dataset's
// Levels (gqlsource.ChainFromLevels), driven through the same
// databinding.Bind rows path as a flat source. The chain source satisfies
// databinding.FilterSource (SetFilter re-scopes the root and reloads), so
// widget-driven filters and manual refresh keep working.
func emitChainBinding(ds models.Dataset, bc BindContext, srcVar, bindingVar, targetVar, dsVar, manual, filters string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.ChainFromLevels(cfg.ServerURL, cfg.DataToken(), %s.Levels)\n",
		srcVar, dsVar)
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, srcVar)
	b.WriteString(savedFilterLine(bc, ds, targetVar))
	fmt.Fprintf(&b, "\t%s := databinding.Bind(databinding.Config{Source: %s, %sFilters: %s})\n",
		bindingVar, srcVar, manual, filters)
	fmt.Fprintf(&b, "\t%s.SubscribeReload(%s.Refresh)\n", targetVar, bindingVar)
	fmt.Fprintf(&b, "\t%s.SubscribeUpdate(%s.Poll)\n", targetVar, bindingVar)
	return b.String()
}

// validateLevelColumns checks one level's Columns against the schema lookup
// (skipped when there is none, or it does not know the table).
func validateLevelColumns(where string, l models.LevelBinding, fieldsOf func(string) []string) error {
	if fieldsOf == nil || len(l.Columns) == 0 {
		return nil
	}
	known := fieldsOf(l.Table)
	if len(known) == 0 {
		return nil
	}
	set := make(map[string]bool, len(known))
	for _, f := range known {
		set[f] = true
	}
	for _, c := range l.Columns {
		if c == "" {
			continue
		}
		root, _, _ := strings.Cut(c, ".")
		if !set[root] {
			return fmt.Errorf("%s: column %q is not a field of %s", where, c, l.Table)
		}
	}
	return nil
}
