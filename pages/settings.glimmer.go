// Edit this file visually:
//
//	GARNISH_OPEN=pages/settings.glimmer.go go run ./cmd/garnish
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
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (settings *Settings) Build() {
	settings.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	TabView1 := inputs.NewTabView("TabView1")
	TabView1.SetStretch(1, 1)
	Container5 := inputs.NewContainer("Container5")
	Container5.SetFixedSize(500, 500)
	Container5.SetStretch(1, 1)
	Container1 := inputs.NewContainer("Container1")
	Container1.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	settings_title := inputs.NewLabel("settings-title", "Settings")
	settings_title.Typography = theme.UITextStyleHeadline
	Container1.AddChild(settings_title)
	settings_url := inputs.NewTextInput("settings-url")
	settings_url.SetLabel("Data server URL")
	Container1.AddChild(settings_url)
	settings_api_key := inputs.NewTextInput("settings-api-key")
	catalog.ApplyVariant(settings_api_key, "TextInput", "Password")
	settings_api_key.SetLabel("API key")
	Container1.AddChild(settings_api_key)
	settings_signin_state := inputs.NewLabel("settings-signin-state", "Not signed in — sign in to load server data.")
	Container1.AddChild(settings_signin_state)
	settings_sign_out := inputs.NewButton("settings-sign-out", "Sign out")
	catalog.ApplyVariant(settings_sign_out, "Button", "Outlined")
	settings_sign_out.SetVisible(false)
	Container1.AddChild(settings_sign_out)
	settings_schema_path := inputs.NewTextInput("settings-schema-path")
	settings_schema_path.SetLabel("Codegen schema path")
	Container1.AddChild(settings_schema_path)
	settings_expert_ask_first_label := inputs.NewLabel("settings-expert-ask-first-label", "Ask before fetching feature suggestions")
	Container1.AddChild(settings_expert_ask_first_label)
	settings_expert_ask_first_helper := inputs.NewLabel("settings-expert-ask-first-helper", "First clarify turn offers instead of spending a request")
	Container1.AddChild(settings_expert_ask_first_helper)
	settings_expert_ask_first := inputs.NewButtonGroup("settings-expert-ask-first", 0)
	catalog.ApplyVariant(settings_expert_ask_first, "ButtonGroup", "Switch")
	settings_expert_ask_first.AddButton("settings_expert_ask_first_btn_0", "Off")
	settings_expert_ask_first.AddButton("settings_expert_ask_first_btn_1", "On")
	Container1.AddChild(settings_expert_ask_first)
	Container5.AddChild(Container1)
	TabView1.AddTab("General", Container5)
	Container2 := inputs.NewContainer("Container2")
	Container2.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Tree1 := inputs.NewTree("Tree1")
	Tree1.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Email", Sizing: inputs.ColumnFixed, Width: 467, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Kind", Sizing: inputs.ColumnFixed, Width: 100, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnFixed, Width: 100, Resizable: true, Sortable: true}})
	Container2.AddChild(Tree1)
	TabView1.AddTab("Users", Container2)
	Container3 := inputs.NewContainer("Container3")
	Container3.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Tree5 := inputs.NewTree("Tree5")
	Tree5.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnFixed, Width: 467, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Path", Sizing: inputs.ColumnFixed, Width: 100, Resizable: true, Sortable: true}})
	Container3.AddChild(Tree5)
	TabView1.AddTab("Groups", Container3)
	Container4 := inputs.NewContainer("Container4")
	Container4.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Tree6 := inputs.NewTree("Tree6")
	Tree6.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnFixed, Width: 281, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Conditions", Sizing: inputs.ColumnFixed, Width: 206, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Action", Sizing: inputs.ColumnFixed, Width: 223, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Effect", Sizing: inputs.ColumnFixed, Width: 100, Resizable: true, Sortable: true}})
	Container4.AddChild(Tree6)
	TabView1.AddTab("Permissions", Container4)
	Container6 := inputs.NewContainer("Container6")
	Container6.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Tree7 := inputs.NewTree("Tree7")
	Tree7.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnFixed, Width: 300, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Template", Sizing: inputs.ColumnFixed, Width: 200, Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Origin", Sizing: inputs.ColumnFixed, Width: 200, Resizable: true, Sortable: true}})
	Container6.AddChild(Tree7)
	TabView1.AddTab("Roles", Container6)
	settings.AddChild(TabView1)

	// Data
	settings.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var SettingsTree1Dataset = models.Dataset{
	Name:    "tree1",
	Target:  "Tree1",
	Op:      ops.TableQuery{Field: "users"},
	Columns: []models.ColumnBinding{{Field: "email"}, {Field: "kind"}, {Field: "name"}},
	Levels:  []models.LevelBinding{{Table: "users", Label: "email"}, {Table: "memberships", Label: "group.name", ParentField: "userId", Extra: []string{"groupId", "groupRoleId"}}, {Table: "groupRoles", Label: "name", ParentField: "id", ParentValue: "groupRoleId"}},
}

var SettingsTree5Dataset = models.Dataset{
	Name:    "tree5",
	Target:  "Tree5",
	Op:      ops.TableQuery{Field: "groups"},
	Columns: []models.ColumnBinding{{Field: "name"}, {Field: "path"}},
}

