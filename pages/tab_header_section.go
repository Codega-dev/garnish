package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

type TabHeaderSection struct {
	*core.BaseWidget
}

func NewTabHeaderSection() *TabHeaderSection {
	s := &TabHeaderSection{BaseWidget: core.NewBaseWidget("ip-tabhdr")}
	s.Build()
	if ac, ok := core.FindByID(s, "ed_tabhdr_icon").(*inputs.ComboBox); ok {
		ac.Trigger().SetSize(theme.TextInputSizeSmall)
	}
	if hdr, ok := core.FindByID(s, "ip-tabhdr-hdr").(*inputs.Label); ok {
		styleSectionHeader(hdr)
	}
	return s
}
