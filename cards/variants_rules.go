package cards

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// This file is the Variants tab's Rules table: the designer surface for a
// variant's ChildRules (conditional formatting). One row per rule, evaluated
// top-down with first match winning — row order IS semantics, hence the
// up/down movers. Rows are inputs.PropertyRows served to declared grids: the
// Rules grid (untagged rules) and the Child styles grid (locked palette
// entries). A parent is a summary note; its children carry the value editors,
// and the move/delete cluster is the grid's declared actions.
//
// Editing rule: like Style rows, only project-owned variants are editable
// (canEditVariant); built-ins and other owners' files render read-only with
// palette tags shown as notes. Structural mutations (add/delete/move, an
// operator pick) reload the source while value edits deliberately do not, so
// a text editor never loses its caret mid-edit (the Fields-grid rule from
// variants_editcells.go).

// RulesSource is the row source for the Rules grid: one parent row per
// untagged ChildRule on the selected variant (condition summary +
// move/delete), each expanding to property→value children (Operator, Value,
// states, Column, Fill, Border, Opacity).
func (v *Variants) RulesSource() inputs.PropertySource { return v.rulesSrc }

// condRuleOps is the operator vocabulary the When editor offers, in display
// order: the full shared set (inputs.FilterOpsFor needs a column kind the
// variant editor has no instance for, so rules offer everything and unknown
// or mismatched operators degrade at conversion, reported, never fatal).
var condRuleOps = []inputs.FilterOp{
	inputs.FilterEquals,
	inputs.FilterNotEquals,
	inputs.FilterContains,
	inputs.FilterStartsWith,
	inputs.FilterGreaterThan,
	inputs.FilterLessThan,
	inputs.FilterIsOneOf,
	inputs.FilterIsNotOneOf,
}

// condOpIndex resolves a rule's op word to its condRuleOps index, defaulting
// to Equals when the word is unknown (a newer file's operator on an older
// designer degrades to a visible, editable row rather than a blank).
func condOpIndex(op string) int {
	if parsed, ok := inputs.ParseFilterOp(op); ok {
		for i, o := range condRuleOps {
			if o == parsed {
				return i
			}
		}
	}
	return 0
}

// ruleWhenSummary renders a rule's condition for the When column and the
// Record: states first, then the predicate (`selected: count < 30`), a tag
// chip for palette entries, and an honest never-matches note for empty
// rules (dropped at compile, shown so the author sees why nothing paints).
func ruleWhenSummary(r catalog.CondRule) string {
	if r.Tag != "" {
		return "tag: " + r.Tag
	}
	subject := r.Ref
	if subject == "" {
		subject = "value"
	}
	var pred string
	op, ok := inputs.ParseFilterOp(r.Op)
	if !ok {
		pred = subject + " ? " + r.Op
	} else if op.IsSet() {
		pred = fmt.Sprintf("%s is one of {%s}", subject, strings.Join(r.Values, ", "))
		if op == inputs.FilterIsNotOneOf {
			pred = fmt.Sprintf("%s is not one of {%s}", subject, strings.Join(r.Values, ", "))
		}
		if len(r.Values) == 0 {
			pred = subject + " (never matches — empty)"
		}
	} else if strings.TrimSpace(r.Value) == "" {
		pred = subject + " (never matches — empty)"
	} else {
		sym := map[inputs.FilterOp]string{
			inputs.FilterEquals: "is", inputs.FilterNotEquals: "is not",
			inputs.FilterContains: "contains", inputs.FilterStartsWith: "starts with",
			inputs.FilterGreaterThan: ">", inputs.FilterLessThan: "<",
		}[op]
		pred = fmt.Sprintf("%s %s %s", subject, sym, r.Value)
	}
	if len(r.States) > 0 {
		return strings.Join(r.States, ", ") + ": " + pred
	}
	return pred
}

// hasRuleState reports whether the rule requires the child state word.
func hasRuleState(r catalog.CondRule, word string) bool {
	for _, w := range r.States {
		if w == word {
			return true
		}
	}
	return false
}

// condOpOptions is the Operator row's choices: each op word, labelled for
// people.
func condOpOptions() []catalog.FieldOption {
	out := make([]catalog.FieldOption, len(condRuleOps))
	for k, o := range condRuleOps {
		out[k] = catalog.FieldOption{Value: o.String(), Label: inputs.FilterOpLabel(o)}
	}
	return out
}

// condOpLabel names one operator word for locked readings.
func condOpLabel(word string) string {
	if op, ok := inputs.ParseFilterOp(word); ok {
		return inputs.FilterOpLabel(op)
	}
	return word
}

