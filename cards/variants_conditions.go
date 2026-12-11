package cards

import (
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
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
		var walk func(w core.Widget) bool
		walk = func(w core.Widget) bool {
			if tt, ok := w.(*inputs.Tree); ok && tt.ExpandKey(key) {
				return true
			}
			for _, ch := range w.Children() {
				if walk(ch) {
					return true
				}
			}
			return false
		}
		walk(v)
	}
	return fc
}

// conditionCells dresses a Variants-tab field row for conditions: a per-row
// field on an editable variant gains the ⊕ beside its name, and once it has
// conditions its value cell states the count and the row expands.
func (v *Variants) conditionCells(spec catalog.FieldSpec, key data.Key, seed any, name, value core.Widget, owned bool) (core.Widget, core.Widget, bool) {
	if !owned || !spec.PerRow || !conditionable(spec) {
		return name, value, false
	}
	fc := v.variantConds()
	sf := widgetschemaFieldsFor(v.base)[spec.Name]
	add := fc.addButton("vc-add-"+spec.Name, spec.Name, key, encodeConditionValue(spec, sf, seed))
	nameCell := fc.nameCell("vc-nc-"+spec.Name, name, add)
	n := len(fc.get(spec.Name))
	if n == 0 {
		return nameCell, value, false
	}
	return nameCell, valueLabel("vc-count-"+spec.Name, conditionCountText(n)), true
}

// conditionKids serves a conditional field row's children, padded to the
// tab's three columns (the Show column has nothing to toggle per condition).
func (v *Variants) conditionKids(parent data.Key) []data.Row {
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
	sf := widgetschemaFieldsFor(v.base)[name]
	cur := spec.Default
	if e, ok := v.effValues[name]; ok {
		cur = e
	}
	fc := v.variantConds()
	valueCell := func(id, value string, commit func(string)) core.Widget {
		return v.fieldValueEditor(id, spec, sf, decodeConditionValue(spec, value), owned, func(val any) {
			commit(encodeConditionValue(spec, sf, val))
		})
	}
	otherwise := v.fieldValueEditor("vc-ow-"+name, spec, sf, cur, owned, func(val any) {
		v.editVariant(func(vr *catalog.Variant) { setVariantFieldOverride(vr, name, val) })
	})
	kids := fc.childRows(name, parent, valueCell, otherwise)
	for i := range kids {
		kids[i].Cells = append([]core.Widget{inputs.NewLabel(string(kids[i].Key)+"-pad", "")}, kids[i].Cells...)
	}
	return kids
}
