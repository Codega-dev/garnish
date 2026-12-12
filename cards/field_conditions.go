package cards

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/enumcodec"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// fieldConditions is the shared row model for a field that "takes conditions":
// the inspector's instance conditions (Properties tab) and a variant's per-row
// conditions (Variants tab) render through it, over different stores.
//
// A field row gains a faint ⊕; once it has conditions it expands into one row
// per condition — a readable summary that opens the condition editor, beside
// the field's own value editor for what the condition chooses — and a pinned,
// undeletable otherwise row holding the field's plain value. The plain value is
// never written by adding or removing conditions, so the round trip is
// lossless: adding seeds the new condition with the current value, and removing
// the last returns the field to exactly the plain row it was. When the schema
// offers no refs the ⊕ is hidden and the editor says so — an empty field
// picker is a dead end, not an editor.
//
// **invariant:** the rows a field shows are its store's list, in order, then
// otherwise — a reload after every structural edit (add, remove, move) keeps
// them in step; value and condition edits write through without a reload, so
// the editor under the cursor keeps focus.
type fieldConditions struct {
	prefix string
	get    func(field string) []catalog.Conditional
	set    func(field string, rows []catalog.Conditional)
	schema func(field string) predicate.Schema
	// reload re-pages the table after a structural edit; expand opens the
	// field's row (key) so a field that just gained a condition shows it.
	reload func()
	expand func(key data.Key)
	// open tracks the condition editor popover, so only one is up at a time.
	open *inputs.Popover
}

// blankWhen is a condition with no field picked: it never matches, so adding a
// condition changes nothing until the author names a field.
func blankWhen() string { return predicate.Node{Op: predicate.OpEq}.Canonical() }

// hasRefs reports whether field has anything a condition may compare: a nil
// schema func (or a nil schema, which the Condition free-types) means unknown,
// so the button stays; an empty resolved schema means the picker would open
// with no options, so there is nothing to add.
func (fc *fieldConditions) hasRefs(field string) bool {
	if fc.schema == nil {
		return true
	}
	s := fc.schema(field)
	return s == nil || len(s.Fields()) > 0
}

// addButton is the ⊕ on a field row, or nil when the field has no refs to
// compare — offering it would open an editor whose field picker cannot
// populate. seed is the field's current value in the stored encoding —
// the new condition starts out choosing what the field already shows.
func (fc *fieldConditions) addButton(id, field string, key data.Key, seed string) core.Widget {
	if !fc.hasRefs(field) {
		return nil
	}
	b := inputs.NewButton(id, "")
	b.SetVariant(theme.ButtonIcon)
	b.SetStartIcon("add")
	b.SetSize(theme.ButtonSizeSmall)
	b.SetTooltip("Add condition")
	// Barely there, as the artboard has it: a 5-unit square glyph that spends
	// as little of the narrow name column as a target allows.
	side := theme.Active().Tokens.Space(5)
	b.SetFixedSize(side, side)
	b.SubscribeClicked(func() { fc.add(field, key, seed) })
	return b
}

// add appends an unpicked condition choosing seed, then reloads and opens the
// field's row so the new condition shows.
func (fc *fieldConditions) add(field string, key data.Key, seed string) {
	fc.set(field, append(fc.get(field), catalog.Conditional{When: blankWhen(), Value: seed}))
	fc.reload()
	if fc.expand != nil {
		fc.expand(key)
	}
}

// setWhen / setValue write one condition's halves through, without a reload.
func (fc *fieldConditions) setWhen(field string, i int, when string) {
	if cur := fc.get(field); i >= 0 && i < len(cur) {
		cur[i].When = when
		fc.set(field, cur)
	}
}

func (fc *fieldConditions) setValue(field string, i int, value string) {
	if cur := fc.get(field); i >= 0 && i < len(cur) {
		cur[i].Value = value
		fc.set(field, cur)
	}
}

// move swaps condition i with its neighbour (delta -1 up, +1 down): order is
// priority, first match wins.
func (fc *fieldConditions) move(field string, i, delta int) {
	cur := fc.get(field)
	j := i + delta
	if i < 0 || i >= len(cur) || j < 0 || j >= len(cur) {
		return
	}
	cur[i], cur[j] = cur[j], cur[i]
	fc.set(field, cur)
}

// remove deletes condition i; removing the last returns the field to plain.
func (fc *fieldConditions) remove(field string, i int) {
	if cur := fc.get(field); i >= 0 && i < len(cur) {
		fc.set(field, append(cur[:i], cur[i+1:]...))
	}
}

// nameCell is a field row's name with its ⊕ trailing it: the per-field
// template both the inspector and the Variants tab stamp. The template
// itself is the shared cards cell — this stays a thin binding over it.
// Callers pass the label and the ⊕ (nil when the field has no refs to
// compare); the cell reads the label text and shows its own ⊕, which
// proxies the passed button's click, so the row keeps one declaration
// while the call sites keep their shape.
func (fc *fieldConditions) nameCell(id string, label core.Widget, add core.Widget) core.Widget {
	cell := NewConditionNameCell(id)
	if l, ok := label.(*inputs.Label); ok {
		cell.SetLabel(l.Text)
	}
	if b, ok := add.(*inputs.Button); ok {
		cell.SetAddVisible(true)
		cell.SubscribeAdd(b.TriggerClick)
	}
	return cell
}

