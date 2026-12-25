package pages

import (
	"context"
	"fmt"
	"strings"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// AccessRoles lists the roles defined in a group: regular roles under
// "Roles" and exception roles (origin set) under "Exceptions". Each row
// shows the role name, a template chip, the member count and a deny
// warning chip, with "Open" and — for a role nobody holds that omni does
// not manage — "Delete". A "New role" button creates a role in the group.
//
// **invariant:** opening a role replaces this composite with the editor;
// the roles list itself never edits rules.
type AccessRoles struct {
	*core.BaseWidget

	tree      *inputs.Tree
	newDialog *dialogs.Dialog
	newInput  *inputs.TextInput
	newErr    *inputs.Label
	delDialog *dialogs.Dialog
	delMsg    *inputs.Label

	onError func(string)
	onOpen  func(access.RoleSummary)

	client   func() (*access.Client, error)
	groupID  string
	roles    []access.RoleSummary
	hasFixed bool
	fixed    []access.RoleSummary
	pending  access.RoleSummary
}

// NewAccessRoles builds the roles composite.
func NewAccessRoles() *AccessRoles {
	p := &AccessRoles{BaseWidget: core.NewBaseWidget("access-roles")}
	p.Build()
	p.tree, _ = core.FindByID(p, "roles-tree").(*inputs.Tree)
	if p.tree != nil {
		p.tree.CellFor = p.cellFor
		p.tree.SetSource(emptyTreeSource())
	}
	p.newDialog, _ = core.FindByID(p, "roles-new-dialog").(*dialogs.Dialog)
	p.newInput, _ = core.FindByID(p, "roles-new-input").(*inputs.TextInput)
	p.newErr, _ = core.FindByID(p, "roles-new-error").(*inputs.Label)
	p.delDialog, _ = core.FindByID(p, "roles-delete-confirm").(*dialogs.Dialog)
	p.delMsg, _ = core.FindByID(p, "roles-delete-msg").(*inputs.Label)
	p.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	return p
}

// setData fixes the roles for a test; ShowGroup then renders from this data.
func (p *AccessRoles) setData(roles []access.RoleSummary) {
	p.hasFixed = true
	p.fixed = append([]access.RoleSummary(nil), roles...)
}

// ShowGroup loads and shows the roles defined in one group.
func (p *AccessRoles) ShowGroup(groupID string) {
	p.groupID = groupID
	if p.hasFixed {
		p.render(p.fixed)
		return
	}
	client, err := p.client()
	if err != nil {
		p.fail(err.Error())
		return
	}
	go func() {
		roles, err := client.ListRoles(context.Background(), groupID)
		if err != nil {
			p.fail(err.Error())
			return
		}
		if p.groupID != groupID {
			return
		}
		p.render(roles)
	}()
}

func (p *AccessRoles) render(roles []access.RoleSummary) {
	if p.tree == nil {
		return
	}
	p.roles = roles
	var regular, exceptions []access.RoleSummary
	for _, r := range roles {
		if r.GroupID != p.groupID {
			continue
		}
		if r.Exception() {
			exceptions = append(exceptions, r)
		} else {
			regular = append(regular, r)
		}
	}
	root := &inputs.TreeNode{Expanded: true}
	root.Children = append(root.Children, &inputs.TreeNode{Label: "Roles", IsSubheader: true})
	for _, r := range regular {
		root.Children = append(root.Children, roleNode(r))
	}
	if len(exceptions) > 0 {
		root.Children = append(root.Children, &inputs.TreeNode{Label: "Exceptions", IsSubheader: true})
		for _, r := range exceptions {
			root.Children = append(root.Children, roleNode(r))
		}
	}
	p.tree.SetSource(nil)
	p.tree.SetRoot(root)
}

func roleNode(r access.RoleSummary) *inputs.TreeNode {
	return &inputs.TreeNode{Label: r.Name, NoDelete: true, Record: map[string]any{"role": r}}
}

func (p *AccessRoles) cellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil || node.IsSubheader {
		return nil
	}
	r, ok := node.Record["role"].(access.RoleSummary)
	if !ok {
		return nil
	}
	switch col {
	case 0:
		return inputs.NewLabel("roles-"+r.ID+"-name", r.Name)
	case 1:
		if r.Template == "" {
			return nil
		}
		return inputs.NewStatusChip("roles-"+r.ID+"-template", "Template "+r.Template, "", inputs.ToneNeutral)
	case 2:
		return inputs.NewLabel("roles-"+r.ID+"-held", fmt.Sprintf("%d", r.MemberCount))
	case 3:
		if !r.HasDeny {
			return nil
		}
		return inputs.NewStatusChip("roles-"+r.ID+"-deny", "Has deny rules", "", inputs.ToneWarning)
	case 4:
		open := inputs.NewButton("roles-"+r.ID+"-open", "Open")
		open.SetVariant(theme.ButtonText)
		open.SubscribeClicked(func() { p.openRole(r) })
		if r.MemberCount > 0 || r.Managed() {
			return open
		}
		del := inputs.NewButton("roles-"+r.ID+"-delete", "Delete")
		del.SetVariant(theme.ButtonText)
		del.SubscribeClicked(func() { p.askDelete(r) })
		return newCellBox("roles-"+r.ID+"-actions",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)), open, del)
	}
	return nil
}

