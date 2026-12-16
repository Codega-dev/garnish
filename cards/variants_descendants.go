package cards

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// This file is the Variants tab's Descendants table: the designer surface
// for a variant's Descendants list (variant descendant styling). One parent
// row per rule — `role → ChildBase (n overrides)` — expanding to Role,
// Child, and per-override children. Rows are inputs.PropertyRows served to
// the declared DescendantsGrid; the editor comes from each row's FieldSpec,
// and an existing override's field is not re-picked (delete it and add
// another). Mutations go through editVariant, with OnChange for persistence.
//
// Editing rule: like Rules rows, only project-owned variants are editable
// (canEditVariant); built-ins render locked readings. Structural picks
// (role, child, add, delete, move) reload the source while value edits
// deliberately do not, so a text editor never loses its caret mid-edit.
// Parent summaries name no values, so a value edit never stale-dates them.

// DescendantsSource is the row source for the Descendants grid: one parent
// row per rule, expanding to Role, Child and one row per override.
func (v *Variants) DescendantsSource() inputs.PropertySource { return v.descSrc }

// descKey parses a Descendants grid row key: "dr:<i>" for a rule parent and
// "dr:<i>.<slot>" for a child (slot role, child or ov<j>).
func descKey(key data.Key) (i int, slot string, ok bool) {
	rest, found := strings.CutPrefix(string(key), "dr:")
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

// descRows enumerates the current variant's Descendants as grid parents:
// one expandable note per rule, listing the move/add/delete actions when the
// variant is editable.
func (v *Variants) descRows() []inputs.PropertyRow {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok {
		return nil
	}
	editable := canEditVariant(vr)
	var rows []inputs.PropertyRow
	for i, d := range vr.Descendants {
		var actions []string
		if editable {
			actions = []string{gridActionUp, gridActionDown, gridActionAdd, gridActionDelete}
		}
		rows = append(rows, inputs.PropertyRow{
			Key:     data.Key(fmt.Sprintf("dr:%d", i)),
			Kind:    inputs.PropertyNote,
			Label:   descRuleSummary(d),
			HasKids: true,
			Actions: actions,
		})
	}
	return rows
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
// children. Editable children carry value rows; locked ones are notes with
// the same readings. Structural picks reload the source while value edits do
// not.
func (v *Variants) descKids(parent data.Key) []inputs.PropertyRow {
	d, i, ok := v.descAt(parent)
	if !ok {
		return nil
	}
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	editable := canEditVariant(vr)
	if !editable {
		rows := []inputs.PropertyRow{
			{Key: data.Key(fmt.Sprintf("dr:%d.role", i)), Kind: inputs.PropertyNote, Label: "Role", Note: d.Role},
			{Key: data.Key(fmt.Sprintf("dr:%d.child", i)), Kind: inputs.PropertyNote, Label: "Child", Note: d.Base},
		}
		for j, ov := range d.Overrides {
			rows = append(rows, inputs.PropertyRow{
				Key:   data.Key(fmt.Sprintf("dr:%d.ov%d", i, j)),
				Kind:  inputs.PropertyNote,
				Label: ov.Field,
				Note:  descOverrideValueStr(ov.Value),
			})
		}
		return rows
	}
	rows := []inputs.PropertyRow{
		v.descRoleRow(i, d),
		v.descChildRow(i, d),
	}
	for j, ov := range d.Overrides {
		rows = append(rows, v.descOverrideRow(i, j, d, ov))
	}
	return rows
}

// descOptionsField lists string choices as enum options whose value is the
// string itself.
func descOptionsField(options []string) []catalog.FieldOption {
	out := make([]catalog.FieldOption, len(options))
	for i, o := range options {
		out[i] = catalog.FieldOption{Label: o, Value: o}
	}
	return out
}

// descRoleRow edits rule i's role: an enum over the base's ChildRoles (the
// discoverable set), falling back to free text when the base lists none. A
// current role the base no longer lists is kept as an extra option, so a
// hand-authored role reads back instead of blanking.
func (v *Variants) descRoleRow(i int, d catalog.DescendantRule) inputs.PropertyRow {
	options := descBaseRoles(v.base)
	row := inputs.PropertyRow{
		Key:   data.Key(fmt.Sprintf("dr:%d.role", i)),
		Label: "Role",
		Value: d.Role,
	}
	if len(options) == 0 {
		row.Field = catalog.FieldSpec{Name: "Role", Label: "Role", Type: catalog.FieldString, Default: ""}
		return row
	}
	sel := -1
	for k, o := range options {
		if o == d.Role {
			sel = k
		}
	}
	if sel < 0 && d.Role != "" {
		options = append([]string{d.Role}, options...)
	}
	row.Field = catalog.FieldSpec{Name: "Role", Label: "Role", Type: catalog.FieldEnum, Options: descOptionsField(options), Default: ""}
	return row
}

// descChildRow picks rule i's child base: an enum over the base's virtual
// child kinds first (TreeCell for Tree), then every registered base.
// Overrides are kept across the switch — ones the new base lacks fail
// loudly at ApplyVariant, by the catalog's graceful-degrade contract,
// rather than vanishing silently here.
func (v *Variants) descChildRow(i int, d catalog.DescendantRule) inputs.PropertyRow {
	options := descChildBaseOptions(v.base)
	sel := -1
	for k, o := range options {
		if o == d.Base {
			sel = k
		}
	}
	if sel < 0 && d.Base != "" {
		options = append([]string{d.Base}, options...)
	}
	return inputs.PropertyRow{
		Key:   data.Key(fmt.Sprintf("dr:%d.child", i)),
		Label: "Child",
		Field: catalog.FieldSpec{Name: "Child", Label: "Child", Type: catalog.FieldEnum, Options: descOptionsField(options), Default: ""},
		Value: d.Base,
	}
}

// descOverrideRow shows one override of rule i: the value editor for the
// override's field (from the child base's FieldSpec) and a delete action
// while the rule has more than one override (an empty rule is invalid at
// registration, so the UI never creates one). An existing override's field
// is not re-picked: delete it and add another.
func (v *Variants) descOverrideRow(i, j int, d catalog.DescendantRule, ov catalog.FieldOverride) inputs.PropertyRow {
	row := inputs.PropertyRow{
		Key:   data.Key(fmt.Sprintf("dr:%d.ov%d", i, j)),
		Label: ov.Field,
	}
	if fs, ok := descFieldSpec(d.Base, ov.Field); ok {
		row.Field = fs
		row.Value = ov.Value
		row.ReadOnly = !editorTypeMatchesDefault(fs)
	} else {
		row.Kind = inputs.PropertyNote
		row.Note = descOverrideValueStr(ov.Value)
	}
	if len(d.Overrides) > 1 {
		row.Actions = []string{gridActionDelete}
	}
	return row
}

// OnDescendantsGridEdited commits a Descendants grid value edit (the
// DescendantsGrid wires it in Build()). Role and child picks reload the
// source; an override value edit does not.
func (v *Variants) OnDescendantsGridEdited(ev inputs.PropertyEdited) {
	i, slot, ok := descKey(ev.Key)
	if !ok || slot == "" {
		return
	}
	switch slot {
	case "role":
		s, _ := ev.Value.(string)
		s = strings.TrimSpace(s)
		// An empty role is invalid at registration (and matches nothing at
		// apply time), so clearing the box keeps the old role instead of
		// authoring a rule that cannot stick.
		if s == "" {
			return
		}
		v.mutDescendant(i, func(rr *catalog.DescendantRule) { rr.Role = s })
		// A picked option closes its combo (no focus to steal); a typed
		// role keeps the caret in the text field.
		if len(descBaseRoles(v.base)) > 0 {
			v.descSrc.Reload()
		}
	case "child":
		s, ok := ev.Value.(string)
		if !ok {
			return
		}
		v.mutDescendant(i, func(rr *catalog.DescendantRule) { rr.Base = s })
		v.descSrc.Reload()
	default:
		j, err := strconv.Atoi(strings.TrimPrefix(slot, "ov"))
		if err != nil {
			return
		}
		v.mutDescendant(i, func(rr *catalog.DescendantRule) {
			if j >= 0 && j < len(rr.Overrides) {
				rr.Overrides[j].Value = ev.Value
			}
		})
	}
}

// OnDescendantsGridAction routes a Descendants grid row action (the
// DescendantsGrid wires it in Build()): the movers, add and delete on a
// rule parent, delete on an override.
func (v *Variants) OnDescendantsGridAction(ev inputs.PropertyActionEvent) {
	i, slot, ok := descKey(ev.Key)
	if !ok {
		return
	}
	if slot == "" {
		switch ev.Action {
		case gridActionUp:
			v.moveDescendant(i, -1)
		case gridActionDown:
			v.moveDescendant(i, 1)
		case gridActionAdd:
			v.addDescendantOverride(i)
		case gridActionDelete:
			v.deleteDescendantAt(i)
		}
		return
	}
	j, err := strconv.Atoi(strings.TrimPrefix(slot, "ov"))
	if err != nil {
		return
	}
	if ev.Action == gridActionDelete {
		v.deleteDescendantOverride(i, j)
	}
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
