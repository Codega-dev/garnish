package cards

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// This file is the Variants tab's Descendants table: the designer surface
// for a variant's Descendants list (variant descendant styling). One parent
// row per rule — `role → ChildBase (n overrides)` — expanding to Role,
// Child, and per-override children. It mirrors the Rules table's row-source
// + inline editor shape (data.Row with explicit Cells, mutations through
// editVariant, OnChange for persistence), but every cell is
// descendant-specific: a role picker over the base's ChildRoles, a child
// base picker, per-override field pickers over the child's non-data
// fields, and value editors reused from the Fields table.
//
// Editing rule: like Rules rows, only project-owned variants are editable
// (canEditVariant); built-ins render locked readings. Structural mutations
// (add/delete/move) reload the source — buttons and closed combos hold no
// focus to steal — while value edits deliberately do not, so a TextInput
// never loses the cursor mid-edit. Parent summaries name no values, so a
// value edit never stale-dates them either.

// DescendantsSource is the row source for the Descendants table.
func (v *Variants) DescendantsSource() inputs.DataSource { return v.descSrc }

// DescendantsSourceColumns is the Tree column layout. Keep the body a plain
// composite literal so the AST scan can extract Title/Field without running
// the code. Same three columns as Rules, so the lists align.
func (v *Variants) DescendantsSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Descendant", Field: "Descendant", ValueKind: "string", Sizing: inputs.ColumnContent, MinWidth: 200},
		{Title: "Value", Field: "Value", ValueKind: "string", Width: 150},
		{Title: "", Field: "Actions", ValueKind: "string", Width: 132},
	}
}

// descRuleSummary renders one rule for its parent row: the role, the child
// base, and the override count. A rule with no overrides styles nothing —
// the UI never creates one (add seeds, delete keeps the last), so the note
// only ever fires for hand-authored lists.
func descRuleSummary(d catalog.DescendantRule) string {
	if len(d.Overrides) == 0 {
		return d.Role + " → " + d.Base + " (no overrides — styles nothing)"
	}
	return fmt.Sprintf("%s → %s (%d override%s)", d.Role, d.Base, len(d.Overrides), plural(len(d.Overrides)))
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// mutDescendant applies mut to the Descendants entry at i of the current
// variant (bounds-checked no-op otherwise), through the standard
// edit→re-register→OnChange path so persistence follows.
func (v *Variants) mutDescendant(i int, mut func(*catalog.DescendantRule)) {
	v.editVariant(func(vr *catalog.Variant) {
		if i < 0 || i >= len(vr.Descendants) {
			return
		}
		mut(&vr.Descendants[i])
	})
}

// descBaseRoles returns the base's ChildRoles names for the role picker,
// in declared order.
func descBaseRoles(base string) []string {
	bw, ok := catalog.Get(base)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(bw.ChildRoles))
	for _, r := range bw.ChildRoles {
		out = append(out, r.Name)
	}
	return out
}

// descChildBaseOptions returns the child-base picker options for base:
// its virtual child kinds first (the cells a Tree variant styles),
// then every registered base, sorted and deduplicated.
func descChildBaseOptions(base string) []string {
	var out []string
	if bw, ok := catalog.Get(base); ok {
		for _, k := range bw.ChildKinds {
			out = append(out, k.Name)
		}
	}
	for _, w := range catalog.All() {
		out = append(out, w.Name)
	}
	sort.Strings(out)
	dedup := out[:0]
	for i, n := range out {
		if i == 0 || n != out[i-1] {
			dedup = append(dedup, n)
		}
	}
	return dedup
}

// descStyleFields returns the child base's pinnable fields (Features +
// Style — never data, which registration refuses) in declared order.
// Virtual child kinds (TreeCell) resolve through the owning parent's
// kind specs.
func descStyleFields(childBase string) []catalog.FieldSpec {
	if _, specs, ok := catalog.VirtualChildSpecs(childBase); ok {
		return specs
	}
	bw, ok := catalog.Get(childBase)
	if !ok {
		return nil
	}
	var out []catalog.FieldSpec
	for _, f := range bw.Features {
		out = append(out, f)
	}
	for _, f := range bw.Style {
		out = append(out, f)
	}
	return out
}

// descFieldSpec resolves one child field for editors and commits.
func descFieldSpec(childBase, field string) (catalog.FieldSpec, bool) {
	for _, f := range descStyleFields(childBase) {
		if f.Name == field {
			return f, true
		}
	}
	return catalog.FieldSpec{}, false
}

// descRows enumerates the current variant's Descendants as table parents:
// one expandable rule each (summary + move/delete/add-override).
func (v *Variants) descRows() []data.Row {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok {
		return nil
	}
	editable := canEditVariant(vr)
	var rows []data.Row
	for i, d := range vr.Descendants {
		rows = append(rows, v.descParentRow(i, descRuleSummary(d), editable))
	}
	return rows
}