// summaryCell replaces a conditional field's value cell: the otherwise value
// lives in its own child row, so the parent states the count.
func conditionCountText(n int) string {
	if n == 1 {
		return "1 condition"
	}
	return fmt.Sprintf("%d conditions", n)
}

// conditionReading is the one-line text a condition's "when" row shows: its
// summary without the leading "when ", ellipsized to the value column.
func conditionReading(when string) string {
	return ellipsize(strings.TrimPrefix(when, "when "), valueColW-theme.Active().Tokens.Space(6))
}

// childRows renders field's conditions then the otherwise row. valueCell
// builds the field's editor over a value in the stored encoding; otherwise is
// the field's plain editor.
func (fc *fieldConditions) childRows(field string, parent data.Key, valueCell func(id, value string, commit func(string)) core.Widget, otherwise core.Widget) []data.Row {
	rows := fc.get(field)
	var schema predicate.Schema
	if fc.schema != nil {
		schema = fc.schema(field)
	}
	// Each condition is two rows — "when <reading>" then "use <value>" — so
	// both the reading and the field's editor get the full value column: the
	// inspector's name column is too narrow to carry a condition.
	out := make([]data.Row, 0, 2*len(rows)+1)
	for i := range rows {
		i := i
		id := fmt.Sprintf("%s-%s-c%d", fc.prefix, field, i)
		when := conditionSummary(rows[i].When, schema)
		// A long reading ends in an ellipsis (a Button does not truncate its
		// own text); the full condition is one click away in the editor.
		reading := conditionReading(when)
		summary := inputs.NewButton(id+"-when", reading)
		summary.SetVariant(theme.ButtonText)
		summary.SetSize(theme.ButtonSizeSmall)
		summary.SetFixedSize(valueColW, 0)
		summary.SubscribeClicked(func() { fc.openEditor(summary, field, i, schema) })
		key := data.Key(fmt.Sprintf("%s/c%d", parent, i))
		out = append(out,
			data.Row{
				Key:    key,
				Label:  when,
				Cells:  []core.Widget{mutedLabel(id+"-whenlbl", "when"), summary},
				Record: map[string]any{"Field": "when", "Value": when},
			},
			data.Row{
				Key:   key + "/use",
				Label: "use",
				Cells: []core.Widget{
					mutedLabel(id+"-uselbl", "use"),
					valueCell(id+"-val", rows[i].Value, func(v string) { fc.setValue(field, i, v) }),
				},
				Record: map[string]any{"Field": "use", "Value": rows[i].Value},
			})
	}
	out = append(out, data.Row{
		Key:   data.Key(string(parent) + "/otherwise"),
		Label: "otherwise",
		Cells: []core.Widget{
			mutedLabel(fmt.Sprintf("%s-%s-otherwise", fc.prefix, field), "otherwise"),
			otherwise,
		},
		Record: map[string]any{"Field": "otherwise"},
	})
	return out
}

// conditionSummary is a condition's one-line reading: "when status is overdue",
// or the unpicked prompt.
func conditionSummary(when string, schema predicate.Schema) string {
	if unpickedWhen(when) {
		return "when … pick a field"
	}
	n, _ := predicate.Decode(when)
	if schema != nil {
		return "when " + predicate.SummarizeWithSchema(n, schema)
	}
	return "when " + predicate.Summarize(n)
}

// unpickedWhen reports a condition that names no field yet (or does not decode).
func unpickedWhen(when string) bool {
	n, err := predicate.Decode(when)
	return err != nil || n.Ref == "" && len(n.Args) == 0 && n.Arg == nil
}

