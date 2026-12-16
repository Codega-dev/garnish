package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type StepHeaderSection struct {
	*core.BaseWidget
}

func NewStepHeaderSection() *StepHeaderSection {
	s := &StepHeaderSection{BaseWidget: core.NewBaseWidget("ip-stephdr")}
	s.Build()
	if hdr, ok := core.FindByID(s, "ip-stephdr-hdr").(*inputs.Label); ok {
		styleSectionHeader(hdr)
	}
	return s
}
