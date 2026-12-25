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
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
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
	cells := make(map[access.CellKey]access.Cell, len(g.Cells))
	for k, v := range g.Cells {
		cells[k] = v
	}
	return access.Grid{Catalog: g.Catalog, Cells: cells, Rules: append([]access.Rule(nil), g.Rules...), Other: append([]access.Rule(nil), g.Other...)}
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

func (e *AccessRoleEditor) render() {
	if e.title != nil {
		e.title.SetText(e.detail_.Name)
	}
	if e.chips != nil {
		e.chips.ClearChildren()
		e.chips.AddChild(inputs.NewStatusChip("editor-chip-group", "Role in "+e.groupPath, "", inputs.ToneNeutral))
		e.chips.AddChild(inputs.NewStatusChip("editor-chip-held", fmt.Sprintf("Held by %d people", e.detail_.MemberCount), "", inputs.ToneNeutral))
		if e.detail_.Template != "" {
			e.chips.AddChild(inputs.NewStatusChip("editor-chip-template", "From template "+e.detail_.Template, "", inputs.ToneNeutral))
		}
		e.chips.SetVisible(true)
	}
	if e.templateMsg != nil {
		if e.detail_.Template != "" {
			e.templateMsg.SetText("This role comes from a module template. Enabling the module again resets its rules to the template.")
			e.templateMsg.SetVisible(true)
		} else {
			e.templateMsg.SetVisible(false)
		}
	}
	ro := e.readOnlyReason()
	if e.readonlyMsg != nil {
		if ro != "" {
			e.readonlyMsg.SetText(ro)
			e.readonlyMsg.SetVisible(true)
		} else {
			e.readonlyMsg.SetVisible(false)
		}
	}
	if e.discardBtn != nil {
		e.discardBtn.SetVisible(ro == "")
	}
	if e.saveBtn != nil {
		e.saveBtn.SetVisible(ro == "")
	}
	if e.switchGroup != nil {
		e.switchGroup.SetVisible(ro == "" && e.selected != nil)
	}
	e.renderGrid()
	e.renderDetail()
	e.renderSummary()
	e.renderStatus()
}

func (e *AccessRoleEditor) renderGrid() {
	if e.grid == nil {
		return
	}
	e.grid.ClearChildren()
	e.grid.SetVisible(true)
	for _, s := range e.catalog.Sections {
		e.grid.AddChild(inputs.NewLabel("editor-section-"+strings.ToLower(s.Name), s.Name))
		actions := sectionActions(s)
		// Header row.
		header := inputs.NewContainer("editor-hdr-" + strings.ToLower(s.Name))
		header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		header.AddChild(inputs.NewLabel("editor-hdr-res-"+strings.ToLower(s.Name), "Resource"))
		for _, a := range actions {
			header.AddChild(inputs.NewLabel("editor-hdr-"+a+"-"+strings.ToLower(s.Name), access.ColumnTitle(s.Name, a)))
		}
		e.grid.AddChild(header)
		for _, r := range s.Rows {
			row := inputs.NewContainer("editor-row-" + r.Resource)
			row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
			row.AddChild(inputs.NewLabel("editor-label-"+r.Resource, r.Label))
			for _, a := range actions {
				row.AddChild(e.cellButton(r, a, s.Name))
			}
			e.grid.AddChild(row)
		}
	}
	if len(e.edited.Other) > 0 {
		e.grid.AddChild(inputs.NewLabel("editor-section-other", "Other rules"))
		for _, ru := range e.edited.Other {
			e.grid.AddChild(inputs.NewLabel("editor-other-"+ru.ID, ru.Resource+" "+ru.Action+" "+ru.Effect))
		}
	}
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

func (e *AccessRoleEditor) cellButton(r access.Row, action, section string) core.Widget {
	has := false
	for _, a := range r.Actions {
		if a == action {
			has = true
		}
	}
	if !has {
		return inputs.NewLabel("editor-empty-"+r.Resource+"-"+action, "")
	}
	cell, _ := e.edited.CellFor(r.Resource, action)
	b := inputs.NewButton("editor-cell-"+r.Resource+"-"+action, "")
	b.SetVariant(theme.ButtonText)
	switch cell.State {
	case access.CellAllow:
		b.SetIconName(theme.IconCheck)
	case access.CellDeny:
		b.SetIconName(theme.IconClose)
		b.SetTooltip("deny")
	}
	if cell.Conditional {
		b.SetTooltip("if")
	}
	b.SubscribeClicked(func() { e.selectCell(r, action, section) })
	return b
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
	e.edited.Cells[access.CellKeyFor(e.selected.Resource, e.selectedAct)] = access.Cell{State: state}
	e.renderGrid()
	e.renderSummary()
	e.renderStatus()
}

func (e *AccessRoleEditor) renderSummary() {
	if e.summary == nil {
		return
	}
	e.summary.ClearChildren()
	for _, s := range access.Summary(e.edited) {
		e.summary.AddChild(inputs.NewLabel("editor-summary-line", s))
	}
	e.summary.SetVisible(true)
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
