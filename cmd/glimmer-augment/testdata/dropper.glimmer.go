package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (dropper *Dropper) Build() {
	dropper.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	probe_chrome_bar := inputs.NewContainer("probe-chrome-bar")
	catalog.ApplyVariant(probe_chrome_bar, "Container", "Filled")
	probe_chrome_bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	probe_back_button := inputs.NewButton("probe-back-button", "Back")
	probe_chrome_bar.AddChild(probe_back_button)
	dropper.AddChild(probe_chrome_bar)
	probe_format_toolbar := inputs.NewToolbar("probe-format-toolbar")
	dropper.AddChild(probe_format_toolbar)
	probe_body := inputs.NewLabel("probe-body", "Hello")
	probe_body.NoSuchSetter(3)
	dropper.AddChild(probe_body)
}