func (p *AccessRoles) openRole(r access.RoleSummary) {
	if p.onOpen != nil {
		p.onOpen(r)
	}
}

func (p *AccessRoles) openNew() {
	if p.newErr != nil {
		p.newErr.SetText("")
	}
	if p.newInput != nil {
		p.newInput.SetText("")
	}
	if p.newDialog != nil {
		w, h := pickerBounds(p)
		p.newDialog.Show(w, h)
	}
}

func (p *AccessRoles) cancelNew() {
	if p.newDialog != nil {
		p.newDialog.Close()
	}
}

func validateRoleName(name string) string {
	if name == "" {
		return "Enter a role name."
	}
	if name == "system_admin" {
		return "system_admin is reserved."
	}
	if strings.HasPrefix(name, "plugin:") || strings.HasPrefix(name, "request:") {
		return "Names starting with plugin: or request: are managed by omni."
	}
	return ""
}

func (p *AccessRoles) confirmNew() {
	name := ""
	if p.newInput != nil {
		name = strings.TrimSpace(p.newInput.Text())
	}
	if reason := validateRoleName(name); reason != "" {
		if p.newErr != nil {
			p.newErr.SetText(reason)
		}
		return
	}
	client, err := p.client()
	if err != nil {
		p.fail(err.Error())
		return
	}
	go func() {
		if _, err := client.CreateRole(context.Background(), p.groupID, name); err != nil {
			p.fail(err.Error())
			return
		}
		if p.newDialog != nil {
			p.newDialog.Close()
		}
		p.ShowGroup(p.groupID)
	}()
}

func (p *AccessRoles) askDelete(r access.RoleSummary) {
	p.pending = r
	if p.delMsg != nil {
		p.delMsg.SetText(fmt.Sprintf("Delete the role %s? Nobody holds it.", r.Name))
	}
	if p.delDialog != nil {
		w, h := pickerBounds(p)
		p.delDialog.Show(w, h)
	}
}

func (p *AccessRoles) cancelDelete() {
	if p.delDialog != nil {
		p.delDialog.Close()
	}
}

func (p *AccessRoles) confirmDelete() {
	client, err := p.client()
	if err != nil {
		p.fail(err.Error())
		return
	}
	go func() {
		if err := client.DeleteRole(context.Background(), p.pending.ID); err != nil {
			p.fail(err.Error())
			return
		}
		if p.delDialog != nil {
			p.delDialog.Close()
		}
		p.ShowGroup(p.groupID)
	}()
}

func (p *AccessRoles) fail(msg string) {
	if p.onError != nil {
		p.onError(msg)
	}
}
