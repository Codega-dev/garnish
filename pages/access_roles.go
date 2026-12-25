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
	treeSrc   *inputs.SliceSource[accessRoleRow]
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

// accessRoleRow is one row of the roles tree: a section subheader or a role.
type accessRoleRow struct {
	key       string
	label     string
	subheader bool
	role      access.RoleSummary
}

func (r accessRoleRow) keyOf() inputs.RowKey {
	if r.subheader {
		return inputs.RowKey(r.key)
	}
	return inputs.RowKey(r.role.ID)
}

func (r accessRoleRow) toRow() inputs.Row {
	if r.subheader {
		return inputs.Row{Key: inputs.RowKey(r.key), Label: r.label, Subheader: true}
	}
	return inputs.Row{Key: inputs.RowKey(r.role.ID), Label: r.role.Name, NoDelete: true, Record: map[string]any{"role": r.role}}
}

// NewAccessRoles builds the roles composite.
func NewAccessRoles() *AccessRoles {
	p := &AccessRoles{BaseWidget: core.NewBaseWidget("access-roles")}
	p.Build()
	p.tree, _ = core.FindByID(p, "roles-tree").(*inputs.Tree)
	if p.tree != nil {
		p.tree.CellFor = p.cellFor
		p.treeSrc = &inputs.SliceSource[accessRoleRow]{
			Key: func(r accessRoleRow) inputs.RowKey { return r.keyOf() },
			Row: func(r accessRoleRow) inputs.Row { return r.toRow() },
		}
		p.tree.SetSource(p.treeSrc)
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
	items := []accessRoleRow{{key: "section:roles", label: "Roles", subheader: true}}
	for _, r := range regular {
		items = append(items, accessRoleRow{label: r.Name, role: r})
	}
	if len(exceptions) > 0 {
		items = append(items, accessRoleRow{key: "section:exceptions", label: "Exceptions", subheader: true})
		for _, r := range exceptions {
			items = append(items, accessRoleRow{label: r.Name, role: r})
		}
	}
	if p.treeSrc != nil {
		p.treeSrc.Items = items
		p.treeSrc.Reload()
	}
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
