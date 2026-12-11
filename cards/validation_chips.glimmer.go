package cards

import (
	"strconv"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (validationChips *ValidationChips) Build() {
	validationChips.SetLayout(layout.NewVerticalLayout(0))
	validationChips.SetStretch(1, 0)
	chips := inputs.NewContainer(validationChips.ID() + "-chips")
	chips.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitTight), theme.Active().Tokens.Space(theme.GapUnitTight)))
	chips.SetStretch(1, 0)
	add := inputs.NewButton(validationChips.ID()+"-add", "")
	catalog.ApplyVariant(add, "Button", "Icon")
	add.SetIconName("add")
	add.SetTooltip("Add")
	chips.AddChild(add)
	validationChips.AddChild(chips)

	// Wires
	add.SubscribeClicked(func() { validationChips.openAddMenu() })
}

// chipItem is the chips Container item template: one stamped ValidationTag
// per tag. It stays hand-built (like the workflow panel's routeItem): a
// stamped row's handlers need the row's source key, which a Build wire
// cannot carry. The tag swaps between chip and pill if the tag's name
// changes in place.
func (vc *ValidationChips) chipItem() (core.Widget, func(data.Row)) {
	vc.itemSeq++
	tag := NewValidationTag(vc.ID() + "-item-" + strconv.Itoa(vc.itemSeq))
	var key data.Key
	tag.SubscribeRemoved(func() { vc.removeTag(key) })
	tag.SubscribeValueChanged(func(s string) { vc.editTag(key, tag.Name(), s) })
	update := func(r data.Row) {
		key = r.Key
		name, val := splitValidatorTag(r.Label)
		tag.SetTag(name, val, parameterizedTags[name])
	}
	return tag, update
}
