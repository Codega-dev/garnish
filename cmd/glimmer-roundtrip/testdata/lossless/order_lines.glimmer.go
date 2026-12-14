package orderlines

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/conditions"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (orderLines *OrderLines) Build() {
	orderLines.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	root := inputs.NewContainer("root")
	catalog.ApplyVariant(root, "Container", "Plain")
	root.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	root.SetStretch(1, 1)
	title := inputs.NewLabel("title", "Sales order SO-1042")
	root.AddChild(title)
	customer := inputs.NewTextInput("customer")
	customer.SetRequired(true)
	customer.SetLabel("Customer")
	customer.SetPlaceholder("Search customers")
	customer.SetValidationMessage("Customer is required")
	root.AddChild(customer)
	apply_discount := inputs.NewCheckbox("apply-discount", []string{"Apply discount"})
	root.AddChild(apply_discount)
	discount_code := inputs.NewTextInput("discount-code")
	discount_code.SetVisible(false)
	discount_code.SetRequired(true)
	discount_code.SetHelperText("10% off the subtotal")
	discount_code.SetLabel("Discount code")
	root.AddChild(discount_code)
	lines_head := inputs.NewLabel("lines-head", "Order lines")
	root.AddChild(lines_head)
	lines := inputs.NewTree("lines")
	lines.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Product", Sizing: inputs.ColumnStretch, MinWidth: 150, Editor: inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"Widget A", "Widget B", "Gadget Pro", "Service hr"}}}, inputs.TreeColumn{Title: "Qty", Sizing: inputs.ColumnFixed, Width: 64, Align: inputs.ColumnAlignRight, Editor: inputs.CellEditor{Kind: inputs.EditNumber, Min: 1, HasMin: true, Step: 1}}, inputs.TreeColumn{Title: "Price", Sizing: inputs.ColumnFixed, Width: 90, Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Title: "Total", Sizing: inputs.ColumnFixed, Width: 96, Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Title: "Note", Sizing: inputs.ColumnStretch, Align: inputs.ColumnAlignLeft}})
	lines.HideRoot = true
	lines.ColumnDividers = true
	lines.SetStretch(1, 1)
	root.AddChild(lines)
	footer := inputs.NewContainer("footer")
	catalog.ApplyVariant(footer, "Container", "Plain")
	footer.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	subtotal := inputs.NewLabel("subtotal", "")
	footer.AddChild(subtotal)
	footer_spacer := inputs.NewSpacer("footer-spacer")
	footer.AddChild(footer_spacer)
	cancel := inputs.NewButton("cancel", "Cancel")
	catalog.ApplyVariant(cancel, "Button", "Text")
	footer.AddChild(cancel)
	save := inputs.NewButton("save", "Save")
	catalog.ApplyVariant(save, "Button", "Filled")
	footer.AddChild(save)
	root.AddChild(footer)
	orderLines.AddChild(root)

	// Wires
	save.SubscribeClicked(func() { orderLines.save() })

	orderLines.customer = customer
	orderLines.applyDiscount = apply_discount
	orderLines.discountCode = discount_code
	orderLines.lines = lines
	orderLines.subtotal = subtotal

	// Data
	orderLines.bindConditions()
}

// Field conditions — authored in the designer's inspector. Each lists one
// field's condition → value rows (first match wins; the field's own value is
// the otherwise); bindConditions evaluates them.
var OrderLinesDiscount_codeVisibleConditions = models.FieldConditions{
	Target: "discount-code",
	Field:  "Visible",
	Rows: []catalog.Conditional{
		{When: `v2:{"op":"eq","ref":"apply-discount.checked","val":"true"}`, Value: "true"},
	},
}

// bindConditions evaluates this page's field conditions — generated from the
// inspector; re-generated on every save.
func (orderLines *OrderLines) bindConditions() {
	wDiscount_code, _ := core.FindByID(orderLines, "discount-code").(*inputs.TextInput)
	wApply_discount, _ := core.FindByID(orderLines, "apply-discount").(*inputs.Checkbox)
	condResolve0 := func(ref string) any {
		switch ref {
		case "apply-discount.checked":
			if wApply_discount == nil {
				return nil
			}
			return wApply_discount.Checked()
		}
		return nil
	}
	var condSet0 conditions.Set
	if wDiscount_code != nil {
		if f, _ := conditions.Bind(wDiscount_code, "TextInput", "Visible", OrderLinesDiscount_codeVisibleConditions.Rows); f != nil {
			condSet0 = append(condSet0, f)
		}
	}
	notify := func() {
		condSet0.Eval(condResolve0)
	}
	if wApply_discount != nil {
		wApply_discount.SubscribeChanged(func([]int) { notify() })
	}
	notify()
}
