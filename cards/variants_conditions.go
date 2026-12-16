package cards

import (
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// This file gives the Variants tab per-row field conditions: a variant can say
// "rows whose status is overdue wear ErrorContainer", and every instance using
// the variant evaluates it (catalog.ApplyVariant hands the list to the widget).
// Only per-row fields (catalog FieldSpec.PerRow) take conditions here — a
// widget-level condition reads page state (other widgets, a bound record) that
// a variant cannot know, so those live on the instance, in the inspector.

// variantConds is the row model over the selected variant's FieldConditionals.
func (v *Variants) variantConds() *fieldConditions {
	if v.conds == nil {
		v.conds = &fieldConditions{prefix: "vc-cond"}
	}
	fc := v.conds
	fc.get = func(field string) []catalog.Conditional {
		vr, _ := catalog.LookupVariant(v.base, v.variantName)
		return append([]catalog.Conditional(nil), vr.FieldConditionals[field]...)
	}
	fc.set = func(field string, rows []catalog.Conditional) {
		v.editVariant(func(vr *catalog.Variant) {
			if len(rows) == 0 {
				delete(vr.FieldConditionals, field)
				if len(vr.FieldConditionals) == 0 {
					vr.FieldConditionals = nil
				}
				return
			}
			if vr.FieldConditionals == nil {
				vr.FieldConditionals = map[string][]catalog.Conditional{}
			}
			vr.FieldConditionals[field] = append([]catalog.Conditional(nil), rows...)
		})
	}
	fc.schema = func(string) predicate.Schema {
		if v.RowSchema == nil {
			return nil
		}
		return v.RowSchema()
	}
	fc.reload = func() {
		v.fieldsSrc.Reload()
		v.styleSrc.Reload()
	}
	fc.expand = func(key data.Key) {
		for _, g := range []*inputs.PropertyGrid{v.fieldsGrid, v.styleGrid} {
			if g != nil && g.ExpandKey(key) {
				return
			}
		}
	}
	return fc
}

// conditionRow dresses a Variants-tab field row for conditions: a per-row
// field on an editable variant takes them; every other row is returned as it
// is.
func (v *Variants) conditionRow(row inputs.PropertyRow, spec catalog.FieldSpec, owned bool) inputs.PropertyRow {
	if !owned || !spec.PerRow || !conditionable(spec) {
		return row
	}
	return v.variantConds().decorate(row, spec.Name, spec)
}

// conditionKids serves a conditional field row's children: one row per
// condition plus the otherwise row. Kid rows carry no toggle, so nothing is
// padded into the Show column.
func (v *Variants) conditionKids(parent data.Key) []inputs.PropertyRow {
	_, name, ok := strings.Cut(string(parent), ":")
	if !ok || strings.Contains(name, "/") {
		return nil
	}
	spec, ok := catalog.FieldSpecFor(v.base, name)
	if !ok || !spec.PerRow {
		return nil
	}
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	owned := !vr.BuiltIn || DevEditGlimmerVariants
	cur := spec.Default
	if e, ok := v.effValues[name]; ok {
		cur = e
	}
	fc := v.variantConds()
	return fc.kidRows(name, parent, spec, func(s string) any { return decodeConditionValue(spec, s) }, inputs.PropertyRow{Field: spec, Value: cur, ReadOnly: !owned || !editorTypeMatchesDefault(spec)})
}
