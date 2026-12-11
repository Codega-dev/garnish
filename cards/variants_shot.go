//go:build shots

package cards

import "github.com/ricochet2200/glimmer/core"

// NewVariantsEditableShot builds the Variants panel on a freshly-created,
// selected CUSTOM variant so the editable (owned) cells render: text inputs,
// enabled checkboxes, an enum dropdown, and editable style slots. It is the
// editable counterpart to the built-in read-only garnish-variants shot.
func NewVariantsEditableShot() core.Widget {
	v := NewVariants()
	v.duplicateCurrent() // Filled → "Filled copy" (a custom, editable variant), selected
	return v
}

// NewVariantsDescendantsShot builds the Variants panel on RuleEditor/Full,
// whose Descendants list carries the mockup look as data: eight
// role→child rules with override editors. It exercises the Descendants
// table populated — parent summaries, role/child pickers, per-override
// value editors, and the move/delete/add-override cluster.
func NewVariantsDescendantsShot() core.Widget {
	v := NewVariants()
	v.SetBase("RuleEditor")
	v.SetVariant("RuleEditor", "Full")
	return v
}
