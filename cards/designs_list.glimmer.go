package cards

import (
	"context"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/savedfilters"
	"example.com/garnish/app/server/gqlsource"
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
func (designsList *DesignsList) Build() {
	designsList.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	designsList.SetStretch(1, 1)
	designsList.SetMinSize(theme.Active().Tokens.Space(60), theme.Active().Tokens.Space(60))
	designs_list_head := inputs.NewContainer("designs-list-head")
	catalog.ApplyVariant(designs_list_head, "Container", "Plain")
	designs_list_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	designs_list_head.SetLayoutCrossAlign(core.AlignCenter)
	designs_list_head.SetStretch(1, 0)
	designs_open_chat := inputs.NewButton("designs-open-chat", "New design")
	catalog.ApplyVariant(designs_open_chat, "Button", "Outlined")
	designs_open_chat.SetIconName("comment")
	designs_open_chat.SetStretch(0, 0)
	designs_list_head.AddChild(designs_open_chat)
	designs_list_head_spacer := inputs.NewSpacer("designs-list-head-spacer")
	designs_list_head_spacer.SetStretch(1, 0)
	designs_list_head.AddChild(designs_list_head_spacer)
	designsList.AddChild(designs_list_head)
	designs_tree := inputs.NewTree("designs-tree")
	catalog.ApplyVariant(designs_tree, "Tree", "Tree")
	designs_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Kind", Sizing: inputs.ColumnContent, HideTitle: true, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "page", Icon: "description", Color: theme.ColorValue{Token: "Primary"}}, inputs.ValueIcon{Value: "widget", Icon: "widgets", Color: theme.ColorValue{Token: "Primary"}}, inputs.ValueIcon{Value: "card", Icon: "label", Color: theme.ColorValue{Token: "Primary"}}}}, inputs.TreeColumn{Title: "Name", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "State", Sizing: inputs.ColumnContent, Sortable: true}})
	designs_tree.SuppressHierarchy = true
	designs_tree.HideRoot = true
	designs_tree.OverflowY = inputs.OverflowAuto
	designs_tree.Selection = selection.Single
	designs_tree.MinimalChrome = true
	designs_tree.ShowFilter = true
	designs_tree.SetStretch(1, 1)
	designsList.AddChild(designs_tree)

	// Wires
	designs_tree.SubscribeRowClicked(func(v inputs.RowActivated) { designsList.rowActivated(v) })
	designs_tree.SubscribeActivated(func(v inputs.RowActivated) { designsList.rowActivated(v) })
	designs_open_chat.SubscribeClicked(func() { designsList.newRequested.Publish(struct{}{}) })

	designsList.bindData()
}

// Data bindings. The list reads the typed designs table (kind, name,
// state), ordered by updatedAt descending: the Designs kind's own
// columns, filtered through the Tree's own filter bar. The Designs table
// has no round column, so neither the list query nor the dataset names
// `round`, and there is no Updated column.
var DesignsListDataset = models.Dataset{
	Name:    "designs",
	Target:  "designs-tree",
	Op:      ops.TableQuery{Field: "designs"},
	OrderBy: []models.OrderClause{{Field: "updatedAt", Dir: models.Desc}},
	Columns: []models.ColumnBinding{{Field: "designKind", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"page", "widget", "card"}}}, {Field: "name"}, {Field: "state.name"}},
}

// bindData wires the list to the designs table.
func (list *DesignsList) bindData() {
	cfg := appsettings.Load()
	ctx, cancel := context.WithCancel(context.Background())
	list.AddUnmountCancel(cancel)
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), DesignsListDataset, gqlsource.FieldsFromColumns(tree.Columns(), DesignsListDataset.Fields()))
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)
	tree.SetSource(src)
	if !tree.Designer.InDesigner {
		tree.SetSavedFilters(withoutRemovedColumns(savedfilters.ForTree(cfg, "pages.Designs/designs-tree")))
	}
	binding := databinding.Bind(databinding.Config{Source: src, Filters: nil})
	tree.SubscribeReload(binding.Refresh)
	tree.SubscribeUpdate(binding.Poll)
	designsColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, gqlsource.SpecsFromDataset(DesignsListDataset))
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
