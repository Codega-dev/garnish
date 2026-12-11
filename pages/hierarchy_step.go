package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// HierarchyStep is the Configure-data wizard's Hierarchy step: the declared
// card for the step page — prompt, the flat-state caption and Nest action
// (visible while the dataset has no levels), the level host stamped by
// rebuildHierarchy, help, and the nav row. The row cards stamp into the
// host; options, values, and change routes ride the stamping template.
type HierarchyStep struct {
	*inputs.Container

	HierarchyFlat    *inputs.Label
	HierarchyNest    *inputs.Button
	HierarchyHost    *inputs.Container
	HierarchyHelp    *inputs.Label
	HierarchyBack    *inputs.Button
	HierarchyAdd     *inputs.Button
	HierarchyFlatten *inputs.Button
	HierarchyDone    *inputs.Button
}

// NewHierarchyStep builds the step card: Build declares the structure and
// the caller wires the nav, nest, and done subscriptions.
func NewHierarchyStep() *HierarchyStep {
	page := &HierarchyStep{Container: inputs.NewContainer("HierarchyStep")}
	page.Build()
	page.HierarchyFlat = findLabel(page, "HierarchyFlat")
	page.HierarchyNest = findButton(page, "HierarchyNest")
	page.HierarchyHost = findContainer(page, "HierarchyHost")
	page.HierarchyHelp = findLabel(page, "HierarchyHelp")
	page.HierarchyBack = findButton(page, "HierarchyBack")
	page.HierarchyAdd = findButton(page, "HierarchyAdd")
	page.HierarchyFlatten = findButton(page, "HierarchyFlatten")
	page.HierarchyDone = findButton(page, "HierarchyDone")
	return page
}

// findLabel resolves a declared child by its literal id.
func findLabel(root core.Widget, id string) *inputs.Label {
	return core.FindByID(root, id).(*inputs.Label)
}

// findButton resolves a declared child by its literal id.
func findButton(root core.Widget, id string) *inputs.Button {
	return core.FindByID(root, id).(*inputs.Button)
}

// findContainer resolves a declared child by its literal id.
func findContainer(root core.Widget, id string) *inputs.Container {
	return core.FindByID(root, id).(*inputs.Container)
}
