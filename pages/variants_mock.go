package pages

import "github.com/ricochet2200/glimmer/core"

// VariantsMock is the root widget defined by variants_mock.glimmer.go. It is a
// designer-authored recreation of the "Variants" tab mockup — a static layout
// composed entirely of stock glimmer widgets so the read/write loop (goread →
// gowrite) round-trips it like any other page. Build() (in that file) lays out
// the initial child tree.
type VariantsMock struct {
	*core.BaseWidget
}

// NewVariantsMock constructs a VariantsMock: seeds the base widget, then runs
// Build() to install the designer-defined layout.
func NewVariantsMock() *VariantsMock {
	vm := &VariantsMock{BaseWidget: core.NewBaseWidget("variants-mock")}
	vm.Build()
	return vm
}
