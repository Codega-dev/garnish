package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (variants *Variants) Build() {
	variants.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	vm_panel := inputs.NewContainer("vm-panel")
	catalog.ApplyVariant(vm_panel, "Container", "Outlined")
	vm_panel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	vm_panel.OverflowX = inputs.OverflowAuto
	vm_panel.OverflowY = inputs.OverflowScroll
	vm_panel.SetStretch(1, 1)
	vm_picker_row := inputs.NewContainer("vm-picker-row")
	catalog.ApplyVariant(vm_picker_row, "Container", "Plain")
	vm_picker_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	vm_picker_row.SetLayoutCrossAlign(core.AlignCenter)
	vm_picker := inputs.NewComboBox("vm-picker", []string{})
	vm_picker.SetLabel("Variant")
	vm_picker.SetStretch(1, 0)
	vm_picker_row.AddChild(vm_picker)
	Button1 := inputs.NewButton("Button1", "")
	catalog.ApplyVariant(Button1, "Button", "Icon")
	Button1.SetIconName("content_copy")
	Button1.SetTooltip("Duplicate")
	vm_picker_row.AddChild(Button1)
	Button2 := inputs.NewButton("Button2", "")
	catalog.ApplyVariant(Button2, "Button", "Icon")
	Button2.SetVisible(false)
	Button2.SetIconName("delete")
	Button2.SetTooltip("Delete")
	vm_picker_row.AddChild(Button2)
	vm_panel.AddChild(vm_picker_row)
	vm_sep_2 := inputs.NewSeparator("vm-sep-2")
	vm_panel.AddChild(vm_sep_2)
	vm_fields_hdr := inputs.NewLabel("vm-fields-hdr", "Fields")
	vm_fields_hdr.Typography = theme.UITextStyleSubtitle
	vm_panel.AddChild(vm_fields_hdr)
	Tree1 := inputs.NewTree("Tree1")
	Tree1.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Show", Field: "Show"}, inputs.TreeColumn{Title: "Field", Field: "Field"}, inputs.TreeColumn{Title: "Value", Field: "Value"}})
	Tree1.OverflowY = inputs.OverflowAuto
	vm_panel.AddChild(Tree1)
	vm_sep_3 := inputs.NewSeparator("vm-sep-3")
	vm_panel.AddChild(vm_sep_3)
	vm_style_hdr := inputs.NewLabel("vm-style-hdr", "Style")
	vm_style_hdr.Typography = theme.UITextStyleSubtitle
	vm_panel.AddChild(vm_style_hdr)
	Tree2 := inputs.NewTree("Tree2")
	Tree2.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Show", Field: "Set"}, inputs.TreeColumn{Title: "Style", Field: "Style"}, inputs.TreeColumn{Title: "Value", Field: "Value"}})
	Tree2.OverflowY = inputs.OverflowAuto
	vm_panel.AddChild(Tree2)
	vm_sep_4 := inputs.NewSeparator("vm-sep-4")
	vm_panel.AddChild(vm_sep_4)
	vm_rules_hdr_row := inputs.NewContainer("vm-rules-hdr-row")
	catalog.ApplyVariant(vm_rules_hdr_row, "Container", "Plain")
	vm_rules_hdr_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	vm_rules_hdr_row.SetLayoutCrossAlign(core.AlignCenter)
	vm_rules_hdr_row.SetVisible(false)
	vm_rules_hdr := inputs.NewLabel("vm-rules-hdr", "Rules")
	vm_rules_hdr.Typography = theme.UITextStyleSubtitle
	vm_rules_hdr_row.AddChild(vm_rules_hdr)
	vm_rule_add := inputs.NewButton("vm-rule-add", "")
	catalog.ApplyVariant(vm_rule_add, "Button", "Icon")
	vm_rule_add.SetVisible(false)
	vm_rule_add.SetIconName("add")
	vm_rule_add.SetTooltip("Add rule")
	vm_rules_hdr_row.AddChild(vm_rule_add)
	vm_panel.AddChild(vm_rules_hdr_row)
	Tree3 := inputs.NewTree("Tree3")
	Tree3.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Rule", Field: "Rule"}, inputs.TreeColumn{Title: "Value", Field: "Value"}, inputs.TreeColumn{Field: "Actions"}})
	Tree3.SetVisible(false)
	Tree3.OverflowY = inputs.OverflowAuto
	vm_panel.AddChild(Tree3)
	vm_rules_empty := inputs.NewLabel("vm-rules-empty", "No conditional rules — uniform chrome decides.")
	vm_rules_empty.SetVisible(false)
	vm_panel.AddChild(vm_rules_empty)
	vm_sep_5 := inputs.NewSeparator("vm-sep-5")
	vm_panel.AddChild(vm_sep_5)
	vm_childstyles_hdr := inputs.NewLabel("vm-childstyles-hdr", "Child styles")
	vm_childstyles_hdr.Typography = theme.UITextStyleSubtitle
	vm_panel.AddChild(vm_childstyles_hdr)
	Tree4 := inputs.NewTree("Tree4")
	Tree4.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Rule", Field: "Rule"}, inputs.TreeColumn{Title: "Value", Field: "Value"}, inputs.TreeColumn{Field: "Actions"}})
	Tree4.OverflowY = inputs.OverflowAuto
	vm_panel.AddChild(Tree4)
	vm_childstyles_empty := inputs.NewLabel("vm-childstyles-empty", "No child styles.")
	vm_panel.AddChild(vm_childstyles_empty)
	vm_sep_6 := inputs.NewSeparator("vm-sep-6")
	vm_panel.AddChild(vm_sep_6)
	vm_desc_hdr_row := inputs.NewContainer("vm-desc-hdr-row")
	catalog.ApplyVariant(vm_desc_hdr_row, "Container", "Plain")
	vm_desc_hdr_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	vm_desc_hdr_row.SetLayoutCrossAlign(core.AlignCenter)
	vm_desc_hdr := inputs.NewLabel("vm-desc-hdr", "Descendants")
	vm_desc_hdr.Typography = theme.UITextStyleSubtitle
	vm_desc_hdr_row.AddChild(vm_desc_hdr)
	vm_desc_add := inputs.NewButton("vm-desc-add", "")
	catalog.ApplyVariant(vm_desc_add, "Button", "Icon")
	vm_desc_add.SetVisible(false)
	vm_desc_add.SetIconName("add")
	vm_desc_add.SetTooltip("Add descendant")
	vm_desc_hdr_row.AddChild(vm_desc_add)
	vm_panel.AddChild(vm_desc_hdr_row)
	Tree5 := inputs.NewTree("Tree5")
	Tree5.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Descendant", Field: "Descendant"}, inputs.TreeColumn{Title: "Value", Field: "Value"}, inputs.TreeColumn{Field: "Actions"}})
	Tree5.OverflowY = inputs.OverflowAuto
	vm_panel.AddChild(Tree5)
	vm_desc_empty := inputs.NewLabel("vm-desc-empty", "No descendant styles — children wear their code defaults.")
	vm_panel.AddChild(vm_desc_empty)
	Spacer1 := inputs.NewSpacer("Spacer1")
	vm_panel.AddChild(Spacer1)
	variants.AddChild(vm_panel)
	vm_stub := inputs.NewLabel("vm-stub", "Select a widget to edit its variants.")
	vm_stub.SetVisible(false)
	vm_stub.Wrap = true
	variants.AddChild(vm_stub)

	// Data
	variants.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var VariantsTree1Dataset = models.Dataset{
	Name:       "tree1",
	Target:     "Tree1",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
}

var VariantsTree2Dataset = models.Dataset{
	Name:       "tree2",
	Target:     "Tree2",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "StyleSource"},
}

