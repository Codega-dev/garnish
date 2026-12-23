// Edit this file visually:
//
//	GARNISH_OPEN=pages/groups.glimmer.go go run ./cmd/garnish
package pages

import (
	"context"
	"strings"

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/savedfilters"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (groups *Groups) Build() {
	groups.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	groups.SetStretch(1, 1)
	groups_alert := inputs.NewNotificationList("groups-alert")
	catalog.ApplyVariant(groups_alert, "NotificationList", "Stack")
	groups_alert.MaxVisible = 1
	groups_alert.Open = false
	groups.AddChild(groups_alert)
	groups_toolbar := core.NewBaseWidget("groups-toolbar")
	groups_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	groups_parent := inputs.NewTextInput("groups-parent")
	groups_parent.SetLabel("Parent group ID (optional)")
	groups_parent.SetStretch(1, 0)
	groups_toolbar.AddChild(groups_parent)
	groups_name := inputs.NewTextInput("groups-name")
	groups_name.SetLabel("Name")
	groups_name.SetStretch(1, 0)
	groups_toolbar.AddChild(groups_name)
	groups_add := inputs.NewButton("groups-add", "")
	catalog.ApplyVariant(groups_add, "Button", "Icon")
	groups_add.SetIconName("add")
	groups_add.SetTooltip("Add")
	groups_toolbar.AddChild(groups_add)
	groups_refresh := inputs.NewButton("groups-refresh", "")
	catalog.ApplyVariant(groups_refresh, "Button", "Icon")
	groups_refresh.SetIconName("refresh")
	groups_refresh.SetTooltip("Refresh")
	groups_toolbar.AddChild(groups_refresh)
	groups_request_access := inputs.NewButton("groups-request-access", "Request access")
	catalog.ApplyVariant(groups_request_access, "Button", "Outlined")
	groups_request_access.SetVisible(false)
	groups_toolbar.AddChild(groups_request_access)
	groups.AddChild(groups_toolbar)
	groups_tree := inputs.NewTree("groups-tree")
	groups_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true, Sortable: true, Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "Path", Sizing: inputs.ColumnFixed, Width: 100, Resizable: true, Sortable: true, Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "Handle", Resizable: true, Sortable: true, Editor: inputs.CellEditor{Kind: inputs.EditText}}})
	groups_tree.SuppressHierarchy = true
	groups_tree.Deletable = true
	groups_tree.Insertable = true
	groups_tree.StickyHeader = true
	groups_tree.FlatHeader = true
	groups_tree.ShowSort = true
	groups_tree.ShowColumnType = true
	groups_tree.ShowFilter = true
	groups_tree.ReorderableColumns = true
	groups_tree.SetStretch(1, 1)
	groups.AddChild(groups_tree)
	groups_exceptions_label := inputs.NewLabel("groups-exceptions-label", "Exception roles")
	groups_exceptions_label.SetVisible(false)
	groups_exceptions_label.Typography = theme.UITextStyleTitle
	groups.AddChild(groups_exceptions_label)
	groups_exceptions := inputs.NewTree("groups-exceptions")
	groups_exceptions.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Request", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Member", Resizable: true, Sortable: true}})
	groups_exceptions.SetVisible(false)
	groups_exceptions.SuppressHierarchy = true
	groups_exceptions.ShowFilter = true
	groups_exceptions.SetStretch(1, 0)
	groups.AddChild(groups_exceptions)
	groups_fold := inputs.NewButton("groups-fold", "Fold into…")
	catalog.ApplyVariant(groups_fold, "Button", "Text")
	groups_fold.SetVisible(false)
	groups.AddChild(groups_fold)

	// Wires
	groups_add.SubscribeClicked(func() { groups.addGroup() })
	groups_refresh.SubscribeClicked(func() { groups.connect() })
	groups_tree.SubscribeDeleteError(func(v string) { groups_alert.ShowError(v) })
	groups_request_access.SubscribeClicked(func() { groups.openRequestAccess() })
	groups_tree.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { groups.syncRequestAccess() })
	groups_tree.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { groups.refreshExceptions() })
	groups_exceptions.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { groups.syncFold() })
	groups_fold.SubscribeClicked(func() { groups.openFold() })

	// Data
	groups.bindData()
}

// Data bindings — authored in the designer's Data tab. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var GroupsTreeDataset = models.Dataset{
	Name:    "groupsTree",
	Target:  "groups-tree",
	Op:      ops.TableQuery{Field: "groups"},
	Columns: []models.ColumnBinding{{Field: "name"}, {Field: "path"}, {Field: "handle"}},
}

