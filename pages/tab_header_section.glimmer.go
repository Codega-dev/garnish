package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tabHeaderSection *TabHeaderSection) Build() {
	tabHeaderSection.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_tabhdr_hdr := inputs.NewLabel("ip-tabhdr-hdr", "Tab header")
	ip_tabhdr_hdr.Typography = theme.UITextStyleOverline
	tabHeaderSection.AddChild(ip_tabhdr_hdr)
	ed_tabhdr_label := inputs.NewTextInput("ed_tabhdr_label")
	ed_tabhdr_label.SetLabel("Label")
	ed_tabhdr_label.SetSize(theme.TextInputSizeSmall)
	tabHeaderSection.AddChild(ed_tabhdr_label)
	ed_tabhdr_icon := inputs.NewComboBox("ed_tabhdr_icon", []string{"(none)"})
	ed_tabhdr_icon.SetComboVariant(inputs.ComboAutocomplete)
	ed_tabhdr_icon.SetLabel("Icon")
	tabHeaderSection.AddChild(ed_tabhdr_icon)
	ed_tabhdr_badge_host := inputs.NewContainer("ed_tabhdr_badge-host")
	catalog.ApplyVariant(ed_tabhdr_badge_host, "Container", "Plain")
	ed_tabhdr_badge_host.SetVisible(false)
	ed_tabhdr_badge_empty := inputs.NewEmptyState("ed_tabhdr_badge-empty")
	ed_tabhdr_badge_empty.SetTitle("Badge count")
	ed_tabhdr_badge_empty.SetHint("Shown for a tab rail entry.")
	ed_tabhdr_badge_host.AddChild(ed_tabhdr_badge_empty)
	tabHeaderSection.AddChild(ed_tabhdr_badge_host)
}