// descParentRow builds one rule parent: summary label, value spacer, and
// the move/delete/add-override cluster when editable.
func (v *Variants) descParentRow(i int, summary string, editable bool) data.Row {
	var act core.Widget
	if editable {
		act = v.descActionCell(fmt.Sprintf("vr-desc-%d-actions", i), i)
	} else {
		act = valueLabel(fmt.Sprintf("vr-desc-%d-actions", i), "")
	}
	return data.Row{
		Key:     data.Key(fmt.Sprintf("dr:%d", i)),
		Label:   summary,
		HasKids: true,
		Cells: []core.Widget{
			nameLabel(fmt.Sprintf("vr-desc-%d-rule", i), summary),
			valueLabel(fmt.Sprintf("vr-desc-%d-val", i), ""),
			act,
		},
		Record: map[string]any{"Descendant": summary, "Value": ""},
	}
}

// descAt resolves the Descendants index behind a "dr:<i>" parent key.
func (v *Variants) descAt(parent data.Key) (catalog.DescendantRule, int, bool) {
	var i int
	if _, err := fmt.Sscanf(string(parent), "dr:%d", &i); err != nil {
		return catalog.DescendantRule{}, 0, false
	}
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok || i < 0 || i >= len(vr.Descendants) {
		return catalog.DescendantRule{}, 0, false
	}
	return vr.Descendants[i], i, true
}

// descKids expands one rule parent into Role, Child, and per-override
// children. Editable children carry editors; locked ones carry readings.
// Structural picks (role/child/field) reload the source — closed combos
// hold no focus — while value edits never do.
func (v *Variants) descKids(parent data.Key) []data.Row {
	d, i, ok := v.descAt(parent)
	if !ok {
		return nil
	}
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	editable := canEditVariant(vr)
	mkrow := func(prop, key string, val string, ed core.Widget) data.Row {
		return data.Row{
			Key:    data.Key(fmt.Sprintf("dr:%d.%s", i, key)),
			Label:  prop,
			Cells:  []core.Widget{nameLabel(fmt.Sprintf("vr-desc-%d-%s-name", i, key), prop), ed, valueLabel(fmt.Sprintf("vr-desc-%d-%s-act", i, key), "")},
			Record: map[string]any{"Descendant": prop, "Value": val},
		}
	}
	lbl := func(prop, key, text string) data.Row {
		return mkrow(prop, key, text, valueLabel(fmt.Sprintf("vr-desc-%d-%s", i, key), text))
	}
	if !editable {
		rows := []data.Row{
			lbl("Role", "role", d.Role),
			lbl("Child", "child", d.Base),
		}
		for j, ov := range d.Overrides {
			rows = append(rows, lbl(ov.Field, fmt.Sprintf("ov%d", j), fmt.Sprintf("%v", ov.Value)))
		}
		return rows
	}
	rows := []data.Row{
		mkrow("Role", "role", d.Role, v.descRoleCell(i, d)),
		mkrow("Child", "child", d.Base, v.descChildCell(i, d)),
	}
	for j, ov := range d.Overrides {
		rows = append(rows, v.descOverrideRow(i, j, d, ov))
	}
	return rows
}

// descRoleCell edits rule i's role: a combo over the base's ChildRoles
// (the discoverable set), falling back to free text when the base lists
// none. A current role the base no longer lists is kept as an extra
// option, so a hand-authored role reads back instead of blanking.
func (v *Variants) descRoleCell(i int, d catalog.DescendantRule) core.Widget {
	options := descBaseRoles(v.base)
	if len(options) == 0 {
		ti := inputs.NewTextInput(fmt.Sprintf("vr-desc-%d-role", i))
		ti.SetSize(theme.TextInputSizeSmall)
		ti.SetVariant(theme.TextInputBare)
		ti.SetText(d.Role)
		ti.SetFixedSize(valueColW, 0)
		ti.SubscribeChanged(func(text string) {
			// An empty role is invalid at registration (and matches
			// nothing at apply time), so clearing the box keeps the
			// old role instead of authoring a rule that cannot stick.
			if strings.TrimSpace(text) == "" {
				return
			}
			v.mutDescendant(i, func(rr *catalog.DescendantRule) { rr.Role = strings.TrimSpace(text) })
		})
		return ti
	}
	sel := -1
	for k, o := range options {
		if o == d.Role {
			sel = k
		}
	}
	if sel < 0 && d.Role != "" {
		options = append([]string{d.Role}, options...)
		sel = 0
	}
	cb := inputs.NewComboBox(fmt.Sprintf("vr-desc-%d-role", i), options)
	cb.Trigger().SetVariant(theme.TextInputBare)
	cb.SetFixedSize(valueColW, 0)
	if sel >= 0 {
		cb.SetSelected(sel, true)
	}
	cb.SubscribeChanged(func(e inputs.ComboChangeEvent) {
		if e.Index < 0 || e.Index >= len(options) {
			return
		}
		v.mutDescendant(i, func(rr *catalog.DescendantRule) { rr.Role = options[e.Index] })
		v.descSrc.Reload()
	})
	return cb
}

