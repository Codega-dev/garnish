package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (optionsForm *OptionsForm) Build() {
	optionsForm.SetLayout(layout.NewVerticalLayout(0))
	options_tree := inputs.NewTree("options-tree")
	catalog.ApplyVariant(options_tree, "Tree", "List")
	options_tree.SetStretch(1, 1)
	optionsForm.AddChild(options_tree)
	options_footer_host := inputs.NewContainer("options-footer-host")
	catalog.ApplyVariant(options_footer_host, "Container", "Plain")
	options_footer_host.SetLayout(layout.NewVerticalLayout(0))
	options_footer_host.SetVisible(false)
	options_footer_host.SetStretch(1, 0)
	optionsForm.AddChild(options_footer_host)
}
