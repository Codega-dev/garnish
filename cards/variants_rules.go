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
// up/down movers. It mirrors the Fields/Style tables' row-source + inline
// editor shape (data.Row with explicit Cells, mutations through editVariant,
// OnChange for persistence), but every cell is rule-specific: a predicate
// editor, state toggles, token colour editors, and a move/delete cluster.
//
// Editing rule: like Style rows, only project-owned variants are editable
// (canEditVariant); built-ins and other owners' files render read-only with
// palette tags shown as chips. Structural mutations (add/delete/move) reload
// the source — buttons, no focus to steal — while value edits deliberately
// do not, so a TextInput never loses the cursor mid-edit (the Fields-table
// rule from variants_editcells.go).

// RulesSource is the row source for the Rules table: one parent row per
// ChildRule on the selected variant (condition summary + move/delete),
// each expanding to property→value children (Operator, Value, states,
// Column, Fill, Border, Opacity). Children carry the editors; the parent
// stays a readable sentence.
func (v *Variants) RulesSource() inputs.DataSource { return v.rulesSrc }

// RulesSourceColumns is the Tree column layout the source advertises via
// Columns(): Rule (condition or property name), Value (editor or reading),
// and the action cluster. Keep the body a plain composite literal so the
// AST scan can extract Title/Field/CellType without running the code.
func (v *Variants) RulesSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Rule", Field: "Rule", ValueKind: "string", Sizing: inputs.ColumnContent, MinWidth: 200},
		{Title: "Value", Field: "Value", ValueKind: "string", Width: 150},
		{Title: "", Field: "Actions", ValueKind: "string", Width: 108},
	}
}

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

// condOpLabels renders the shared operator vocabulary for the Operator
// child editor.
func condOpLabels() []string {
	labels := make([]string, len(condRuleOps))
	for k, o := range condRuleOps {
		labels[k] = inputs.FilterOpLabel(o)
	}
	return labels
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
func (v *Variants) rulesRows() []data.Row {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok {
		return nil
	}
	editable := canEditVariant(vr)
	var rows []data.Row
	for i, r := range vr.ChildRules {
		if r.Tag != "" {
			continue
		}
		rows = append(rows, v.ruleParentRow(i, ruleWhenSummary(r), editable))
	}
	return rows
}

// ChildStylesSource is the row source for the Child styles list below the
// Rules table: the variant's tagged palette entries (named reusable looks
// hosts read by tag), always locked display — palette is authored in the
// owning file, inspected here.
func (v *Variants) ChildStylesSource() inputs.DataSource { return v.childStylesSrc }

// ChildStylesSourceColumns mirrors the Rules columns minus editing: the
// action column stays (empty) so both lists align. Plain literal for the
// AST scan.
func (v *Variants) ChildStylesSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Rule", Field: "Rule", ValueKind: "string", Sizing: inputs.ColumnContent, MinWidth: 200},
		{Title: "Value", Field: "Value", ValueKind: "string", Width: 150},
		{Title: "", Field: "Actions", ValueKind: "string", Width: 108},
	}
}

// childStyleRows enumerates the current variant's tagged ChildRules as
// Child-styles parents. Same builders, locked display: the palette is
// authored in the owning file (see the variant's file-variant block), and
// this list is its browser.
func (v *Variants) childStyleRows() []data.Row {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok {
		return nil
	}
	var rows []data.Row
	for i, r := range vr.ChildRules {
		if r.Tag == "" {
			continue
		}
		rows = append(rows, v.ruleParentRow(i, ruleWhenSummary(r), false))
	}
	return rows
}

