package pages

import (
	"context"
	"fmt"
	"strings"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// AccessRoleEditor edits one role's rules on a grid: one block per
// catalog section, a selected cell with a No rule / Allow / Deny switch,
// the summary sentences and a save status. Conditional cells are shown
// read-only. Roles omni manages (system_admin, plugin:*, request:*) open
// read-only.
//
// **invariant:** the editor only writes through DiffRules; a refusal
// reports the server's reason, how many changes landed first, and the
// role is reloaded.
type AccessRoleEditor struct {
	*core.BaseWidget

	title       *inputs.Label
	chips       *inputs.Container
	templateMsg *inputs.Label
	readonlyMsg *inputs.Label
	grid        *inputs.Container
	detail      *inputs.Label
	switchGroup *inputs.ButtonGroup
	condMsg     *inputs.Label
	summary     *inputs.Container
	status      *inputs.Label
	errLabel    *inputs.Label
	discardBtn  *inputs.Button
	saveBtn     *inputs.Button

	onError func(string)
	onBack  func()

	client func() (*access.Client, error)
	schema func() (*schemaadmin.Client, error)

	roleID      string
	detail_     access.RoleDetail
	groupPath   string
	catalog     access.Catalog
	original    access.Grid
	edited      access.Grid
	selected    *access.Row
	selectedAct string
	hasFixed    bool
	fixed       *editorFixture
}

// editorFixture stages a catalog, role and member count for tests.
type editorFixture struct {
	catalog access.Catalog
	detail  access.RoleDetail
	path    string
}

// NewAccessRoleEditor builds the editor.
func NewAccessRoleEditor() *AccessRoleEditor {
	e := &AccessRoleEditor{BaseWidget: core.NewBaseWidget("access-role-editor")}
	e.Build()
	e.title, _ = core.FindByID(e, "editor-title").(*inputs.Label)
	e.chips, _ = core.FindByID(e, "editor-chips").(*inputs.Container)
	e.templateMsg, _ = core.FindByID(e, "editor-template").(*inputs.Label)
	e.readonlyMsg, _ = core.FindByID(e, "editor-readonly").(*inputs.Label)
	e.grid, _ = core.FindByID(e, "editor-grid").(*inputs.Container)
	e.detail, _ = core.FindByID(e, "editor-detail").(*inputs.Label)
	e.switchGroup, _ = core.FindByID(e, "editor-switch").(*inputs.ButtonGroup)
	e.condMsg, _ = core.FindByID(e, "editor-conditional").(*inputs.Label)
	e.summary, _ = core.FindByID(e, "editor-summary").(*inputs.Container)
	e.status, _ = core.FindByID(e, "editor-status").(*inputs.Label)
	e.errLabel, _ = core.FindByID(e, "editor-error").(*inputs.Label)
	e.discardBtn, _ = core.FindByID(e, "editor-discard").(*inputs.Button)
	e.saveBtn, _ = core.FindByID(e, "editor-save").(*inputs.Button)
	e.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	e.schema = func() (*schemaadmin.Client, error) {
		cfg := appsettings.Load()
		return schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	}
	return e
}

// setFixture stages catalog, role and group path for a test.
func (e *AccessRoleEditor) setFixture(cat access.Catalog, d access.RoleDetail, path string) {
	e.hasFixed = true
	e.fixed = &editorFixture{catalog: cat, detail: d, path: path}
}

// Open loads a role and its catalog, then shows the editor.
func (e *AccessRoleEditor) Open(roleID, groupPath string) {
	e.roleID = roleID
	e.groupPath = groupPath
	if e.hasFixed && e.fixed != nil {
		e.show(e.fixed.catalog, e.fixed.detail, e.fixed.path)
		return
	}
	client, err := e.client()
	if err != nil {
		e.fail(err.Error())
		return
	}
	sc, err := e.schema()
	if err != nil {
		e.fail(err.Error())
		return
	}
	go func() {
		inputs, err := client.LoadCatalogInputs(context.Background(), sc)
		if err != nil {
			e.fail(err.Error())
			return
		}
		detail, err := client.LoadRole(context.Background(), roleID)
		if err != nil {
			e.fail(err.Error())
			return
		}
		if e.roleID != roleID {
			return
		}
		e.show(access.BuildCatalog(inputs), detail, groupPath)
	}()
}

func (e *AccessRoleEditor) show(cat access.Catalog, d access.RoleDetail, path string) {
	e.catalog = cat
	e.detail_ = d
	e.groupPath = path
	e.original = access.GridFromRules(cat, d.Rules)
	e.edited = cloneGrid(e.original)
	e.selected = nil
	e.selectedAct = ""
	e.render()
}

func cloneGrid(g access.Grid) access.Grid {
	cells := make(map[access.CellKey]access.Cell, len(g.Resolved))
	for k, v := range g.Resolved {
		cells[k] = v
	}
	return access.Grid{Catalog: g.Catalog, Resolved: cells, Rules: append([]access.Rule(nil), g.Rules...), Other: append([]access.Rule(nil), g.Other...)}
}

func (e *AccessRoleEditor) readOnlyReason() string {
	if e.detail_.Name == "system_admin" {
		return "The operator role is not edited here."
	}
	if strings.HasPrefix(e.detail_.Name, "plugin:") || strings.HasPrefix(e.detail_.Name, "request:") {
		return "omni manages this role: it changes when the plugin's access request is approved."
	}
	return ""
}

func sectionActions(s access.Section) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range s.Rows {
		for _, a := range r.Actions {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}

func (e *AccessRoleEditor) selectCell(r access.Row, action, section string) {
	e.selected = &r
	e.selectedAct = action
	e.renderDetail()
}

func (e *AccessRoleEditor) renderDetail() {
	if e.selected == nil {
		if e.detail != nil {
			e.detail.SetText("")
		}
		if e.condMsg != nil {
			e.condMsg.SetVisible(false)
		}
		if e.switchGroup != nil {
			e.switchGroup.SetVisible(e.readOnlyReason() == "")
		}
		return
	}
	section := sectionFor(e.catalog, e.selected.Resource)
	if e.detail != nil {
		e.detail.SetText(e.selected.Label + ": " + access.ColumnTitle(section, e.selectedAct))
	}
	cell, _ := e.edited.CellFor(e.selected.Resource, e.selectedAct)
	if e.condMsg != nil {
		e.condMsg.SetVisible(cell.Conditional && e.readOnlyReason() == "")
	}
	if e.switchGroup != nil {
		e.switchGroup.SetVisible(!cell.Conditional && e.readOnlyReason() == "")
		if !cell.Conditional {
			e.switchGroup.Select(stateIndex(cell.State))
		}
	}
}

func stateIndex(s access.CellState) int {
	switch s {
	case access.CellAllow:
		return 1
	case access.CellDeny:
		return 2
	}
	return 0
}

func sectionFor(cat access.Catalog, resource string) string {
	for _, s := range cat.Sections {
		for _, r := range s.Rows {
			if r.Resource == resource {
				return s.Name
			}
		}
	}
	return ""
}

func (e *AccessRoleEditor) onSwitch(idx int) {
	if e.selected == nil || e.readOnlyReason() != "" {
		return
	}
	cell, _ := e.edited.CellFor(e.selected.Resource, e.selectedAct)
	if cell.Conditional {
		return
	}
	state := access.CellNone
	if idx == 1 {
		state = access.CellAllow
	} else if idx == 2 {
		state = access.CellDeny
	}
	// Preserve Conditional flag (none here) and set the state.
	e.edited.Resolved[access.CellKeyFor(e.selected.Resource, e.selectedAct)] = access.Cell{State: state}
	e.renderGrid()
	e.renderSummary()
	e.renderStatus()
}

func (e *AccessRoleEditor) renderStatus() {
	if e.status == nil {
		return
	}
	if len(access.DiffRules(e.original, e.edited)) == 0 {
		e.status.SetText("No unsaved changes.")
		return
	}
	if e.detail_.MemberCount == 0 {
		e.status.SetText("Unsaved changes. Nobody holds this role yet.")
		return
	}
	e.status.SetText(fmt.Sprintf("Unsaved changes. Saving ends the open sessions of the %d people who hold this role; they sign in again.", e.detail_.MemberCount))
}

func (e *AccessRoleEditor) goBack() {
	if e.onBack != nil {
		e.onBack()
	}
}

func (e *AccessRoleEditor) discard() {
	e.edited = cloneGrid(e.original)
	e.selected = nil
	e.render()
}

func (e *AccessRoleEditor) save() {
	if e.readOnlyReason() != "" {
		return
	}
	client, err := e.client()
	if err != nil {
		e.fail(err.Error())
		return
	}
	changes := access.DiffRules(e.original, e.edited)
	if len(changes) == 0 {
		return
	}
	go func() {
		applied, err := client.ApplyChanges(context.Background(), e.detail_.ID, changes)
		if err != nil {
			if e.errLabel != nil {
				e.errLabel.SetText(fmt.Sprintf("%s — %d change(s) were saved before it.", err.Error(), len(applied)))
			}
			// Reload the role.
			if d, err2 := client.LoadRole(context.Background(), e.detail_.ID); err2 == nil {
				e.show(e.catalog, d, e.groupPath)
			}
			return
		}
		if d, err2 := client.LoadRole(context.Background(), e.detail_.ID); err2 == nil {
			e.show(e.catalog, d, e.groupPath)
		}
	}()
}

func (e *AccessRoleEditor) fail(msg string) {
	if e.onError != nil {
		e.onError(msg)
	}
}