// ruleOperandText renders a rule's operand for the Value child: the scalar,
// a comma-joined set, or an em dash when empty.
func ruleOperandText(r catalog.CondRule) string {
	if parsed, ok := inputs.ParseFilterOp(r.Op); ok && parsed.IsSet() {
		if len(r.Values) == 0 {
			return "—"
		}
		return strings.Join(r.Values, ", ")
	}
	if strings.TrimSpace(r.Value) == "" {
		return "—"
	}
	return r.Value
}

// ruleStateText renders one state requirement for a locked reading.
func ruleStateText(r catalog.CondRule, word string) string {
	if hasRuleState(r, word) {
		return "yes"
	}
	return "—"
}

// condOpacityText renders the wash factor: blank (as-is) when zero.
func condOpacityText(o float64) string {
	if o == 0 {
		return "—"
	}
	return strconv.FormatFloat(o, 'g', -1, 64)
}

// mutCondRule applies mut to the ChildRules entry at i of the current
// variant (bounds-checked no-op otherwise), through the standard
// edit→re-register→OnChange path so persistence follows.
func (v *Variants) mutCondRule(i int, mut func(*catalog.CondRule)) {
	v.editVariant(func(vr *catalog.Variant) {
		if i < 0 || i >= len(vr.ChildRules) {
			return
		}
		mut(&vr.ChildRules[i])
	})
}

// toggleRuleState adds or removes a child-state requirement on rule i.
func (v *Variants) toggleRuleState(i int, word string, on bool) {
	v.mutCondRule(i, func(r *catalog.CondRule) {
		kept := r.States[:0]
		for _, w := range r.States {
			if w != word {
				kept = append(kept, w)
			}
		}
		if on {
			kept = append(kept, word)
		}
		r.States = kept
	})
}

// rulesRows enumerates the current variant's untagged ChildRules as
// Rules-table parent rows: one expandable condition each (summary +
// move/delete). Tagged palette entries live in the Child styles list
// below, not here.
func (v *Variants) rulesRows() []inputs.PropertyRow {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok {
		return nil
	}
	editable := canEditVariant(vr)
	var rows []inputs.PropertyRow
	for i, r := range vr.ChildRules {
		if r.Tag != "" {
			continue
		}
		rows = append(rows, v.ruleParentRow(i, ruleWhenSummary(r), editable))
	}
	return rows
}

// ChildStylesSource is the row source for the Child styles grid below the
// Rules grid: the variant's tagged palette entries (named reusable looks
// hosts read by tag), always locked display — palette is authored in the
// owning file, inspected here.
func (v *Variants) ChildStylesSource() inputs.PropertySource { return v.childStylesSrc }

// childStyleRows enumerates the current variant's tagged ChildRules as
// Child-styles parents. Same builders, locked display: the palette is
// authored in the owning file (see the variant's file-variant block), and
// this list is its browser.
func (v *Variants) childStyleRows() []inputs.PropertyRow {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok {
		return nil
	}
	var rows []inputs.PropertyRow
	for i, r := range vr.ChildRules {
		if r.Tag == "" {
			continue
		}
		row := v.ruleParentRow(i, ruleWhenSummary(r), false)
		row.ToggleLocked, row.ReadOnly = true, true
		rows = append(rows, row)
	}
	return rows
}

// ruleParentRow builds one condition parent: a note with the summary, and
// the move/delete actions when actions is true. Children (ruleKids) carry
// the editors or locked readings.
func (v *Variants) ruleParentRow(i int, summary string, actions bool) inputs.PropertyRow {
	var acts []string
	if actions {
		acts = []string{gridActionUp, gridActionDown, gridActionDelete}
	}
	return inputs.PropertyRow{
		Key:     data.Key(fmt.Sprintf("cr:%d", i)),
		Kind:    inputs.PropertyNote,
		Label:   summary,
		HasKids: true,
		Actions: acts,
	}
}

// ruleKey parses a Rules grid row key: "cr:<i>" for a rule parent and
// "cr:<i>.<slot>" for a child.
func ruleKey(key data.Key) (i int, slot string, ok bool) {
	rest, found := strings.CutPrefix(string(key), "cr:")
	if !found {
		return 0, "", false
	}
	head, tail, _ := strings.Cut(rest, ".")
	i, err := strconv.Atoi(head)
	if err != nil {
		return 0, "", false
	}
	return i, tail, true
}

// ruleAt resolves the ChildRules index behind a "cr:<i>" parent key.
func (v *Variants) ruleAt(parent data.Key) (catalog.CondRule, int, bool) {
	var i int
	if _, err := fmt.Sscanf(string(parent), "cr:%d", &i); err != nil {
		return catalog.CondRule{}, 0, false
	}
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok || i < 0 || i >= len(vr.ChildRules) {
		return catalog.CondRule{}, 0, false
	}
	return vr.ChildRules[i], i, true
}

