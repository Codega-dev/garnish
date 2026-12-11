// Fixture for TestDesignerSaveLosesNothing: a constructor argument restated by
// a field or setter line is one value, which a designer save writes once, as
// the argument, and the gate counts as kept. One widget per refscreen class: a
// ComboBox whose options SetOptions restates (hrprofile), an Accordion whose
// title .Title restates and a Checkbox whose options .Options restates, with
// the SetChecked alias (crm_record, org_settings), and a Ring RadioButton whose
// options .Options restates (org_settings). The save drops each restatement,
// so this file is a lossless fixed point, never byte-identical to its re-emit.
package lossless

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (restatedCtorArgs *RestatedCtorArgs) Build() {
	restatedCtorArgs.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	year := inputs.NewComboBox("year", []string{"2026", "2025", "2024"})
	year.SetOptions([]string{"2026", "2025", "2024"})
	restatedCtorArgs.AddChild(year)
	guidance := inputs.NewAccordion("guidance", "Guidance for success")
	guidance.Title = "Guidance for success"
	restatedCtorArgs.AddChild(guidance)
	private := inputs.NewCheckbox("private", []string{"Private"})
	private.Options = []string{"Private"}
	private.SetChecked(true)
	restatedCtorArgs.AddChild(private)
	ring := inputs.NewRadioButton("ring", []string{"Email", "SMS"})
	catalog.ApplyVariant(ring, "RadioButton", "Ring")
	ring.Options = []string{"Email", "SMS"}
	restatedCtorArgs.AddChild(ring)
}
