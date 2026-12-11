package cards

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// ScalarKind is the editor hint for one scalar value — the subset of
// field types that both the designer inspector and the plugin config
// form render. Widget-only kinds (color, dimension, icon) stay with
// their own callers; Secret is a string the UI never echoes back.
type ScalarKind int

const (
	ScalarString ScalarKind = iota
	ScalarBool
	ScalarInt
	ScalarFloat
	ScalarEnum
	ScalarSecret
)

// ScalarField describes one scalar value an editor edits: the field
// identity for the row plus the kind-specific vocabulary. Options serves
// ScalarEnum (plain-string choices); Placeholder serves String/Int/Float/
// Enum/Secret as ghost text (the schema default, where one exists);
// Hint carries the field's doc as fallback ghost text when no default
// applies; SecretSet marks a secret that currently holds a value, so the
// editor can say "configured" without ever receiving it. Label names the
// field on the editor itself (the input's floating label, the bool box,
// the combo trigger); Required appends the input's own asterisk.
// Callers that name rows elsewhere (the inspector's label column) leave
// Label/Hint/Required unset and render exactly as before.
type ScalarField struct {
	Name        string
	Label       string
	Kind        ScalarKind
	Options     []string
	Placeholder string
	Hint        string
	SecretSet   bool
	Required    bool
}

// scalarEditor builds the value editor for one scalar field, reporting
// edits through onChange with the typed value (string, bool, int,
// float64, or the chosen option string). Each editor seeds its value
// before subscribing, so a re-seed never fires a spurious edit.
//
// width pins the editor's width (the inspector's value column); 0 means
// no pin — the caller sizes it (a form stretches it). Number cells commit
// only parseable input, so a half-typed value never writes.
func scalarEditor(id string, f ScalarField, cur any, width int, onChange func(any)) core.Widget {
	pin := func(ti *inputs.TextInput) core.Widget {
		if width > 0 {
			ti.SetFixedSize(width, 0)
		}
		return ti
	}
	// ghost is the input's own hint text: the schema default where one
	// exists, else the field doc. Text inputs have a single ghost slot,
	// so the default wins and the helper text below the row stays as the
	// persistent hint.
	ghost := f.Placeholder
	if ghost == "" {
		ghost = f.Hint
	}
	setGhost := func(ti *inputs.TextInput) {
		if ghost != "" {
			ti.SetPlaceholder(ghost)
		}
	}
	// name wires the input's own label, helper, and asterisk. Setters are
	// guarded so label-less callers (the inspector) render exactly as
	// before — an empty label must never reserve a label row.
	name := func(ti *inputs.TextInput) {
		if f.Label != "" {
			ti.SetLabel(f.Label)
		}
		if f.Hint != "" {
			ti.SetHelperText(f.Hint)
		}
		ti.Required = f.Required
	}
	switch f.Kind {
	case ScalarBool:
		b, _ := cur.(bool)
		w := checkboxCell(id, b, true, widthOr(valueColW, width), func(on bool) { onChange(on) })
		// Name the box itself when the caller supplies a label; the
		// inspector leaves Label empty (its label column names the row)
		// and is unaffected.
		if f.Label != "" {
			if cb, ok := w.(*inputs.Checkbox); ok {
				cb.Options = []string{f.Label}
			}
		}
		return w

	case ScalarString:
		ti := inputs.NewTextInput(id)
		ti.SetSize(theme.TextInputSizeSmall)
		ti.SetText(fmt.Sprintf("%v", cur))
		name(ti)
		setGhost(ti)
		ti.SubscribeChanged(func(text string) { onChange(text) })
		return pin(ti)

	case ScalarSecret:
		ti := inputs.NewTextInput(id)
		_ = catalog.ApplyVariant(ti, "TextInput", "Password")
		ti.SetSize(theme.TextInputSizeSmall)
		name(ti)
		ph := f.Placeholder
		switch {
		case ph != "" && f.SecretSet:
			ph += " (configured — blank keeps current)"
		case ph != "" && !f.SecretSet:
			ph += " (unset)"
		case ph == "" && f.SecretSet:
			ph = "configured — blank keeps current"
		}
		if ph != "" {
			ti.SetPlaceholder(ph)
		}
		// Never seeded: the value never leaves the plugin process.
		ti.SubscribeChanged(func(text string) { onChange(text) })
		return pin(ti)

	case ScalarInt:
		ti := inputs.NewTextInput(id)
		ti.SetSize(theme.TextInputSizeSmall)
		ti.Align = inputs.TextAlignRight
		ti.SetText(numberText(cur))
		name(ti)
		setGhost(ti)
		ti.SubscribeChanged(func(text string) {
			if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil {
				onChange(n)
			}
		})
		return pin(ti)

	case ScalarFloat:
		ti := inputs.NewTextInput(id)
		ti.SetSize(theme.TextInputSizeSmall)
		ti.Align = inputs.TextAlignRight
		ti.SetText(numberText(cur))
		name(ti)
		setGhost(ti)
		ti.SubscribeChanged(func(text string) {
			if n, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
				onChange(n)
			}
		})
		return pin(ti)

	case ScalarEnum:
		if len(f.Options) == 0 {
			return valueLabel(id, fmt.Sprintf("%v", cur))
		}
		cb := inputs.NewComboBox(id, f.Options)
		cb.Trigger().SetSize(theme.TextInputSizeSmall)
		if f.Label != "" {
			cb.SetLabel(f.Label)
		}
		if f.Hint != "" {
			cb.SetHelperText(f.Hint)
		}
		cb.SetRequired(f.Required)
		if ghost != "" {
			cb.SetPlaceholder(ghost)
		}
		if s, ok := cur.(string); ok {
			for i, o := range f.Options {
				if o == s {
					cb.SetSelected(i, true) // does not publish
					break
				}
			}
		}
		if width > 0 {
			cb.SetFixedSize(width, 0)
		}
		cb.SubscribeChanged(func(e inputs.ComboChangeEvent) {
			if e.Index < 0 || e.Index >= len(f.Options) {
				return
			}
			onChange(f.Options[e.Index])
		})
		return cb

	default:
		return valueLabel(id, fmt.Sprintf("%v", cur))
	}
}

