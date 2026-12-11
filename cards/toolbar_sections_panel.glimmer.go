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
func (toolbarSectionsPanel *ToolbarSectionsPanel) Build() {
	catalog.ApplyVariant(toolbarSectionsPanel, "Container", "Plain")
	toolbarSectionsPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ToolbarSectionsPrompt := inputs.NewLabel("ToolbarSectionsPrompt", "Which sections are on this bar?")
	ToolbarSectionsPrompt.Typography = theme.UITextStyleTitle
	toolbarSectionsPanel.AddChild(ToolbarSectionsPrompt)
	ToolbarSectionsHost := inputs.NewContainer("ToolbarSectionsHost")
	ToolbarSectionsHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	toolbarSectionsPanel.AddChild(ToolbarSectionsHost)
	ToolbarAddGroup := inputs.NewButton("ToolbarAddGroup", "Add button group")
	catalog.ApplyVariant(ToolbarAddGroup, "Button", "Text")
	toolbarSectionsPanel.AddChild(ToolbarAddGroup)
	ToolbarAddDivider := inputs.NewButton("ToolbarAddDivider", "Add divider")
	catalog.ApplyVariant(ToolbarAddDivider, "Button", "Text")
	toolbarSectionsPanel.AddChild(ToolbarAddDivider)
	ToolbarSectionsHint := inputs.NewLabel("ToolbarSectionsHint", "")
	ToolbarSectionsHint.Typography = theme.UITextStyleCaption
	ToolbarSectionsHint.Wrap = true
	toolbarSectionsPanel.AddChild(ToolbarSectionsHint)
}

// BindToolbarSectionRow fills a stamped section row shell with the
// section's widgets in row order: select badge, pin toggle, fold policy,
// move up, move down, delete. A nil widget is omitted — dividers carry
// no pin or fold policy, so they render the badge plus the three
// trailing actions only.
func BindToolbarSectionRow(box *inputs.Container, badge, pin, mode, up, down, del core.Widget) {
	box.ClearChildren()
	if badge != nil {
		box.AddChild(badge)
	}
	if pin != nil {
		box.AddChild(pin)
	}
	if mode != nil {
		box.AddChild(mode)
	}
	if up != nil {
		box.AddChild(up)
	}
	if down != nil {
		box.AddChild(down)
	}
	if del != nil {
		box.AddChild(del)
	}
}
