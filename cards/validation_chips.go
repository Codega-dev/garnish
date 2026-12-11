package cards

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// ValidationChips is the editor for a single field's []string of validator/v10
// tags, rendered as a wrap of chip-style entries with inline value editors for
// parameterized tags (min=5, oneof=red green blue, …) and a trailing "+" that
// offers the remaining type-appropriate tags.
//
// The tag list itself lives in a data.Strings source — the widget renders and
// mutates THROUGH the source (a bound Container stamps one chip per item via
// Container.SetSource), it never owns a private copy. That is the migration
// template for the data-driven widget class: the scaffold (container + add
// affordance) is static and lives in the .glimmer.go; the per-item children
// derive from the source; and because the data is a shareable source, external
// surfaces (the configure-data wizard) can edit the same list the chips render.
// Source() exposes it for exactly that.
//
// The composite reads back into the same []string format on every edit so the
// on-disk struct tag stays identical to what go-playground/validator/v10
// expects.
//
// The "+" button is declared in the static tree and HIDDEN when the available
// vocabulary is empty (no tags apply to the field's type) — declare the full
// surface, hide what can't function.
//
// **invariant:** the chips container's children mirror src's items in order
// (one ValidationTag card row per tag, via the Container source binding),
// with the "+" pinned last (Container.SetTrailing).
type ValidationChips struct {
	*core.BaseWidget

	fieldType string
	src       *data.Strings
	available []string
	onChange  func([]string)

	chips   *inputs.Container
	addBtn  *inputs.Button
	menu    *inputs.Menu
	itemSeq int
}

// parameterizedTags lists validator/v10 tags that take an argument
// after '='. Used to decide whether picking a tag from the + menu
// appends a bare "tag" or "tag=" (with an empty argument the user
// fills in inline), and to choose the chip layout per entry.
var parameterizedTags = map[string]bool{
	"min": true, "max": true, "len": true,
	"gt": true, "gte": true, "lt": true, "lte": true,
	"oneof": true, "contains": true, "startswith": true, "endswith": true,
}

// NewValidationChips builds the chips editor for an initial values list and the
// available vocabulary (the validator tags allowed for this field's type —
// empty for types like bool where no tags apply).
func NewValidationChips(id, fieldType string, values, available []string, onChange func([]string)) *ValidationChips {
	// glimmerize: composition removed; control flow preserved — review (e.g. hide, don't skip, when a feature is unavailable).
	vc := &ValidationChips{
		BaseWidget: core.NewBaseWidget(id),
		fieldType:  fieldType,
		src:        data.NewStrings(values...),
		available:  append([]string(nil), available...),
		onChange:   onChange,
	}
	vc.Build()
	vc.chips = core.FindByID(vc, vc.ID()+"-chips").(*inputs.Container)
	vc.addBtn = core.FindByID(vc, vc.ID()+"-add").(*inputs.Button)
	// glimmerize: these setters don't round-trip through the .glimmer.go — kept here.
	vc.addBtn.SetIconName(theme.IconAdd)
	vc.addBtn.SetIconSize(12)
	vc.addBtn.SetFlat(true)
	vc.chips.SetTrailing(vc.addBtn)
	vc.chips.SetVariant(theme.ContainerPlain)
	vc.addBtn.SetVisible(len(vc.available) > 0)
	vc.chips.SetSource(data.NewStringsRows(vc.src), vc.chipItem)
	vc.src.Changes().Subscribe(func(data.Change[string]) { vc.fireChange() })
	return vc
}

// Source is the tag list itself. External surfaces (the configure-data wizard)
// edit it directly; the chips mirror every mutation through the binding.
func (vc *ValidationChips) Source() *data.Strings { return vc.src }

// removeTag drops the stamped row's tag from the source (wired from the
// row's Removed in chipItem, validation_chips.glimmer.go).
func (vc *ValidationChips) removeTag(key data.Key) { vc.src.Remove(vc.src.IndexOfKey(key)) }

// editTag writes the row's edited value back through the source (SetAt), so
// an external editor of the same source stays in sync (wired from the row's
// ValueChanged in chipItem, validation_chips.glimmer.go).
func (vc *ValidationChips) editTag(key data.Key, name, value string) {
	vc.src.SetAt(vc.src.IndexOfKey(key), joinValidatorTag(name, value))
}

// openAddMenu shows a Menu of every validator tag in vc.available that isn't
// already present. Picking a tag appends it to the source; the menu
// auto-dismisses on click-outside (provided by glimmer/menus).
func (vc *ValidationChips) openAddMenu() {
	selected := map[string]bool{}
	for _, v := range vc.src.All() {
		n, _ := splitValidatorTag(v)
		selected[n] = true
	}
	items := make([]menus.MenuItem, 0, len(vc.available))
	for _, name := range vc.available {
		if selected[name] {
			continue
		}
		n := name
		items = append(items, menus.MenuItem{
			Label:   n,
			OnClick: func() { vc.appendTag(n) },
		})
	}
	if len(items) == 0 {
		return
	}
	if vc.menu == nil {
		vc.menu = inputs.NewMenu(vc.ID()+"-menu", items)
	} else {
		vc.menu.Items = items
	}
	vc.menu.ShowAnchored(vc.addBtn)
}

// appendTag appends name (with an empty argument when parameterized) to the
// source; the binding stamps the chip.
func (vc *ValidationChips) appendTag(name string) {
	tag := name
	if parameterizedTags[name] {
		tag = name + "="
	}
	vc.src.Append(tag)
}

// fireChange publishes the current list (already a copy — Strings.All copies)
// on every source mutation, whoever made it.
func (vc *ValidationChips) fireChange() {
	if vc.onChange == nil {
		return
	}
	vc.onChange(vc.src.All())
}

// splitValidatorTag splits "min=5" into ("min", "5") and "required"
// into ("required", "").
func splitValidatorTag(s string) (name, value string) {
	if i := strings.IndexByte(s, '='); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

// joinValidatorTag rebuilds the tag string. A parameterized tag with
// an empty value is serialised as "min=" so the user's in-progress
// edit roundtrips through the file — they fill the value in before
// it actually validates anything at runtime.
func joinValidatorTag(name, value string) string {
	if value == "" {
		return name + "="
	}
	return name + "=" + value
}
