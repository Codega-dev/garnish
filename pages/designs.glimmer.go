package pages

import (
	"context"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/savedfilters"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (designs *Designs) Build() {
	designs.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	designs_head := inputs.NewContainer("designs-head")
	catalog.ApplyVariant(designs_head, "Container", "Plain")
	designs_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	designs_head.SetLayoutCrossAlign(core.AlignCenter)
	designs_head.SetStretch(1, 0)
	designs_title := inputs.NewLabel("designs-title", "Designs")
	designs_title.Typography = theme.UITextStyleHeadline
	designs_head.AddChild(designs_title)
	designs_head_spacer := inputs.NewSpacer("designs-head-spacer")
	designs_head.AddChild(designs_head_spacer)
	designs_open_chat := inputs.NewButton("designs-open-chat", "New design")
	catalog.ApplyVariant(designs_open_chat, "Button", "Outlined")
	designs_open_chat.SetIconName("comment")
	designs_head.AddChild(designs_open_chat)
	designs.AddChild(designs_head)
	designs_body := inputs.NewContainer("designs-body")
	catalog.ApplyVariant(designs_body, "Container", "Plain")
	designs_body.SetLayout(layout.NewHorizontalLayout(0))
	designs_body.SetStretch(1, 1)
	DesignsSplit := inputs.NewSplitter("DesignsSplit", inputs.SplitterVertical)
	DesignsSplit.SetStretch(1, 1)
	DesignsLeft := inputs.NewContainer("DesignsLeft")
	DesignsLeft.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	DesignsLeft.SetFixedSize(400, 0)
	DesignsLeft.SetStretch(1, 1)
	designs_tree := inputs.NewTree("designs-tree")
	catalog.ApplyVariant(designs_tree, "Tree", "Tree")
	designs_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Kind", Sizing: inputs.ColumnContent, HideTitle: true, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "page", Icon: "description", Color: theme.ColorValue{Token: "Primary"}}, inputs.ValueIcon{Value: "widget", Icon: "widgets", Color: theme.ColorValue{Token: "Primary"}}, inputs.ValueIcon{Value: "card", Icon: "label", Color: theme.ColorValue{Token: "Primary"}}}}, inputs.TreeColumn{Title: "Name", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "State", Sizing: inputs.ColumnContent, Sortable: true}, inputs.TreeColumn{Title: "Updated", Sizing: inputs.ColumnContent, Sortable: true}})
	designs_tree.SuppressHierarchy = true
	designs_tree.HideRoot = true
	designs_tree.OverflowY = inputs.OverflowAuto
	designs_tree.Selection = selection.Single
	designs_tree.MinimalChrome = true
	designs_tree.ShowFilter = true
	designs_tree.SetStretch(1, 1)
	DesignsLeft.AddChild(designs_tree)
	DesignsSplit.AddChild(DesignsLeft)
	designs_detail := inputs.NewContainer("designs-detail")
	designs_detail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	designs_detail.OverflowY = inputs.OverflowAuto
	designs_detail.SetStretch(1, 1)
	designs_detail_empty := inputs.NewLabel("designs-detail-empty", "Select a design from the list, or start one in chat with New design.")
	designs_detail_empty.Typography = theme.UITextStyleCaption
	designs_detail_empty.Wrap = true
	designs_detail.AddChild(designs_detail_empty)
	designs_panel_host := inputs.NewContainer("designs-panel-host")
	catalog.ApplyVariant(designs_panel_host, "Container", "Plain")
	designs_panel_host.SetLayout(layout.NewVerticalLayout(0))
	designs_panel_host.SetVisible(false)
	designs_panel_host.SetStretch(1, 1)
	design_ticket := cards.NewDesignTicketPanel()
	designs_panel_host.AddChild(design_ticket)
	designs_detail.AddChild(designs_panel_host)
	DesignsSplit.AddChild(designs_detail)
	designs_body.AddChild(DesignsSplit)
	designs_chat_sheet := inputs.NewDrawer("designs-chat-sheet")
	catalog.ApplyVariant(designs_chat_sheet, "Drawer", "Persistent")
	designs_chat_sheet.Anchor = inputs.DrawerRight
	designs_chat_sheet.Size = 420
	designs_chat := cards.NewChatTabsPanel("designs-chat")
	catalog.ApplyVariant(designs_chat, "ChatTabsPanel", "DesignIntake")
	designs_chat_sheet.AddChild(designs_chat)
	designs_body.AddChild(designs_chat_sheet)
	designs.AddChild(designs_body)

	// Wires
	designs_tree.SubscribeRowClicked(func(v inputs.RowActivated) { designs.selectDesignRow(v) })
	designs_tree.SubscribeActivated(func(v inputs.RowActivated) { designs.selectDesignRow(v) })
	designs_open_chat.SubscribeClicked(func() { designs_chat_sheet.Toggle() })

	designs.bindData()
}

// Data bindings. The list reads the typed designs table (kind, name,
// state, updated): the Designs kind's own columns, filtered through
// the Tree's own filter bar. The Updated column binds updatedAt, which
// every ticket type has from the Tickets anchor's @timestamps.
var DesignsTreeDataset = models.Dataset{
	Name:    "designs",
	Target:  "designs-tree",
	Op:      ops.TableQuery{Field: "designs"},
	Columns: []models.ColumnBinding{{Field: "designKind", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"page", "widget", "card"}}}, {Field: "name"}, {Field: "state.name"}, {Field: "updatedAt"}},
}

// bindData wires the list to the designs table.
func (page *Designs) bindData() {
	cfg := appsettings.Load()
	ctx, cancel := context.WithCancel(context.Background())
	page.AddUnmountCancel(cancel)
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), DesignsTreeDataset, gqlsource.FieldsFromColumns(tree.Columns(), DesignsTreeDataset.Fields()))
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)
	tree.SetSource(src)
	if !tree.Designer.InDesigner {
		tree.SetSavedFilters(withoutRemovedColumns(savedfilters.ForTree(cfg, "pages.Designs/designs-tree")))
	}
	binding := databinding.Bind(databinding.Config{Source: src, Filters: nil})
	tree.SubscribeReload(binding.Refresh)
	tree.SubscribeUpdate(binding.Poll)
	designsColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, gqlsource.SpecsFromDataset(DesignsTreeDataset))
	src.SetRelationLabels(designsColumnOptions)
	tree.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if designsColumnOptions.Overflow(col) {
			return nil
		}
		opts := designsColumnOptions.FilterOptions(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go designsColumnOptions.PrefetchWhen(context.Background(), src.Activated())
	tree.OnAppear = func() { src.Activate() }
	go src.Watch(ctx)
}