// openEditor shows the condition editor for row i of field in a popover
// anchored on its summary: the Condition chip sentence, and the moves that
// exist. Condition edits write through. Clearing the field (the combo's ✕)
// removes the condition, as does closing the editor with it still unpicked;
// dismissing reloads so the summary reads the new condition.
func (fc *fieldConditions) openEditor(anchor core.Widget, field string, i int, schema predicate.Schema) {
	if fc.open != nil {
		fc.open.Dismiss()
	}
	rows := fc.get(field)
	if i >= len(rows) {
		return
	}
	tk := theme.Active().Tokens
	var pop *inputs.Popover
	// moved is set once row i has been removed or reordered, so the dismiss
	// hook no longer speaks for whatever row now sits at i.
	moved := false
	// An empty (non-nil) schema offers no fields, so the Condition's picker
	// could never populate — say so instead of opening a dead editor. A nil
	// schema still edits: the Condition free-types the ref.
	refs := 0
	if schema != nil {
		refs = len(schema.Fields())
	}
	// The editor content is the shared cards template (one declaration,
	// stamped per open): the main editor over the move/remove actions.
	// Per-open variability (hint vs Condition, which moves exist, whether
	// Remove shows) rides the card's SetVisible toggles, so this carries
	// no composition exemption.
	body := NewConditionEditorBody(fc.prefix + "-cond")
	if schema != nil && refs == 0 {
		body.ShowHint(true)
	} else {
		body.SetConditionSchema(schema)
		body.SetConditionValue(rows[i].When)
		body.SubscribeConditionChanged(func(ev inputs.ConditionChangeEvent) {
			// Clearing the field empties the condition, which is how it is
			// removed. A nil schema types the field, so an empty value there is
			// just mid-edit.
			if ev.Value == "" && schema != nil {
				fc.remove(field, i)
				moved = true
				pop.Dismiss()
				return
			}
			fc.setWhen(field, i, ev.Node.Canonical())
		})
	}

	move := func(delta int) {
		fc.move(field, i, delta)
		moved = true
		pop.Dismiss()
	}
	// Order is priority: offer only the moves that exist (no dead controls).
	if i > 0 {
		body.SetUpVisible(true)
		body.SubscribeUp(func() { move(-1) })
	}
	if i < len(rows)-1 {
		body.SetDownVisible(true)
		body.SubscribeDown(func() { move(1) })
	}
	if schema != nil && refs <= 1 {
		// A one-field schema hides the field picker (its sole field is
		// adopted), so there is no ✕ to clear — only then is Remove shown.
		// An empty schema likewise strands the row: nothing can ever fill it,
		// so Remove is its way out (unpicked rows also drop on dismiss).
		body.SetRemoveVisible(true)
		body.SubscribeRemove(func() {
			fc.remove(field, i)
			moved = true
			pop.Dismiss()
		})
	}

	pop = inputs.NewPopover(fc.prefix+"-cond-pop", anchor, body)
	pop.MinWidth = tk.Space(80)
	pop.SetOnDismiss(func() {
		fc.open = nil
		// A condition left without a field never matches and has no ✕ to
		// clear, so closing the editor on it drops it.
		if cur := fc.get(field); !moved && i < len(cur) && unpickedWhen(cur[i].When) {
			fc.remove(field, i)
		}
		fc.reload()
	})
	fc.open = pop
	pop.Show()
	pop.Layout(render.Rect{})
}

// noRefsHint is the empty-schema editor body: the field picker could offer
// nothing, so the editor says what is missing instead of opening dead.
func noRefsHint(id string) core.Widget {
	w := mutedLabel(id, "Nothing to compare against here yet.")
	if l, ok := w.(*inputs.Label); ok {
		l.Wrap = true
	}
	return w
}

// ellipsize shortens text to fit maxW pixels, ending in "…" when cut.
func ellipsize(text string, maxW int) string {
	if render.MeasureUITextWidth(text) <= maxW {
		return text
	}
	r := []rune(text)
	for len(r) > 0 && render.MeasureUITextWidth(string(r)+"…") > maxW {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func mutedLabel(id, text string) core.Widget {
	l := inputs.NewLabel(id, text)
	l.Typography = theme.UITextStyleCaption
	l.TextColor = theme.TokenColor(theme.ColorOnSurfaceVariant)
	l.SetStretch(1, 0)
	return l
}

// conditionable reports whether a field row may take conditions: a value the
// catalog can encode, and not structure — the layout engine, or a list a data
// binding owns.
func conditionable(spec catalog.FieldSpec) bool {
	if !catalog.Conditionable(spec) {
		return false
	}
	switch spec.Name {
	case "LayoutKind", "Variant", "VariantName":
		return false
	}
	if _, isList := spec.Default.([]string); isList {
		return false
	}
	return true
}

// encodeConditionValue renders an editor's committed value (the designer's
// prop form — a ColorValue string, an enum option name, a number) or a typed
// field value in the stored Conditional encoding.
func encodeConditionValue(spec catalog.FieldSpec, sf widgetschema.Field, v any) string {
	if s, ok := catalog.EncodeFieldValue(spec, v); ok {
		return s
	}
	switch spec.Type {
	case catalog.FieldColor:
		if s, ok := v.(string); ok {
			return s
		}
	case catalog.FieldDim:
		return strconv.Itoa(dimValueOf(v))
	case catalog.FieldInt:
		if f, ok := v.(float64); ok {
			return strconv.Itoa(int(f))
		}
	case catalog.FieldFloat:
		if n, ok := v.(int); ok {
			return strconv.Itoa(n)
		}
	case catalog.FieldEnum:
		// An option name maps to the catalog option with the same ordinal.
		if name, ok := v.(string); ok {
			for _, o := range sf.EnumOptions {
				if o.Name != name {
					continue
				}
				for _, co := range spec.Options {
					if ord, ok := enumcodec.Ordinal(sf.GoType, co.Value); ok && ord == int(o.Value) {
						return co.Label
					}
				}
			}
		}
	}
	return fmt.Sprintf("%v", v)
}

// decodeConditionValue reads a stored value back into the typed form the
// field's editor pre-fills from.
func decodeConditionValue(spec catalog.FieldSpec, s string) any {
	if v, err := catalog.DecodeFieldValue(spec, s); err == nil {
		return v
	}
	return s
}