// bindData wires this page's datasets to their widgets — generated from
// the Data tab; re-generated on every save.
func (groups *Groups) bindData() {
	cfg := appsettings.Load()
	ctx, cancel := context.WithCancel(context.Background())
	groups.AddUnmountCancel(cancel)

	groups_tree, _ := core.FindByID(groups, "groups-tree").(*inputs.Tree)

	// groups-tree ← GroupsTreeDataset
	groupsTreeSrc := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), GroupsTreeDataset, gqlsource.FieldsFromColumns(groups_tree.Columns(), GroupsTreeDataset.Fields()))
	groupsTreeSrc.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	groupsTreeSrc.SetAuthFailFn(authstate.Fail)
	groups_tree.SetSource(groupsTreeSrc)
	if !groups_tree.Designer.InDesigner {
		groups_tree.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Groups/groups-tree"))
	}
	groupsTreeBinding := databinding.Bind(databinding.Config{Source: groupsTreeSrc, Filters: nil})
	groups_tree.SubscribeReload(groupsTreeBinding.Refresh)
	groups_tree.SubscribeUpdate(groupsTreeBinding.Poll)
	groups_treeWriteFields := map[string]string{"name": "name", "path": "path", "handle": "handle"}
	groups_treeMutator := gqlsource.Mutator{
		UpdateByField: func(n *inputs.TreeNode, field, text string) {
			f := groups_treeWriteFields[field]
			if f == "" {
				return
			}
			id := string(groups_tree.RowKeyOf(n))
			gqlsource.SetRecordValue(n.Record, f, text)
			go func() {
				if err := groupsTreeSrc.Update(context.Background(), id, map[string]any{f: text}); err != nil {
					groups_tree.Reload()
				}
			}()
		},
		Insert: func(cells []string, done func(ok bool)) {
			fields := map[string]any{}
			for i, f := range GroupsTreeDataset.Fields() {
				if i < len(cells) && f != "" {
					fields[f] = cells[i]
				}
			}
			go func() {
				_, err := groupsTreeSrc.Create(context.Background(), fields)
				done(err == nil)
			}()
		},
	}
	groups_treeMutator.Update = func(n *inputs.TreeNode, col int, text string) {
		if fs := GroupsTreeDataset.Fields(); col >= 0 && col < len(fs) {
			groups_treeMutator.UpdateField(n, fs[col], text)
		}
	}
	groups_tree.Mutator = groups_treeMutator
	groups_tree.OnAppear = func() { groupsTreeSrc.Activate() }
	go groupsTreeSrc.Watch(ctx)
}

// accessClient builds the accessrequests client from app settings: the
// request-access and exceptions flows share it.
func accessClient() (*accessrequests.Client, error) {
	cfg := appsettings.Load()
	return accessrequests.New(cfg.ServerURL, cfg.DataToken())
}

// selectedGroupID reports the picked group row's id, or "" when nothing
// is picked.
func (groups *Groups) selectedGroupID() string {
	tree, _ := core.FindByID(groups, "groups-tree").(*inputs.Tree)
	if tree == nil {
		return ""
	}
	return string(tree.SelectedRowKey())
}

// groupAlert shows a page-level message on the groups alert strip.
func (groups *Groups) groupAlert(msg string) {
	alert, _ := core.FindByID(groups, "groups-alert").(*inputs.NotificationList)
	if alert == nil {
		return
	}
	if strings.TrimSpace(msg) == "" {
		alert.Open = false
		return
	}
	alert.ShowError(msg)
}

// syncRequestAccess shows "Request access" only for a group the caller
// can see but holds no role in. A member sees nothing but the working
// toolbar — never a dead control.
func (groups *Groups) syncRequestAccess() {
	btn, _ := core.FindByID(groups, "groups-request-access").(*inputs.Button)
	if btn == nil {
		return
	}
	id := groups.selectedGroupID()
	if strings.TrimSpace(id) == "" {
		btn.SetVisible(false)
		return
	}
	client, err := accessClient()
	if err != nil {
		btn.SetVisible(false)
		return
	}
	go func() {
		mine, err := client.MyMemberships(context.Background(), id)
		if err != nil || len(mine) > 0 {
			btn.SetVisible(false)
			return
		}
		btn.SetVisible(true)
	}()
}

// openRequestAccess opens the request-access dialog for the picked group:
// the roles defined in that group (name, the plugin template it came
// from, a warning badge when the role carries deny rules) and a "none of
// these fit" branch that collects a wanted resource and action list.
// Submitting files an AccessRequests ticket in that group.
func (groups *Groups) openRequestAccess() {
	groupID := groups.selectedGroupID()
	if strings.TrimSpace(groupID) == "" {
		return
	}
	tree, _ := core.FindByID(groups, "groups-tree").(*inputs.Tree)
	groupName := groupID
	if tree != nil {
		if name := tree.SelectedRowField("name"); strings.TrimSpace(name) != "" {
			groupName = name
		}
	}
	client, err := accessClient()
	if err != nil {
		groups.groupAlert("not connected: " + err.Error())
		return
	}
	go func() {
		roles, err := client.ListRoles(context.Background(), groupID)
		if err != nil {
			groups.groupAlert("roles failed: " + err.Error())
			return
		}
		groups.requestDialog(groupID, groupName, roles)
	}()
}