// descChildCell edits rule i's child base: a combo over the base's
// virtual child kinds first (TreeCell for Tree), then every registered
// base. Overrides are kept across the switch — ones the new base lacks
// fail loudly at ApplyVariant, by the catalog's graceful-degrade contract,
// rather than vanishing silently here.
func (v *Variants) descChildCell(i int, d catalog.DescendantRule) core.Widget {
	options := descChildBaseOptions(v.base)
	sel := -1
	for k, o := range options {
		if o == d.Base {
			sel = k
		}
	}
	if sel < 0 && d.Base != "" {
		options = append([]string{d.Base}, options...)
		sel = 0
	}
	cb := inputs.NewComboBox(fmt.Sprintf("vr-desc-%d-child", i), options)
	cb.Trigger().SetVariant(theme.TextInputBare)
	cb.SetFixedSize(valueColW, 0)
	if sel >= 0 {
		cb.SetSelected(sel, true)
	}
	cb.SubscribeChanged(func(e inputs.ComboChangeEvent) {
		if e.Index < 0 || e.Index >= len(options) {
			return
		}
		v.mutDescendant(i, func(rr *catalog.DescendantRule) { rr.Base = options[e.Index] })
		v.descSrc.Reload()
	})
	return cb
}

// descOverrideRow edits one override of rule i: a field picker over the
// child base's pinnable fields, the value editor for that field, and a
// delete button (hidden on the final override — an empty rule is invalid
// at registration, so the UI never creates one).
func (v *Variants) descOverrideRow(i, j int, d catalog.DescendantRule, ov catalog.FieldOverride) data.Row {
	key := fmt.Sprintf("ov%d", j)
	// Field picker: the child base's pinnable fields, current first when
	// the base no longer lists it (stale override reads back editable
	// instead of blanking).
	fields := descStyleFields(d.Base)
	names := make([]string, 0, len(fields))
	for _, f := range fields {
		names = append(names, f.Name)
	}
	sel := -1
	for k, n := range names {
		if n == ov.Field {
			sel = k
		}
	}
	if sel < 0 && ov.Field != "" {
		names = append([]string{ov.Field}, names...)
		sel = 0
	}
	pick := inputs.NewComboBox(fmt.Sprintf("vr-desc-%d-%s-field", i, key), names)
	pick.Trigger().SetVariant(theme.TextInputBare)
	pick.SetFixedSize(130, 0)
	if sel >= 0 {
		pick.SetSelected(sel, true)
	}
	pick.SubscribeChanged(func(e inputs.ComboChangeEvent) {
		if e.Index < 0 || e.Index >= len(names) {
			return
		}
		v.mutDescendant(i, func(rr *catalog.DescendantRule) {
			if j < 0 || j >= len(rr.Overrides) {
				return
			}
			rr.Overrides[j].Field = names[e.Index]
			if fs, ok := descFieldSpec(d.Base, names[e.Index]); ok {
				rr.Overrides[j].Value = fs.Default
			}
		})
		v.descSrc.Reload()
	})
	// Value editor for the override's field, committing nested.
	var ed core.Widget
	if fs, ok := descFieldSpec(d.Base, ov.Field); ok {
		commit := func(val any) {
			v.mutDescendant(i, func(rr *catalog.DescendantRule) {
				if j < 0 || j >= len(rr.Overrides) {
					return
				}
				rr.Overrides[j].Value = val
			})
		}
		ed = v.fieldValueEditor(fmt.Sprintf("vr-desc-%d-%s-val", i, key), fs, widgetschemaFieldsFor(d.Base)[ov.Field], ov.Value, true, commit)
	} else {
		ed = valueLabel(fmt.Sprintf("vr-desc-%d-%s-val", i, key), descOverrideValueStr(ov.Value))
	}
	var act core.Widget = valueLabel(fmt.Sprintf("vr-desc-%d-%s-act", i, key), "")
	if len(d.Overrides) > 1 {
		b := inputs.NewButton(fmt.Sprintf("vr-desc-%d-%s-del", i, key), "")
		b.SetVariant(theme.ButtonIcon)
		b.SetStartIcon(theme.IconDelete)
		b.SetTooltip("Delete")
		b.SubscribeClicked(func() { v.deleteDescendantOverride(i, j) })
		act = b
	}
	return data.Row{
		Key:    data.Key(fmt.Sprintf("dr:%d.%s", i, key)),
		Label:  ov.Field,
		Cells:  []core.Widget{pick, ed, act},
		Record: map[string]any{"Descendant": ov.Field, "Value": descOverrideValueStr(ov.Value)},
	}
}

