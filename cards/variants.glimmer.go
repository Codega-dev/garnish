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
	FieldsGrid := inputs.NewPropertyGrid("FieldsGrid")
	FieldsGrid.SetActions([]inputs.PropertyAction{{Name: condActionAdd, Icon: theme.IconAdd, Tooltip: "Add condition"}})
	FieldsGrid.SetToggleTitle("Show")
	vm_panel.AddChild(FieldsGrid)
	vm_sep_3 := inputs.NewSeparator("vm-sep-3")
	vm_panel.AddChild(vm_sep_3)
	vm_style_hdr := inputs.NewLabel("vm-style-hdr", "Style")
	vm_style_hdr.Typography = theme.UITextStyleSubtitle
	vm_panel.AddChild(vm_style_hdr)
	StyleGrid := inputs.NewPropertyGrid("StyleGrid")
	StyleGrid.SetActions([]inputs.PropertyAction{{Name: condActionAdd, Icon: theme.IconAdd, Tooltip: "Add condition"}})
	StyleGrid.SetToggleTitle("Show")
	vm_panel.AddChild(StyleGrid)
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
	RulesGrid := inputs.NewPropertyGrid("RulesGrid")
	RulesGrid.SetVisible(false)
	RulesGrid.SetActions([]inputs.PropertyAction{{Name: gridActionUp, Icon: theme.IconArrowUp, Tooltip: "Move up"}, {Name: gridActionDown, Icon: theme.IconArrowDown, Tooltip: "Move down"}, {Name: gridActionDelete, Icon: theme.IconDelete, Tooltip: "Delete"}})
	vm_panel.AddChild(RulesGrid)
	vm_rules_empty := inputs.NewLabel("vm-rules-empty", "No conditional rules — uniform chrome decides.")
	vm_rules_empty.SetVisible(false)
	vm_panel.AddChild(vm_rules_empty)
	vm_sep_5 := inputs.NewSeparator("vm-sep-5")
	vm_panel.AddChild(vm_sep_5)
	vm_childstyles_hdr := inputs.NewLabel("vm-childstyles-hdr", "Child styles")
	vm_childstyles_hdr.Typography = theme.UITextStyleSubtitle
	vm_panel.AddChild(vm_childstyles_hdr)
	ChildStylesGrid := inputs.NewPropertyGrid("ChildStylesGrid")
	vm_panel.AddChild(ChildStylesGrid)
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
	DescendantsGrid := inputs.NewPropertyGrid("DescendantsGrid")
	DescendantsGrid.SetActions([]inputs.PropertyAction{{Name: gridActionUp, Icon: theme.IconArrowUp, Tooltip: "Move up"}, {Name: gridActionDown, Icon: theme.IconArrowDown, Tooltip: "Move down"}, {Name: gridActionAdd, Icon: theme.IconAdd, Tooltip: "Add"}, {Name: gridActionDelete, Icon: theme.IconDelete, Tooltip: "Delete"}})
	vm_panel.AddChild(DescendantsGrid)
	vm_desc_empty := inputs.NewLabel("vm-desc-empty", "No descendant styles — children wear their code defaults.")
	vm_panel.AddChild(vm_desc_empty)
	Spacer1 := inputs.NewSpacer("Spacer1")
	vm_panel.AddChild(Spacer1)
	variants.AddChild(vm_panel)
	vm_stub := inputs.NewLabel("vm-stub", "Select a widget to edit its variants.")
	vm_stub.SetVisible(false)
	vm_stub.Wrap = true
	variants.AddChild(vm_stub)

	// Wires
	FieldsGrid.SubscribeEdited(func(v inputs.PropertyEdited) { variants.OnFieldsGridEdited(v) })
	FieldsGrid.SubscribeToggled(func(v inputs.PropertyToggled) { variants.OnFieldsGridToggled(v) })
	FieldsGrid.SubscribeAction(func(v inputs.PropertyActionEvent) { variants.OnFieldsGridAction(v) })
	FieldsGrid.SubscribeActivated(func(v inputs.PropertyActivated) { variants.OnFieldsGridActivated(v) })
	StyleGrid.SubscribeEdited(func(v inputs.PropertyEdited) { variants.OnStyleGridEdited(v) })
	StyleGrid.SubscribeToggled(func(v inputs.PropertyToggled) { variants.OnStyleGridToggled(v) })
	StyleGrid.SubscribeAction(func(v inputs.PropertyActionEvent) { variants.OnStyleGridAction(v) })
	StyleGrid.SubscribeActivated(func(v inputs.PropertyActivated) { variants.OnStyleGridActivated(v) })
	DescendantsGrid.SubscribeEdited(func(v inputs.PropertyEdited) { variants.OnDescendantsGridEdited(v) })
	DescendantsGrid.SubscribeAction(func(v inputs.PropertyActionEvent) { variants.OnDescendantsGridAction(v) })
	RulesGrid.SubscribeEdited(func(v inputs.PropertyEdited) { variants.OnRulesGridEdited(v) })
	RulesGrid.SubscribeAction(func(v inputs.PropertyActionEvent) { variants.OnRulesGridAction(v) })

	// Data
	variants.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var VariantsFieldsGridDataset = models.Dataset{
	Name:       "fieldsGrid",
	Target:     "FieldsGrid",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
}

var VariantsStyleGridDataset = models.Dataset{
	Name:       "styleGrid",
	Target:     "StyleGrid",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "StyleSource"},
}

var VariantsRulesGridDataset = models.Dataset{
	Name:       "rulesGrid",
	Target:     "RulesGrid",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "RulesSource"},
}

var VariantsChildStylesGridDataset = models.Dataset{
	Name:       "childStylesGrid",
	Target:     "ChildStylesGrid",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "ChildStylesSource"},
}

var VariantsDescendantsGridDataset = models.Dataset{
	Name:       "descendantsGrid",
	Target:     "DescendantsGrid",
	SourceFunc: &models.FuncSource{Recv: "Variants", Name: "DescendantsSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (variants *Variants) bindData() {
	FieldsGrid, _ := core.FindByID(variants, "FieldsGrid").(*inputs.PropertyGrid)
	StyleGrid, _ := core.FindByID(variants, "StyleGrid").(*inputs.PropertyGrid)
	RulesGrid, _ := core.FindByID(variants, "RulesGrid").(*inputs.PropertyGrid)
	ChildStylesGrid, _ := core.FindByID(variants, "ChildStylesGrid").(*inputs.PropertyGrid)
	DescendantsGrid, _ := core.FindByID(variants, "DescendantsGrid").(*inputs.PropertyGrid)

	// FieldsGrid ← VariantsFieldsGridDataset
	FieldsGrid.SetSource(variants.FieldsSource())

	// StyleGrid ← VariantsStyleGridDataset
	StyleGrid.SetSource(variants.StyleSource())

	// RulesGrid ← VariantsRulesGridDataset
	RulesGrid.SetSource(variants.RulesSource())

	// ChildStylesGrid ← VariantsChildStylesGridDataset
	ChildStylesGrid.SetSource(variants.ChildStylesSource())

	// DescendantsGrid ← VariantsDescendantsGridDataset
	DescendantsGrid.SetSource(variants.DescendantsSource())
}