// ruleKids expands one condition parent into its property→value children:
// Operator, Value, Selected, Hovered, Disabled, Column, Fill, Border,
// Opacity. Editable children carry editors; locked ones (palette tags,
// foreign-owned variants) carry readings. New slots land here as new
// children — never as new columns.
func (v *Variants) ruleKids(parent data.Key) []inputs.PropertyRow {
	r, i, ok := v.ruleAt(parent)
	if !ok {
		return nil
	}
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	editable := canEditVariant(vr) && r.Tag == ""
	key := func(slot string) data.Key { return data.Key(fmt.Sprintf("cr:%d.%s", i, slot)) }
	if !editable {
		return []inputs.PropertyRow{
			{Key: key("op"), Kind: inputs.PropertyNote, Label: "Operator", Note: condOpLabel(r.Op)},
			{Key: key("val"), Kind: inputs.PropertyNote, Label: "Value", Note: ruleOperandText(r)},
			{Key: key("sel"), Kind: inputs.PropertyNote, Label: "Selected", Note: ruleStateText(r, "selected")},
			{Key: key("hot"), Kind: inputs.PropertyNote, Label: "Hovered", Note: ruleStateText(r, "hovered")},
			{Key: key("dis"), Kind: inputs.PropertyNote, Label: "Disabled", Note: ruleStateText(r, "disabled")},
			{Key: key("col"), Kind: inputs.PropertyNote, Label: "Column", Note: strconv.Itoa(r.Column)},
			{Key: key("fill"), Kind: inputs.PropertyNote, Label: "Fill", Note: r.Fill.String()},
			{Key: key("border"), Kind: inputs.PropertyNote, Label: "Border", Note: r.Border.String()},
			{Key: key("opacity"), Kind: inputs.PropertyNote, Label: "Opacity", Note: condOpacityText(r.Opacity)},
		}
	}
	return []inputs.PropertyRow{
		{Key: key("op"), Label: "Operator", Field: catalog.FieldSpec{Name: "Operator", Label: "Operator", Type: catalog.FieldEnum, Options: condOpOptions(), Default: condRuleOps[0].String()}, Value: condRuleOps[condOpIndex(r.Op)].String()},
		{Key: key("val"), Label: "Value", Field: catalog.FieldSpec{Name: "Value", Label: "Value", Type: catalog.FieldString, Default: ""}, Value: ruleOperandText(r)},
		{Key: key("sel"), Label: "Selected", Field: catalog.FieldSpec{Name: "Selected", Label: "Selected", Type: catalog.FieldBool, Default: false}, Value: hasRuleState(r, "selected")},
		{Key: key("hot"), Label: "Hovered", Field: catalog.FieldSpec{Name: "Hovered", Label: "Hovered", Type: catalog.FieldBool, Default: false}, Value: hasRuleState(r, "hovered")},
		{Key: key("dis"), Label: "Disabled", Field: catalog.FieldSpec{Name: "Disabled", Label: "Disabled", Type: catalog.FieldBool, Default: false}, Value: hasRuleState(r, "disabled")},
		{Key: key("col"), Label: "Column", Field: catalog.FieldSpec{Name: "Column", Label: "Column", Type: catalog.FieldInt, Default: 0}, Value: r.Column},
		{Key: key("fill"), Label: "Fill", Field: catalog.FieldSpec{Name: "Fill", Label: "Fill", Type: catalog.FieldColor, Default: theme.ColorValue{}}, Value: r.Fill},
		{Key: key("border"), Label: "Border", Field: catalog.FieldSpec{Name: "Border", Label: "Border", Type: catalog.FieldColor, Default: theme.ColorValue{}}, Value: r.Border},
		{Key: key("opacity"), Label: "Opacity", Field: catalog.FieldSpec{Name: "Opacity", Label: "Opacity", Type: catalog.FieldFloat, Default: 0.0}, Value: r.Opacity},
	}
}