var SettingsTree6Dataset = models.Dataset{
	Name:    "tree6",
	Target:  "Tree6",
	Op:      ops.TableQuery{Field: "rolePermissions"},
	Columns: []models.ColumnBinding{{Field: "resource"}, {Field: "conditions"}, {Field: "action"}, {Field: "effect"}},
}

var SettingsTree7Dataset = models.Dataset{
	Name:    "tree7",
	Target:  "Tree7",
	Op:      ops.TableQuery{Field: "groupRoles"},
	Columns: []models.ColumnBinding{{Field: "name"}, {Field: "template"}, {Field: "origin"}},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (settings *Settings) bindData() {
	cfg := appsettings.Load()
	ctx, cancel := context.WithCancel(context.Background())
	settings.AddUnmountCancel(cancel)

	Tree1, _ := core.FindByID(settings, "Tree1").(*inputs.Tree)
	Tree5, _ := core.FindByID(settings, "Tree5").(*inputs.Tree)
	Tree6, _ := core.FindByID(settings, "Tree6").(*inputs.Tree)
	Tree7, _ := core.FindByID(settings, "Tree7").(*inputs.Tree)

	// Tree1 ← SettingsTree1Dataset
	tree1Src := gqlsource.ChainFromLevels(cfg.ServerURL, cfg.DataToken(), SettingsTree1Dataset.Levels)
	tree1Src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	tree1Src.SetAuthFailFn(authstate.Fail)
	Tree1.SetSource(tree1Src)
	if !Tree1.Designer.InDesigner {
		Tree1.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Settings/Tree1"))
	}
	tree1Binding := databinding.Bind(databinding.Config{Source: tree1Src, Filters: nil})
	Tree1.SubscribeReload(tree1Binding.Refresh)
	Tree1.SubscribeUpdate(tree1Binding.Poll)
	Tree1.OnAppear = func() { tree1Src.Activate() }
	go tree1Src.Watch(ctx)

	// Tree5 ← SettingsTree5Dataset
	tree5Src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), SettingsTree5Dataset, gqlsource.FieldsFromColumns(Tree5.Columns(), SettingsTree5Dataset.Fields()))
	tree5Src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	tree5Src.SetAuthFailFn(authstate.Fail)
	Tree5.SetSource(tree5Src)
	if !Tree5.Designer.InDesigner {
		Tree5.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Settings/Tree5"))
	}
	tree5Binding := databinding.Bind(databinding.Config{Source: tree5Src, Filters: nil})
	Tree5.SubscribeReload(tree5Binding.Refresh)
	Tree5.SubscribeUpdate(tree5Binding.Poll)
	tree5ColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{
		0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "groups", Field: "name"},
		1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "groups", Field: "path"},
	})
	Tree5.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if tree5ColumnOptions.Overflow(col) {
			return nil
		}
		opts := tree5ColumnOptions.FilterOptions(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go tree5ColumnOptions.PrefetchWhen(context.Background(), tree5Src.Activated())
	Tree5.OnAppear = func() { tree5Src.Activate() }
	go tree5Src.Watch(ctx)

	// Tree6 ← SettingsTree6Dataset
	tree6Src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), SettingsTree6Dataset, gqlsource.FieldsFromColumns(Tree6.Columns(), SettingsTree6Dataset.Fields()))
	tree6Src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	tree6Src.SetAuthFailFn(authstate.Fail)
	Tree6.SetSource(tree6Src)
	if !Tree6.Designer.InDesigner {
		Tree6.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Settings/Tree6"))
	}
	tree6Binding := databinding.Bind(databinding.Config{Source: tree6Src, Filters: nil})
	Tree6.SubscribeReload(tree6Binding.Refresh)
	Tree6.SubscribeUpdate(tree6Binding.Poll)
	tree6ColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{
		0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "rolePermissions", Field: "resource"},
		1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "rolePermissions", Field: "conditions"},
		2: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "rolePermissions", Field: "action"},
		3: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "rolePermissions", Field: "effect"},
	})
	Tree6.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if tree6ColumnOptions.Overflow(col) {
			return nil
		}
		opts := tree6ColumnOptions.FilterOptions(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go tree6ColumnOptions.PrefetchWhen(context.Background(), tree6Src.Activated())
	Tree6.OnAppear = func() { tree6Src.Activate() }
	go tree6Src.Watch(ctx)

	// Tree7 ← SettingsTree7Dataset
	tree7Src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), SettingsTree7Dataset, gqlsource.FieldsFromColumns(Tree7.Columns(), SettingsTree7Dataset.Fields()))
	tree7Src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	tree7Src.SetAuthFailFn(authstate.Fail)
	Tree7.SetSource(tree7Src)
	if !Tree7.Designer.InDesigner {
		Tree7.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Settings/Tree7"))
	}
	tree7Binding := databinding.Bind(databinding.Config{Source: tree7Src, Filters: nil})
	Tree7.SubscribeReload(tree7Binding.Refresh)
	Tree7.SubscribeUpdate(tree7Binding.Poll)
	tree7ColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{
		0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "groupRoles", Field: "name"},
		1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "groupRoles", Field: "template"},
		2: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "groupRoles", Field: "origin"},
	})
	Tree7.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if tree7ColumnOptions.Overflow(col) {
			return nil
		}
		opts := tree7ColumnOptions.FilterOptions(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go tree7ColumnOptions.PrefetchWhen(context.Background(), tree7Src.Activated())
	Tree7.OnAppear = func() { tree7Src.Activate() }
	go tree7Src.Watch(ctx)
}