// ruleParentRow builds one condition parent: summary label, value spacer,
// and the move/delete cluster when actions is true. Children (ruleKids)
// carry the editors or locked readings.
func (v *Variants) ruleParentRow(i int, summary string, actions bool) data.Row {
	var act core.Widget
	if actions {
		act = v.ruleActionCell(fmt.Sprintf("vr-rule-%d-actions", i), i)
	} else {
		act = valueLabel(fmt.Sprintf("vr-rule-%d-actions", i), "")
	}
	return data.Row{
		Key:     data.Key(fmt.Sprintf("cr:%d", i)),
		Label:   summary,
		HasKids: true,
		Cells: []core.Widget{
			nameLabel(fmt.Sprintf("vr-rule-%d-when", i), summary),
			valueLabel(fmt.Sprintf("vr-rule-%d-val", i), ""),
			act,
		},
		Record: map[string]any{"Rule": summary, "Value": ""},
	}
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
func (v *Variants) ruleKids(parent data.Key) []data.Row {
	r, i, ok := v.ruleAt(parent)
	if !ok {
		return nil
	}
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	editable := canEditVariant(vr) && r.Tag == ""
	mkrow := func(prop, key string, val string, ed core.Widget) data.Row {
		return data.Row{
			Key:    data.Key(fmt.Sprintf("cr:%d.%s", i, key)),
			Label:  prop,
			Cells:  []core.Widget{nameLabel(fmt.Sprintf("vr-rule-%d-%s-name", i, key), prop), ed, valueLabel(fmt.Sprintf("vr-rule-%d-%s-act", i, key), "")},
			Record: map[string]any{"Rule": prop, "Value": val},
		}
	}
	lbl := func(prop, key, text string) data.Row {
		return mkrow(prop, key, text, valueLabel(fmt.Sprintf("vr-rule-%d-%s", i, key), text))
	}
	if !editable {
		return []data.Row{
			lbl("Operator", "op", condOpLabel(r.Op)),
			lbl("Value", "val", ruleOperandText(r)),
			lbl("Selected", "sel", ruleStateText(r, "selected")),
			lbl("Hovered", "hot", ruleStateText(r, "hovered")),
			lbl("Disabled", "dis", ruleStateText(r, "disabled")),
			lbl("Column", "col", strconv.Itoa(r.Column)),
			lbl("Fill", "fill", r.Fill.String()),
			lbl("Border", "border", r.Border.String()),
			lbl("Opacity", "opacity", condOpacityText(r.Opacity)),
		}
	}
	op := inputs.NewComboBox(fmt.Sprintf("vr-rule-%d-op", i), condOpLabels())
	op.Trigger().SetVariant(theme.TextInputBare)
	op.SetFixedSize(130, 0)
	op.SetSelected(condOpIndex(r.Op), true)
	op.SubscribeChanged(func(e inputs.ComboChangeEvent) {
		if e.Index < 0 || e.Index >= len(condRuleOps) {
			return
		}
		v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Op = condRuleOps[e.Index].String() })
		// The parent's summary names the operator: reload so it stays
		// true. A closed combo holds no focus to steal.
		v.rulesSrc.Reload()
	})
	val := inputs.NewTextInput(fmt.Sprintf("vr-rule-%d-val", i))
	val.SetSize(theme.TextInputSizeSmall)
	val.SetVariant(theme.TextInputBare)
	val.SetText(ruleOperandText(r))
	val.SetStretch(1, 0)
	val.SubscribeChanged(func(text string) {
		v.mutCondRule(i, func(rr *catalog.CondRule) {
			if parsed, ok := inputs.ParseFilterOp(rr.Op); ok && parsed.IsSet() {
				var vals []string
				for _, s := range strings.Split(text, ",") {
					if s = strings.TrimSpace(s); s != "" {
						vals = append(vals, s)
					}
				}
				rr.Values = vals
				rr.Value = ""
			} else {
				rr.Value = text
				rr.Values = nil
			}
		})
	})
	return []data.Row{
		mkrow("Operator", "op", condOpLabel(r.Op), op),
		mkrow("Value", "val", ruleOperandText(r), val),
		mkrow("Selected", "sel", ruleStateText(r, "selected"), checkboxCell(fmt.Sprintf("vr-rule-%d-sel", i), hasRuleState(r, "selected"), true, 40, func(on bool) { v.toggleRuleState(i, "selected", on) })),
		mkrow("Hovered", "hot", ruleStateText(r, "hovered"), checkboxCell(fmt.Sprintf("vr-rule-%d-hot", i), hasRuleState(r, "hovered"), true, 40, func(on bool) { v.toggleRuleState(i, "hovered", on) })),
		mkrow("Disabled", "dis", ruleStateText(r, "disabled"), checkboxCell(fmt.Sprintf("vr-rule-%d-dis", i), hasRuleState(r, "disabled"), true, 40, func(on bool) { v.toggleRuleState(i, "disabled", on) })),
		mkrow("Column", "col", strconv.Itoa(r.Column), v.numberEditor(fmt.Sprintf("vr-rule-%d-col", i), r.Column, func(text string) {
			if n, err := strconv.Atoi(text); err == nil && n >= 0 {
				v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Column = n })
			}
		})),
		mkrow("Fill", "fill", r.Fill.String(), v.ruleColorCell(fmt.Sprintf("vr-rule-%d-fill", i), i, r.Fill, func(rr *catalog.CondRule, cv theme.ColorValue) { rr.Fill = cv })),
		mkrow("Border", "border", r.Border.String(), v.ruleColorCell(fmt.Sprintf("vr-rule-%d-border", i), i, r.Border, func(rr *catalog.CondRule, cv theme.ColorValue) { rr.Border = cv })),
		mkrow("Opacity", "opacity", condOpacityText(r.Opacity), v.numberEditor(fmt.Sprintf("vr-rule-%d-opacity", i), condOpacityText(r.Opacity), func(text string) {
			if n, err := strconv.ParseFloat(text, 64); err == nil && n >= 0 {
				v.mutCondRule(i, func(rr *catalog.CondRule) { rr.Opacity = n })
			}
		})),
	}
}

