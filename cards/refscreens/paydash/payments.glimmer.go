package paydash

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (payments *Payments) Build() {
	payments.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	payments.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(6), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	payments_head := inputs.NewContainer("payments-head")
	catalog.ApplyVariant(payments_head, "Container", "Plain")
	payments_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	payments_head.SetLayoutCrossAlign(core.AlignCenter)
	payments_title := inputs.NewLabel("payments-title", "Payments")
	payments_title.Typography = theme.UITextStyleTitle
	payments_head.AddChild(payments_title)
	payments_head_spacer := inputs.NewSpacer("payments-head-spacer")
	payments_head.AddChild(payments_head_spacer)
	payments_create := inputs.NewButton("payments-create", "Create payment")
	catalog.ApplyVariant(payments_create, "Button", "Filled")
	payments_create.SetIconName("add")
	payments_head.AddChild(payments_create)
	payments.AddChild(payments_head)
	payments_tabs := inputs.NewContainer("payments-tabs")
	catalog.ApplyVariant(payments_tabs, "Container", "Plain")
	payments_tabs.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	payments_tab_0 := inputs.NewCard("payments-tab-0")
	catalog.ApplyVariant(payments_tab_0, "Card", "Outlined")
	payments_tab_0.SetHeadline("All")
	payments_tab_0.SetFixedSize(0, 96)
	payments_tab_0.SetStretch(1, 0)
	payments_tab_0_count := inputs.NewLabel("payments-tab-0-count", "1,204")
	payments_tab_0_count.Typography = theme.UITextStyleTitle
	payments_tab_0.AddChild(payments_tab_0_count)
	payments_tabs.AddChild(payments_tab_0)
	payments_tab_1 := inputs.NewCard("payments-tab-1")
	catalog.ApplyVariant(payments_tab_1, "Card", "Outlined")
	payments_tab_1.SetHeadline("Succeeded")
	payments_tab_1.SetFixedSize(0, 96)
	payments_tab_1.SetStretch(1, 0)
	payments_tab_1_count := inputs.NewLabel("payments-tab-1-count", "1,025")
	payments_tab_1_count.Typography = theme.UITextStyleTitle
	payments_tab_1.AddChild(payments_tab_1_count)
	payments_tabs.AddChild(payments_tab_1)
	payments_tab_2 := inputs.NewCard("payments-tab-2")
	catalog.ApplyVariant(payments_tab_2, "Card", "Outlined")
	payments_tab_2.SetHeadline("Refunded")
	payments_tab_2.SetFixedSize(0, 96)
	payments_tab_2.SetStretch(1, 0)
	payments_tab_2_count := inputs.NewLabel("payments-tab-2-count", "58")
	payments_tab_2_count.Typography = theme.UITextStyleTitle
	payments_tab_2.AddChild(payments_tab_2_count)
	payments_tabs.AddChild(payments_tab_2)
	payments_tab_3 := inputs.NewCard("payments-tab-3")
	catalog.ApplyVariant(payments_tab_3, "Card", "Outlined")
	payments_tab_3.SetHeadline("Disputed")
	payments_tab_3.SetFixedSize(0, 96)
	payments_tab_3.SetStretch(1, 0)
	payments_tab_3_count := inputs.NewLabel("payments-tab-3-count", "17")
	payments_tab_3_count.Typography = theme.UITextStyleTitle
	payments_tab_3.AddChild(payments_tab_3_count)
	payments_tabs.AddChild(payments_tab_3)
	payments_tab_4 := inputs.NewCard("payments-tab-4")
	catalog.ApplyVariant(payments_tab_4, "Card", "Outlined")
	payments_tab_4.SetHeadline("Failed")
	payments_tab_4.SetFixedSize(0, 96)
	payments_tab_4.SetStretch(1, 0)
	payments_tab_4_count := inputs.NewLabel("payments-tab-4-count", "93")
	payments_tab_4_count.Typography = theme.UITextStyleTitle
	payments_tab_4.AddChild(payments_tab_4_count)
	payments_tabs.AddChild(payments_tab_4)
	payments_tab_5 := inputs.NewCard("payments-tab-5")
	catalog.ApplyVariant(payments_tab_5, "Card", "Outlined")
	payments_tab_5.SetHeadline("Uncaptured")
	payments_tab_5.SetFixedSize(0, 96)
	payments_tab_5.SetStretch(1, 0)
	payments_tab_5_count := inputs.NewLabel("payments-tab-5-count", "11")
	payments_tab_5_count.Typography = theme.UITextStyleTitle
	payments_tab_5.AddChild(payments_tab_5_count)
	payments_tabs.AddChild(payments_tab_5)
	payments.AddChild(payments_tabs)
	payments_table := inputs.NewTable("payments-table")
	catalog.ApplyVariant(payments_table, "Tree", "Paginated")
	payments_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Amount", Sizing: inputs.ColumnContent, Sortable: true, Field: "amount", Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Title: "Status", Sizing: inputs.ColumnContent, Sortable: true, Field: "status"}, inputs.TreeColumn{Title: "Payment method", Sizing: inputs.ColumnContent, Field: "method"}, inputs.TreeColumn{Title: "Description", Flex: 2, Field: "description"}, inputs.TreeColumn{Title: "Customer", Flex: 2, Field: "customer"}, inputs.TreeColumn{Title: "Date", Sizing: inputs.ColumnContent, Sortable: true, Field: "created"}, inputs.TreeColumn{Title: "Refunded date", Sizing: inputs.ColumnContent, MinWidth: 140, Field: "refunded"}})
	payments_table.PageLimit = 20
	payments_table.OverflowY = inputs.OverflowAuto
	payments_table.Selection = selection.Multi
	payments_table.SetStretch(1, 1)
	payments.AddChild(payments_table)

	// Wires
	payments_tab_0.SubscribeClicked(func() { payments.selectStatus(0) })
	payments_tab_1.SubscribeClicked(func() { payments.selectStatus(1) })
	payments_tab_2.SubscribeClicked(func() { payments.selectStatus(2) })
	payments_tab_3.SubscribeClicked(func() { payments.selectStatus(3) })
	payments_tab_4.SubscribeClicked(func() { payments.selectStatus(4) })
	payments_tab_5.SubscribeClicked(func() { payments.selectStatus(5) })
	payments_create.SubscribeClicked(func() { payments.createPayment() })

	// Data
	payments.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var PaymentsPaymentstableDataset = models.Dataset{
	Name:       "paymentstable",
	Target:     "payments-table",
	SourceFunc: &models.FuncSource{Recv: "Payments", Name: "PaymentsSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (payments *Payments) bindData() {
	payments_table, _ := core.FindByID(payments, "payments-table").(*inputs.Tree)

	// payments-table ← PaymentsPaymentstableDataset
	payments_table.SetSource(payments.PaymentsSource())
}