var VariantsTree3Dataset = models.Dataset{
	Name:       "tree3",
	Target:     "Tree3",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "RulesSource"},
}

var VariantsTree4Dataset = models.Dataset{
	Name:       "tree4",
	Target:     "Tree4",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "ChildStylesSource"},
}

var VariantsTree5Dataset = models.Dataset{
	Name:       "tree5",
	Target:     "Tree5",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "DescendantsSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (variants *Variants) bindData() {
	Tree1, _ := core.FindByID(variants, "Tree1").(*inputs.Tree)
	Tree2, _ := core.FindByID(variants, "Tree2").(*inputs.Tree)
	Tree3, _ := core.FindByID(variants, "Tree3").(*inputs.Tree)
	Tree4, _ := core.FindByID(variants, "Tree4").(*inputs.Tree)
	Tree5, _ := core.FindByID(variants, "Tree5").(*inputs.Tree)

	// Tree1 ← VariantsTree1Dataset
	Tree1.SetSource(variants.FieldsSource())

	// Tree2 ← VariantsTree2Dataset
	Tree2.SetSource(variants.StyleSource())

	// Tree3 ← VariantsTree3Dataset
	Tree3.SetSource(variants.RulesSource())

	// Tree4 ← VariantsTree4Dataset
	Tree4.SetSource(variants.ChildStylesSource())

	// Tree5 ← VariantsTree5Dataset
	Tree5.SetSource(variants.DescendantsSource())
}
