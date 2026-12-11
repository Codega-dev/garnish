package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (toolbarContentPanel *ToolbarContentPanel) Build() {
	catalog.ApplyVariant(toolbarContentPanel, "Container", "Plain")
	toolbarContentPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ToolbarContentPrompt := inputs.NewLabel("ToolbarContentPrompt", "What is in the selected section?")
	ToolbarContentPrompt.Typography = theme.UITextStyleTitle
	toolbarContentPanel.AddChild(ToolbarContentPrompt)
	ToolbarContentHost := inputs.NewContainer("ToolbarContentHost")
	ToolbarContentHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	toolbarContentPanel.AddChild(ToolbarContentHost)
	ToolbarContentHint := inputs.NewLabel("ToolbarContentHint", "")
	ToolbarContentHint.Typography = theme.UITextStyleCaption
	ToolbarContentHint.Wrap = true
	toolbarContentPanel.AddChild(ToolbarContentHint)
}

// BindToolbarMemberRow fills a member row shell: the index badge (carrying
// the member-wire suffix when one exists), the label and icon editors, and
// the delete button. The panel builds the widgets around live data and the
// row stamps them here, so the plain .go carries no composition.
func BindToolbarMemberRow(box *inputs.Container, badge, label, icon, del core.Widget) {
	box.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	box.SetLayoutCrossAlign(core.AlignCenter)
	box.AddChild(badge)
	box.AddChild(label)
	box.AddChild(icon)
	box.AddChild(del)
}

// BindToolbarOptionRow fills an option row shell: the option editor and the
// delete button. See BindToolbarMemberRow for the split.
func BindToolbarOptionRow(box *inputs.Container, input, del core.Widget) {
	box.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	box.SetLayoutCrossAlign(core.AlignCenter)
	box.AddChild(input)
	box.AddChild(del)
}

// BindToolbarSingleRow fills a single-widget row shell: a placeholder note
// or an add button. One child, so the shell keeps its default geometry.
func BindToolbarSingleRow(box *inputs.Container, child core.Widget) {
	box.AddChild(child)
}