// descActionCell clusters a rule's move/delete/add-override IconButtons:
// order IS application order (later wins), so movers are first-class.
// The cluster is the shared cards template (one declaration, stamped per
// rule) — this stays a thin per-rule binding over it.
func (v *Variants) descActionCell(id string, i int) core.Widget {
	// Same container-unwrap as ruleActionCell: the Tree cell slot
	// carries *inputs.Container.
	return NewRuleActionCell(id, []RuleActionSpec{
		{Suffix: "up", Icon: theme.IconArrowUp, Tooltip: "Move up", OnClick: func() { v.moveDescendant(i, -1) }},
		{Suffix: "down", Icon: theme.IconArrowDown, Tooltip: "Move down", OnClick: func() { v.moveDescendant(i, 1) }},
		{Suffix: "add", Icon: theme.IconAdd, Tooltip: "Add", OnClick: func() { v.addDescendantOverride(i) }},
		{Suffix: "del", Icon: theme.IconDelete, Tooltip: "Delete", OnClick: func() { v.deleteDescendantAt(i) }},
	}).Container
}

// addDescendantRule appends a valid seeded rule and reloads: a structural
// mutation (buttons, no focus to steal). The seed names the base's first
// ChildRole and an identity Variant override on a TextInput child —
// valid at registration, a no-op look the author then edits.
func (v *Variants) addDescendantRule() {
	role := "child"
	if roles := descBaseRoles(v.base); len(roles) > 0 {
		role = roles[0]
	}
	v.editVariant(func(vr *catalog.Variant) {
		vr.Descendants = append(vr.Descendants, catalog.DescendantRule{
			Role: role, Base: "TextInput",
			Overrides: []catalog.FieldOverride{{Field: "Variant", Value: theme.TextInputFilled}},
		})
	})
	v.descSrc.Reload()
	v.refreshDescendantsChrome()
}

// deleteDescendantAt removes rule i and reloads.
func (v *Variants) deleteDescendantAt(i int) {
	v.editVariant(func(vr *catalog.Variant) {
		if i < 0 || i >= len(vr.Descendants) {
			return
		}
		vr.Descendants = append(vr.Descendants[:i], vr.Descendants[i+1:]...)
	})
	v.descSrc.Reload()
	v.refreshDescendantsChrome()
}

// moveDescendant shifts rule i by delta (±1) and reloads. Out-of-range
// moves are no-ops.
func (v *Variants) moveDescendant(i, delta int) {
	v.editVariant(func(vr *catalog.Variant) {
		j := i + delta
		if i < 0 || i >= len(vr.Descendants) || j < 0 || j >= len(vr.Descendants) {
			return
		}
		vr.Descendants[i], vr.Descendants[j] = vr.Descendants[j], vr.Descendants[i]
	})
	v.descSrc.Reload()
}

// addDescendantOverride appends a seeded override to rule i: the child
// base's first pinnable field at its Default — valid, and the author
// picks the real field next.
func (v *Variants) addDescendantOverride(i int) {
	v.editVariant(func(vr *catalog.Variant) {
		if i < 0 || i >= len(vr.Descendants) {
			return
		}
		fields := descStyleFields(vr.Descendants[i].Base)
		if len(fields) == 0 {
			return
		}
		vr.Descendants[i].Overrides = append(vr.Descendants[i].Overrides,
			catalog.FieldOverride{Field: fields[0].Name, Value: fields[0].Default})
	})
	v.descSrc.Reload()
}

// deleteDescendantOverride removes override j of rule i, keeping the
// final one: an empty rule is invalid at registration, so the UI never
// creates one.
func (v *Variants) deleteDescendantOverride(i, j int) {
	v.editVariant(func(vr *catalog.Variant) {
		if i < 0 || i >= len(vr.Descendants) {
			return
		}
		ovs := vr.Descendants[i].Overrides
		if j < 0 || j >= len(ovs) || len(ovs) <= 1 {
			return
		}
		vr.Descendants[i].Overrides = append(ovs[:j], ovs[j+1:]...)
	})
	v.descSrc.Reload()
}

// refreshDescendantsChrome syncs the Descendants section chrome: the add
// button hides when the current variant isn't editable, the empty label
// shows only when no rules exist.
func (v *Variants) refreshDescendantsChrome() {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	editable := ok && canEditVariant(vr)
	if v.descAddBtn != nil {
		v.descAddBtn.Base().SetVisible(editable)
	}
	if v.descEmpty != nil {
		v.descEmpty.Base().SetVisible(ok && len(vr.Descendants) == 0)
	}
}

// descOverrideValueStr renders an override value for locked readings.
func descOverrideValueStr(val any) string {
	return fmt.Sprintf("%v", val)
}
