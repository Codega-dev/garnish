package models

import (
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/predicate"
)

// FieldConditions is one widget field's ordered condition → value list,
// authored in the inspector on an instance. First match wins; the field's own
// value (its prop, or its variant's) is the otherwise, so a field with no
// FieldConditions entry is exactly a plain field — adding and removing
// conditions never touches the plain value.
//
// A widget-level field's conditions read page context — another widget's
// value ("<id>.<output>") or the record of the enclosing record scope
// ("record.<column>") — and are evaluated by the generated bindConditions. A
// per-row field's (catalog FieldSpec.PerRow) read the row's columns and
// state.* flags and are handed to the widget, which evaluates each row.
//
// Like Datasets they are not in the project save file: each persists as a
// package-level `var <Page><Target><Field>Conditions = models.FieldConditions{…}`
// in the page's sibling .go file (gowrite/goread).
type FieldConditions struct {
	Target string
	Field  string
	Rows   []catalog.Conditional
}

// RecordRefPrefix starts a condition ref that reads the enclosing record
// scope's row: "record.status".
const RecordRefPrefix = "record."

// ConditionsFor returns a copy of target's field conditions (nil: none).
func (d *Document) ConditionsFor(target, field string) []catalog.Conditional {
	if d == nil {
		return nil
	}
	for _, fc := range d.Conditions {
		if fc.Target == target && fc.Field == field {
			return append([]catalog.Conditional(nil), fc.Rows...)
		}
	}
	return nil
}

// SetConditions replaces target's field conditions; an empty list removes the
// entry, returning the field to plain.
func (d *Document) SetConditions(target, field string, rows []catalog.Conditional) {
	if d == nil {
		return
	}
	for i := range d.Conditions {
		if d.Conditions[i].Target == target && d.Conditions[i].Field == field {
			if len(rows) == 0 {
				d.Conditions = append(d.Conditions[:i], d.Conditions[i+1:]...)
			} else {
				d.Conditions[i].Rows = append([]catalog.Conditional(nil), rows...)
			}
			return
		}
	}
	if len(rows) > 0 {
		d.Conditions = append(d.Conditions, FieldConditions{Target: target, Field: field, Rows: append([]catalog.Conditional(nil), rows...)})
	}
}

// pruneConditions drops conditions whose target widget was deleted. A
// surviving condition that reads a deleted widget is kept: the inspector shows
// it invalid, and the generated resolver reads nothing for a widget that is
// no longer there.
func (d *Document) pruneConditions(deleted map[string]bool) {
	if len(d.Conditions) == 0 {
		return
	}
	kept := d.Conditions[:0]
	for _, fc := range d.Conditions {
		if !deleted[fc.Target] {
			kept = append(kept, fc)
		}
	}
	d.Conditions = kept
}

// renameConditions follows a widget rename: the target, every condition
// ref reading the renamed widget's output ("old.value" → "new.value"),
// and driven chart filter leaves naming it.
func (d *Document) renameConditions(oldID, newID string) {
	for i := range d.Conditions {
		fc := &d.Conditions[i]
		if fc.Target == oldID {
			fc.Target = newID
		}
		for j := range fc.Rows {
			fc.Rows[j].When = renameConditionRefs(fc.Rows[j].When, oldID, newID)
		}
	}
	for i := range d.Datasets {
		if s := d.Datasets[i].Series; s != nil && s.Filter != "" {
			s.Filter = RewriteSeriesWidgetRefs(s.Filter, oldID, newID)
		}
	}
}

// renameConditionRefs rewrites refs of the form "<oldID>.<output>" in a
// canonical predicate; text that does not decode is returned unchanged.
func renameConditionRefs(when, oldID, newID string) string {
	n, err := predicate.Decode(when)
	if err != nil {
		return when
	}
	changed := false
	var walk func(n *predicate.Node)
	walk = func(n *predicate.Node) {
		if rest, ok := strings.CutPrefix(n.Ref, oldID+"."); ok {
			n.Ref = newID + "." + rest
			changed = true
		}
		for i := range n.Args {
			walk(&n.Args[i])
		}
		if n.Arg != nil {
			walk(n.Arg)
		}
	}
	walk(&n)
	if !changed {
		return when
	}
	return n.Canonical()
}

// cloneConditions deep-copies the condition list.
func cloneConditions(in []FieldConditions) []FieldConditions {
	if len(in) == 0 {
		return nil
	}
	out := make([]FieldConditions, len(in))
	for i, fc := range in {
		out[i] = fc
		out[i].Rows = append([]catalog.Conditional(nil), fc.Rows...)
	}
	return out
}