// OnRulesGridEdited commits a Rules grid value edit (the RulesGrid wires it
// in Build()). An operator pick reloads the source (the parent summary names
// the operator); every other value edit writes through without a reload.
func (v *Variants) OnRulesGridEdited(ev inputs.PropertyEdited) {
	i, slot, ok := ruleKey(ev.Key)
	if !ok || slot == "" {
		return
	}
	switch slot {
	case "op":
		s, ok := ev.Value.(string)
		if !ok {
			return
		}
		v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Op = s })
		v.rulesSrc.Reload()
	case "val":
		s, ok := ev.Value.(string)
		if !ok {
			return
		}
		v.mutCondRule(i, func(rr *catalog.CondRule) {
			if parsed, ok := inputs.ParseFilterOp(rr.Op); ok && parsed.IsSet() {
				var vals []string
				for _, part := range strings.Split(s, ",") {
					if part = strings.TrimSpace(part); part != "" {
						vals = append(vals, part)
					}
				}
				rr.Values = vals
				rr.Value = ""
			} else {
				rr.Value = s
				rr.Values = nil
			}
		})
	case "sel":
		if on, ok := ev.Value.(bool); ok {
			v.toggleRuleState(i, "selected", on)
		}
	case "hot":
		if on, ok := ev.Value.(bool); ok {
			v.toggleRuleState(i, "hovered", on)
		}
	case "dis":
		if on, ok := ev.Value.(bool); ok {
			v.toggleRuleState(i, "disabled", on)
		}
	case "col":
		if n, ok := ev.Value.(int); ok && n >= 0 {
			v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Column = n })
		}
	case "fill":
		if cv, ok := ev.Value.(theme.ColorValue); ok {
			v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Fill = cv })
		}
	case "border":
		if cv, ok := ev.Value.(theme.ColorValue); ok {
			v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Border = cv })
		}
	case "opacity":
		if f, ok := ev.Value.(float64); ok && f >= 0 {
			v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Opacity = f })
		}
	}
}

// OnRulesGridAction routes a Rules grid row action (the RulesGrid wires it in
// Build()): move up, move down or delete on a rule parent.
func (v *Variants) OnRulesGridAction(ev inputs.PropertyActionEvent) {
	i, slot, ok := ruleKey(ev.Key)
	if !ok || slot != "" {
		return
	}
	switch ev.Action {
	case gridActionUp:
		v.moveCondRule(i, -1)
	case gridActionDown:
		v.moveCondRule(i, 1)
	case gridActionDelete:
		v.deleteCondRuleAt(i)
	}
}

// addCondRule appends a default numeric-threshold rule and reloads: a
// structural mutation (buttons, no focus to steal), unlike value edits.
func (v *Variants) addCondRule() {
	v.editVariant(func(vr *catalog.Variant) {
		vr.ChildRules = append(vr.ChildRules, catalog.CondRule{Column: 1, Op: "greater_than", Value: "0"})
	})
	v.rulesSrc.Reload()
	v.childStylesSrc.Reload()
	v.refreshRulesChrome()
}

// deleteCondRuleAt removes rule i and reloads both lists (indices shift for
// both).
func (v *Variants) deleteCondRuleAt(i int) {
	v.editVariant(func(vr *catalog.Variant) {
		if i < 0 || i >= len(vr.ChildRules) {
			return
		}
		vr.ChildRules = append(vr.ChildRules[:i], vr.ChildRules[i+1:]...)
	})
	v.rulesSrc.Reload()
	v.childStylesSrc.Reload()
	v.refreshRulesChrome()
}

// moveCondRule shifts rule i by delta (±1) and reloads. Out-of-range moves
// are no-ops (edge buttons stay honest without disabled states to manage).
func (v *Variants) moveCondRule(i, delta int) {
	v.editVariant(func(vr *catalog.Variant) {
		j := i + delta
		if i < 0 || i >= len(vr.ChildRules) || j < 0 || j >= len(vr.ChildRules) {
			return
		}
		vr.ChildRules[i], vr.ChildRules[j] = vr.ChildRules[j], vr.ChildRules[i]
	})
	v.rulesSrc.Reload()
	v.childStylesSrc.Reload()
	v.refreshRulesChrome()
}

// refreshRulesChrome syncs the Rules section chrome: the add button hides
// when the current variant isn't rules-editable (no dead control), the
// Rules empty label shows only when no untagged rules exist, and the Child
// styles empty label only when no palette entries exist.
func (v *Variants) refreshRulesChrome() {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	// New conditional formatting is a field's own conditions (the ⊕ on a
	// per-row field, variants_conditions.go). This table remains only for a
	// variant that still carries legacy untagged ChildRules, so they stay
	// visible and editable; no new rule is added here.
	if v.ruleAddBtn != nil {
		v.ruleAddBtn.Base().SetVisible(false)
	}
	rules, tags := 0, 0
	if ok {
		for _, r := range vr.ChildRules {
			if r.Tag == "" {
				rules++
			} else {
				tags++
			}
		}
	}
	legacy := rules > 0
	if v.rulesEmpty != nil {
		v.rulesEmpty.Base().SetVisible(false)
	}
	for _, id := range []string{"vm-rules-hdr-row", "RulesGrid"} {
		if w := core.FindByID(v, id); w != nil {
			w.Base().SetVisible(legacy)
		}
	}
	if v.childStylesEmpty != nil {
		v.childStylesEmpty.Base().SetVisible(tags == 0)
	}
}