// widthOr returns want when positive, else fallback — the inspector pins
// its value column while form callers size their own editors.
func widthOr(fallback, want int) int {
	if want > 0 {
		return want
	}
	return fallback
}

// splitList divides a comma-separated wire value into trimmed items,
// dropping empties. The form's list editor and the ini file agree on this
// shape: items never contain commas, so a plain split round-trips.
func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// joinList renders items as the comma-joined wire value, dropping empties
// so a half-added row never persists.
func joinList(items []string) string {
	return strings.Join(splitList(strings.Join(items, ",")), ", ")
}

// listEditor builds an inline item list for one comma-separated string:
// one text row per item with a delete button, plus a trailing add row.
// Typing commits through onChange with the joined string on every keystroke
// (no rebuild, so focus never drops); add and delete rebuild around the
// new rows.
//
// The rows live in a data.Strings source — the widget renders and mutates
// THROUGH the source (a bound Container stamps one row per item via
// Container.SetSource, with the add button pinned last via SetTrailing),
// exactly like ValidationChips. Structural edits ride source mutations, so
// surviving rows keep their editors and focus.
//
// **invariant:** the source holds the live rows; onChange always carries
// the joined string with empties dropped, so a trailing blank under
// construction never persists.
func listEditor(id string, items []string, onChange func(string)) core.Widget {
	src := data.NewStrings(items...)
	box := inputs.NewContainer(id)
	catalog.ApplyVariant(box, "Container", "Plain")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	add := inputs.NewButton(id+"-add", "+ Add item")
	add.SetVariant(theme.ButtonText)
	add.SetSize(theme.ButtonSizeSmall)
	add.SubscribeClicked(func() { src.Append("") })
	// Pinned last across rebinds and row churn: the one child the row
	// binding must not sweep.
	box.SetTrailing(add)
	box.SetSource(data.NewStringsRows(src), listRowTemplate(id, src))
	commit := func() { onChange(joinList(src.All())) }
	src.Changes().Subscribe(func(data.Change[string]) { commit() })
	return box
}

// listEditorSeq mints per-row host id suffixes; never reused, so a
// stamped row cannot collide with a live one after deletes and adds.
var listEditorSeq int

// listRowTemplate is the Container item template: one stamped instance
// per list item. Children build once (key-stable ids) and the updater
// pushes value updates into the text input without stomping the caret
// mid-edit (SetText is skipped when the text already matches). All edits
// go through the source by key, so index shifts never misaddress a row.
func listRowTemplate(id string, src *data.Strings) inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		listEditorSeq++
		row := inputs.NewContainer(fmt.Sprintf("%s-row-%d", id, listEditorSeq))
		catalog.ApplyVariant(row, "Container", "Plain")
		row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(1)))
		row.SetLayoutCrossAlign(core.AlignCenter)
		var ti *inputs.TextInput
		update := func(r data.Row) {
			if ti == nil {
				k := r.Key
				ti = inputs.NewTextInput(fmt.Sprintf("%s-item-%s", id, k))
				ti.SetSize(theme.TextInputSizeSmall)
				ti.SetStretch(1, 0)
				ti.SetText(r.Label)
				ti.SubscribeChanged(func(text string) {
					if i := src.IndexOfKey(k); i >= 0 {
						src.SetAt(i, text)
					}
				})
				del := inputs.NewButton(fmt.Sprintf("%s-del-%s", id, k), "")
				del.SetVariant(theme.ButtonIcon)
				del.SetStartIcon(theme.IconDelete)
				del.SetTooltip("Delete")
				del.SubscribeClicked(func() {
					if i := src.IndexOfKey(k); i >= 0 {
						src.Remove(i)
					}
				})
				// hand-compose: dynamic stamped row template, one instance per list item 2026-10-16
				row.AddChild(ti)
				// hand-compose: dynamic stamped row template, one instance per list item 2026-10-16
				row.AddChild(del)
				return
			}
			if ti.Text() != r.Label {
				ti.SetText(r.Label)
			}
		}
		return row, update
	}
}