// requestDialog builds the role picker: one row per role with its
// template origin and deny warning, plus the grants branch. With no
// roles in the group only the branch shows — never an empty picker.
func (groups *Groups) requestDialog(groupID, groupName string, roles []accessrequests.Role) {
	dlg := dialogs.NewDialog("groups-request-access-dialog")
	dlg.Title = "Request access to " + groupName
	dlg.SetParent(groups)

	body := NewGroupsRequestBody("groups-request-body", roles)

	dlg.SetContent(body)
	cancel := inputs.NewButton("groups-request-cancel", "Cancel")
	catalog.ApplyVariant(cancel, "Button", "Text")
	cancel.SubscribeClicked(func() { dlg.Close() })
	submit := inputs.NewButton("groups-request-submit", "Submit request")
	catalog.ApplyVariant(submit, "Button", "Filled")
	submit.SubscribeClicked(func() {
		resource, action, picked := body.Resource(), body.Action(), body.Picked()
		status := body.Status()
		if strings.TrimSpace(picked) != "" && resource == "" && action == "" {
			name := picked
			for _, r := range roles {
				if r.ID == picked {
					name = r.Name
				}
			}
			go groups.fileRoleRequest(dlg, status, groupID, picked, name)
			return
		}
		if resource == "" || action == "" {
			status.SetText("pick a role, or name both a resource and an action")
			return
		}
		go groups.fileGrantsRequest(dlg, status, groupID, resource, action)
	})
	dlg.AddAction(cancel)
	dlg.AddAction(submit)
	b := groups.Bounds()
	dlg.Show(b.W, b.H)
}

func (groups *Groups) fileRoleRequest(dlg *dialogs.Dialog, status *inputs.Label, groupID, roleID, roleName string) {
	client, err := accessClient()
	if err != nil {
		status.SetText("not connected: " + err.Error())
		return
	}
	id, err := client.FileRoleRequest(context.Background(), groupID, roleID, roleName)
	if err != nil {
		status.SetText("file failed: " + err.Error())
		return
	}
	_ = id
	dlg.Close()
	groups.groupAlert("")
}

func (groups *Groups) fileGrantsRequest(dlg *dialogs.Dialog, status *inputs.Label, groupID, resource, action string) {
	client, err := accessClient()
	if err != nil {
		status.SetText("not connected: " + err.Error())
		return
	}
	id, err := client.FileGrantsRequest(context.Background(), groupID,
		"access to "+action+" "+resource,
		[]accessrequests.Grant{{Resource: resource, Action: action}})
	if err != nil {
		status.SetText("file failed: " + err.Error())
		return
	}
	_ = id
	dlg.Close()
	groups.groupAlert("")
}

// refreshExceptions lists the exception roles (origin set) under the
// picked group separately, with the request they came from and their
// single member. The section hides when there are none.
func (groups *Groups) refreshExceptions() {
	label, _ := core.FindByID(groups, "groups-exceptions-label").(*inputs.Label)
	list, _ := core.FindByID(groups, "groups-exceptions").(*inputs.Tree)
	fold, _ := core.FindByID(groups, "groups-fold").(*inputs.Button)
	groupID := groups.selectedGroupID()
	if label == nil || list == nil || fold == nil || strings.TrimSpace(groupID) == "" {
		return
	}
	client, err := accessClient()
	if err != nil {
		return
	}
	go func() {
		roles, err := client.ListRoles(context.Background(), groupID)
		if err != nil {
			return
		}
		type row struct {
			role   accessrequests.Role
			member string
		}
		var rows []row
		for _, r := range roles {
			if !r.Exception() {
				continue
			}
			member := ""
			members, err := client.RoleMembers(context.Background(), r.ID)
			if err == nil && len(members) > 0 {
				member = members[0].Name
			}
			rows = append(rows, row{role: r, member: member})
		}
		if len(rows) == 0 {
			label.Base().SetVisible(false)
			list.Base().SetVisible(false)
			fold.Base().SetVisible(false)
			return
		}
		label.Base().SetVisible(true)
		list.Base().SetVisible(true)
		root := &inputs.TreeNode{Expanded: true}
		for _, rw := range rows {
			root.Children = append(root.Children, &inputs.TreeNode{
				Label: rw.role.Name,
				Texts: []string{rw.role.Origin, rw.member},
				Record: map[string]any{
					"id": rw.role.ID, "name": rw.role.Name,
				},
			})
		}
		list.SetRoot(root)
		groups.syncFold()
	}()
}