// ruleColorCell edits one token colour slot of a rule (flush ColorField, the
// Tree grid is the chrome), committing through the standard edit path.
func (v *Variants) ruleColorCell(id string, i int, cur theme.ColorValue, set func(*catalog.CondRule, theme.ColorValue)) core.Widget {
	cf := inputs.NewColorField(id)
	cf.SetVariant(theme.TextInputBare)
	cf.SetSize(theme.TextInputSizeSmall)
	cf.SetColorValue(cur)
	cf.SetFixedSize(valueColW, 0)
	cf.SubscribeColorValueChanged(func(nv theme.ColorValue) {
		v.mutCondRule(i, func(rr *catalog.CondRule) { set(rr, nv) })
	})
	return cf
}

// ruleActionCell clusters a rule's move/delete IconButtons: order IS
// semantics (first match wins), so movers are first-class, not a dialog.
// The cluster is the shared cards template (one declaration, stamped per
// rule) — this stays a thin per-rule binding over it.
func (v *Variants) ruleActionCell(id string, i int) core.Widget {
	// The Tree cell slot carries the cluster's container (the card
	// stamps it): variants_test pins the cell as *inputs.Container.
	return NewRuleActionCell(id, []RuleActionSpec{
		{Suffix: "up", Icon: theme.IconArrowUp, Tooltip: "Move up", OnClick: func() { v.moveCondRule(i, -1) }},
		{Suffix: "down", Icon: theme.IconArrowDown, Tooltip: "Move down", OnClick: func() { v.moveCondRule(i, 1) }},
		{Suffix: "del", Icon: theme.IconDelete, Tooltip: "Delete", OnClick: func() { v.deleteCondRuleAt(i) }},
	}).Container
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
	for _, id := range []string{"vm-rules-hdr-row", "Tree3"} {
		if w := core.FindByID(v, id); w != nil {
			w.Base().SetVisible(legacy)
		}
	}
	if v.childStylesEmpty != nil {
		v.childStylesEmpty.Base().SetVisible(tags == 0)
	}
}