// syncFold shows "Fold into…" only when the picked exception has target
// roles to fold into: a Fold button with no targets is hidden, not
// disabled.
func (groups *Groups) syncFold() {
	fold, _ := core.FindByID(groups, "groups-fold").(*inputs.Button)
	list, _ := core.FindByID(groups, "groups-exceptions").(*inputs.Tree)
	if fold == nil || list == nil {
		return
	}
	if strings.TrimSpace(string(list.SelectedRowKey())) == "" {
		fold.Base().SetVisible(false)
		return
	}
	groupID := groups.selectedGroupID()
	client, err := accessClient()
	if err != nil {
		fold.Base().SetVisible(false)
		return
	}
	go func() {
		roles, err := client.ListRoles(context.Background(), groupID)
		if err != nil {
			fold.Base().SetVisible(false)
			return
		}
		for _, r := range roles {
			if !r.Exception() {
				fold.Base().SetVisible(true)
				return
			}
		}
		fold.Base().SetVisible(false)
	}()
}

// openFold opens the fold dialog for the picked exception: it extends a
// chosen role with the exception's rules, moves the membership, and
// deletes the exception role. The blast-radius line appears before
// confirmation, confirmed against the target role's member count.
func (groups *Groups) openFold() {
	list, _ := core.FindByID(groups, "groups-exceptions").(*inputs.Tree)
	if list == nil {
		return
	}
	exceptionID := string(list.SelectedRowKey())
	if strings.TrimSpace(exceptionID) == "" {
		return
	}
	groupID := groups.selectedGroupID()
	client, err := accessClient()
	if err != nil {
		groups.groupAlert("not connected: " + err.Error())
		return
	}
	go func() {
		roles, err := client.ListRoles(context.Background(), groupID)
		if err != nil {
			groups.groupAlert("roles failed: " + err.Error())
			return
		}
		var exception accessrequests.Role
		var targets []accessrequests.Role
		for _, r := range roles {
			if r.ID == exceptionID {
				exception = r
			} else if !r.Exception() {
				targets = append(targets, r)
			}
		}
		if len(targets) == 0 {
			groups.groupAlert("no target roles to fold into")
			return
		}
		rules, err := client.RoleRules(context.Background(), exceptionID)
		if err != nil {
			groups.groupAlert("rules failed: " + err.Error())
			return
		}
		groups.foldDialog(client, exception, targets, rules)
	}()
}

// foldDialog builds the target picker: choosing a role shows the
// blast-radius line before the admin confirms, and confirming folds the
// exception (extends the target, moves the membership, deletes the
// exception role).
func (groups *Groups) foldDialog(client *accessrequests.Client, exception accessrequests.Role, targets []accessrequests.Role, rules []accessrequests.Grant) {
	dlg := dialogs.NewDialog("groups-fold-dialog")
	dlg.Title = "Fold " + exception.Name + " into…"
	dlg.SetParent(groups)

	body := NewGroupsFoldBody("groups-fold-body", targets)
	dlg.SetContent(body)

	blast, status := body.Blast(), body.Status()
	picked := ""
	body.Picker().SubscribeChanged(func(inputs.ComboChangeEvent) {
		target, ok := body.Target()
		if !ok {
			picked = ""
			blast.SetText("")
			return
		}
		picked = target.ID
		line, err := client.BlastRadiusLine(context.Background(), rules, target.ID, target.Name)
		if err != nil {
			blast.SetText("count failed: " + err.Error())
			return
		}
		blast.SetText(line)
	})
	cancel := inputs.NewButton("groups-fold-cancel", "Cancel")
	catalog.ApplyVariant(cancel, "Button", "Text")
	cancel.SubscribeClicked(func() { dlg.Close() })
	confirm := inputs.NewButton("groups-fold-confirm", "Fold")
	catalog.ApplyVariant(confirm, "Button", "Filled")
	confirm.SubscribeClicked(func() {
		if strings.TrimSpace(picked) == "" {
			status.SetText("pick a target role first")
			return
		}
		go func(targetID string) {
			res, err := client.FoldException(context.Background(), exception.ID, targetID)
			if err != nil {
				status.SetText("fold failed: " + err.Error())
				return
			}
			_ = res
			dlg.Close()
			groups.refreshExceptions()
		}(picked)
	})
	dlg.AddAction(cancel)
	dlg.AddAction(confirm)
	b := groups.Bounds()
	dlg.Show(b.W, b.H)
}
