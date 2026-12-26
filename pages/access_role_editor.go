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
	"github.com/ricochet2200/glimmer/predicate"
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

	title        *inputs.Label
	chips        *inputs.Container
	chipGroup    *inputs.Chip
	chipHeld     *inputs.Chip
	chipTemplate *inputs.Chip
	templateMsg  *inputs.Label
	readonlyMsg  *inputs.Label
	grid         *inputs.Container
	detail       *inputs.Label
	switchGroup  *inputs.ButtonGroup
	condMsg      *inputs.Label
	condHost     *inputs.Container
	ruleEditor   *inputs.RuleEditor
	condLabel    *inputs.Label
	condAlways   *inputs.Label
	condBlock    *inputs.Label
	condAddBtn   *inputs.Button
	summary      *inputs.Label
	summaryTitle *inputs.Label
	status       *inputs.Label
	errLabel     *inputs.Label
	discardBtn   *inputs.Button
	saveBtn      *inputs.Button
	otherNote    *inputs.Label

	trees     map[string]*inputs.Tree
	sources   map[string]*inputs.SliceSource[editorGridRow]
	otherTree *inputs.Tree
	otherSrc  *inputs.SliceSource[editorOtherRow]

	onError func(string)
	onBack  func()

	client func() (*access.Client, error)
	schema func() (*schemaadmin.Client, error)

	roleID      string
	detail_     access.RoleDetail
	groupPath   string
	groupID     string
	groups      []access.Group
	catalog     access.Catalog
	original    access.Grid
	edited      access.Grid
	selected    *access.Row
	selectedAct string
	// condEditing is true only once the user has started editing a
	// condition for the currently selected cell (a change event from
	// the editor). It gates the incomplete check so an untouched
	// unconditioned cell never blocks Save.
	condEditing bool
	hasFixed    bool
	fixed       *editorFixture
}

// editorGridRow is one stamped row in a section table: a group
// subheader or a catalog row.
type editorGridRow struct {
	key       string
	label     string
	subheader bool
	row       access.Row
	section   string
	hasRow    bool
}

func (r editorGridRow) row_() inputs.Row {
	row := inputs.Row{Key: inputs.RowKey(r.key), Label: r.label, Subheader: r.subheader}
	if r.hasRow {
		row.Record = map[string]any{"row": r.row, "section": r.section}
	}
	return row
}

// editorOtherRow is one rule outside the catalog in editor-other.
type editorOtherRow struct {
	key  string
	rule access.Rule
}

func (r editorOtherRow) row_() inputs.Row {
	return inputs.Row{Key: inputs.RowKey(r.key), Label: r.rule.Resource, Record: map[string]any{"other": r.rule}}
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
	e.chipGroup, _ = core.FindByID(e, "editor-chip-group").(*inputs.Chip)
	e.chipHeld, _ = core.FindByID(e, "editor-chip-held").(*inputs.Chip)
	e.chipTemplate, _ = core.FindByID(e, "editor-chip-template").(*inputs.Chip)
	e.templateMsg, _ = core.FindByID(e, "editor-template").(*inputs.Label)
	e.readonlyMsg, _ = core.FindByID(e, "editor-readonly").(*inputs.Label)
	e.grid, _ = core.FindByID(e, "editor-grid").(*inputs.Container)
	e.detail, _ = core.FindByID(e, "editor-detail").(*inputs.Label)
	e.switchGroup, _ = core.FindByID(e, "editor-switch").(*inputs.ButtonGroup)
	e.condMsg, _ = core.FindByID(e, "editor-conditional").(*inputs.Label)
	e.condHost, _ = core.FindByID(e, "editor-condition").(*inputs.Container)
	e.ruleEditor, _ = core.FindByID(e, "editor-rule-editor").(*inputs.RuleEditor)
	e.condLabel, _ = core.FindByID(e, "editor-condition-label").(*inputs.Label)
	e.condAlways, _ = core.FindByID(e, "editor-condition-always").(*inputs.Label)
	e.condBlock, _ = core.FindByID(e, "editor-condition-blocked").(*inputs.Label)
	e.condAddBtn, _ = core.FindByID(e, "editor-condition-add").(*inputs.Button)
	e.summary, _ = core.FindByID(e, "editor-summary").(*inputs.Label)
	e.summaryTitle, _ = core.FindByID(e, "editor-summary-title").(*inputs.Label)
	e.status, _ = core.FindByID(e, "editor-status").(*inputs.Label)
	e.errLabel, _ = core.FindByID(e, "editor-error").(*inputs.Label)
	e.discardBtn, _ = core.FindByID(e, "editor-discard").(*inputs.Button)
	e.saveBtn, _ = core.FindByID(e, "editor-save").(*inputs.Button)
	e.otherNote, _ = core.FindByID(e, "editor-other-note").(*inputs.Label)
	e.trees = map[string]*inputs.Tree{}
	e.sources = map[string]*inputs.SliceSource[editorGridRow]{}
	for _, id := range []string{"editor-data", "editor-handlers", "editor-channels", "editor-special"} {
		if tr, ok := core.FindByID(e, id).(*inputs.Tree); ok {
			e.trees[id] = tr
			tr.CellFor = e.cellFor
			tr.CellStyleFor = e.cellStyleFor
			src := &inputs.SliceSource[editorGridRow]{
				Key: func(r editorGridRow) inputs.RowKey { return inputs.RowKey(r.key) },
				Row: func(r editorGridRow) inputs.Row { return r.row_() },
			}
			e.sources[id] = src
			tr.SetSource(src)
		}
	}
	if tr, ok := core.FindByID(e, "editor-other").(*inputs.Tree); ok {
		e.otherTree = tr
		tr.CellFor = e.cellFor
		e.otherSrc = &inputs.SliceSource[editorOtherRow]{
			Key: func(r editorOtherRow) inputs.RowKey { return inputs.RowKey(r.key) },
			Row: func(r editorOtherRow) inputs.Row { return r.row_() },
		}
		tr.SetSource(e.otherSrc)
	}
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
	e.condEditing = false
	e.render()
}

func (e *AccessRoleEditor) render() {
	if e.title != nil {
		e.title.SetText(e.detail_.Name)
	}
	if e.chips != nil {
		e.chips.SetVisible(true)
	}
	if e.chipGroup != nil {
		e.chipGroup.SetText("Role in " + e.groupDisplay())
		e.chipGroup.SetVisible(true)
	}
	if e.chipHeld != nil {
		e.chipHeld.SetText(fmt.Sprintf("Held by %d people", e.detail_.MemberCount))
		e.chipHeld.SetVisible(true)
	}
	if e.chipTemplate != nil {
		if e.detail_.Template != "" {
			e.chipTemplate.SetText("From template " + e.detail_.Template)
			e.chipTemplate.SetVisible(true)
		} else {
			e.chipTemplate.SetVisible(false)
		}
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

// groupDisplay renders the editor's group path the way the Access page
// title shows it: names joined by " / ", with a path segment standing in
// when its name is unknown. The editor knows only the path, so segments
// after the first are looked up from the page's group list when the
// editor is driven through Access; standalone fixtures pass a path whose
// segments are already names, or the raw path is shown segment-wise.
func (e *AccessRoleEditor) groupDisplay() string {
	if e.groups != nil {
		return accessTitle(e.groups, e.groupID)
	}
	if e.groupPath == "" {
		return ""
	}
	if strings.Contains(e.groupPath, " / ") {
		return e.groupPath
	}
	// A dotted path with no group list: keep the segments verbatim but
	// drop a leading "system" segment, matching accessTitle.
	segments := strings.Split(e.groupPath, ".")
	if len(segments) > 1 && segments[0] == "system" {
		segments = segments[1:]
	}
	return strings.Join(segments, " / ")
}

func (e *AccessRoleEditor) renderGrid() {
	for _, s := range e.catalog.Sections {
		id := "editor-" + strings.ToLower(s.Name)
		tr, ok := e.trees[id]
		src, ok2 := e.sources[id]
		if !ok || !ok2 {
			continue
		}
		rows := make([]editorGridRow, 0, len(s.Rows)+1)
		lastGroup := ""
		for _, r := range s.Rows {
			if r.Group != "" && r.Group != lastGroup {
				rows = append(rows, editorGridRow{key: fmt.Sprintf("%s-group-%s", id, r.Group), label: r.Group, subheader: true})
				lastGroup = r.Group
			}
			rows = append(rows, editorGridRow{key: fmt.Sprintf("%s-%s", id, r.Resource), label: r.Label, row: r, section: s.Name, hasRow: true})
		}
		src.Items = rows
		src.Reload()
		tr.SetVisible(len(s.Rows) > 0)
	}
	if e.grid != nil {
		e.grid.SetVisible(true)
	}
	if e.otherSrc != nil {
		rows := make([]editorOtherRow, 0, len(e.edited.Other))
		for _, ru := range e.edited.Other {
			rows = append(rows, editorOtherRow{key: "editor-other-" + ru.ID, rule: ru})
		}
		e.otherSrc.Items = rows
		e.otherSrc.Reload()
	}
	if e.otherTree != nil {
		e.otherTree.SetVisible(len(e.edited.Other) > 0)
	}
	if e.otherNote != nil {
		e.otherNote.SetVisible(len(e.edited.Other) > 0)
	}
}

func (e *AccessRoleEditor) renderSummary() {
	if e.summary == nil {
		return
	}
	e.summary.SetText(strings.Join(access.Summary(e.edited), "\n"))
	e.summary.SetVisible(true)
}

func cloneGrid(g access.Grid) access.Grid {
	cells := make(map[access.CellKey]access.Cell, len(g.Resolved))
	for k, v := range g.Resolved {
		cells[k] = v
	}
	return access.Grid{Catalog: g.Catalog, Resolved: cells, Rules: append([]access.Rule(nil), g.Rules...), Other: append([]access.Rule(nil), g.Other...), Tables: g.Tables}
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
	e.condEditing = false
	e.renderGrid()
	e.renderDetail()
}

func (e *AccessRoleEditor) renderDetail() {
	if e.selected == nil {
		e.condEditing = false
		if e.detail != nil {
			e.detail.SetText("Select a cell to change it.")
		}
		if e.condMsg != nil {
			e.condMsg.SetVisible(false)
		}
		if e.switchGroup != nil {
			e.switchGroup.SetVisible(e.readOnlyReason() == "")
		}
		if e.condHost != nil {
			e.condHost.SetVisible(false)
		}
		if e.ruleEditor != nil {
			e.ruleEditor.SetVisible(false)
		}
		if e.condLabel != nil {
			e.condLabel.SetVisible(false)
		}
		if e.condAlways != nil {
			e.condAlways.SetVisible(false)
		}
		if e.condBlock != nil {
			e.condBlock.SetVisible(false)
		}
		if e.condAddBtn != nil {
			e.condAddBtn.SetVisible(false)
		}
		return
	}
	section := sectionFor(e.catalog, e.selected.Resource)
	if e.detail != nil {
		e.detail.SetText(e.selected.Label + ": " + access.ColumnTitle(section, e.selectedAct))
	}
	cell, _ := e.edited.CellFor(e.selected.Resource, e.selectedAct)
	if e.condMsg != nil {
		e.condMsg.SetVisible(cell.Conditional && !access.ConditionsAllowed(section, e.selectedAct) && e.readOnlyReason() == "")
	}
	if e.switchGroup != nil {
		blocked := cell.Conditional && !access.ConditionsAllowed(section, e.selectedAct)
		e.switchGroup.SetVisible(e.readOnlyReason() == "" && !blocked)
		if !blocked {
			e.switchGroup.Select(stateIndex(cell.State))
		}
	}
	e.renderCondition(section, cell)
}

func (e *AccessRoleEditor) conditionTable(resource string) (access.ConditionTable, bool) {
	if e.catalog.Tables == nil {
		return access.ConditionTable{}, false
	}
	t, ok := e.catalog.Tables[resource]
	return t, ok
}

// startCondition reveals the editor for an unconditioned cell, seeding it
// with a blank leaf so the user can build a condition.
func (e *AccessRoleEditor) startCondition() {
	if e.selected == nil || e.readOnlyReason() != "" || e.ruleEditor == nil {
		return
	}
	section := sectionFor(e.catalog, e.selected.Resource)
	cell, _ := e.edited.CellFor(e.selected.Resource, e.selectedAct)
	if !access.ConditionsAllowed(section, e.selectedAct) || cell.Multi ||
		(cell.State != access.CellAllow && cell.State != access.CellDeny) {
		return
	}
	e.condEditing = true
	e.renderCondition(section, cell)
}

func (e *AccessRoleEditor) renderCondition(section string, cell access.Cell) {
	if e.condHost == nil {
		return
	}
	editable := e.readOnlyReason() == "" && access.ConditionsAllowed(section, e.selectedAct) &&
		(cell.State == access.CellAllow || cell.State == access.CellDeny)
	if !editable {
		e.condEditing = false
		e.condHost.SetVisible(false)
		if e.condAddBtn != nil {
			e.condAddBtn.SetVisible(false)
		}
		if e.ruleEditor != nil {
			e.ruleEditor.SetVisible(false)
		}
		if e.condBlock != nil {
			e.condBlock.SetVisible(false)
		}
		if e.readOnlyReason() != "" && cell.Condition != nil {
			if t, ok := e.conditionTable(e.selected.Resource); ok {
				if e.condLabel != nil {
					e.condLabel.SetText("Only when " + access.SummarizeCondition(cell.Condition, t))
				}
				if e.ruleEditor != nil {
					e.ruleEditor.SetVisible(false)
				}
				if e.condAlways != nil {
					e.condAlways.SetVisible(false)
				}
				e.condHost.SetVisible(true)
				return
			}
		}
		return
	}
	if cell.Multi {
		e.condEditing = false
		e.condHost.SetVisible(false)
		if e.condAddBtn != nil {
			e.condAddBtn.SetVisible(false)
		}
		if e.ruleEditor != nil {
			e.ruleEditor.SetVisible(false)
		}
		if e.condBlock != nil {
			e.condBlock.SetText("This cell has several rules. Choose its effect to replace them with one.")
			e.condBlock.SetVisible(true)
		}
		return
	}
	if e.condBlock != nil {
		e.condBlock.SetVisible(false)
	}
	t, _ := e.conditionTable(e.selected.Resource)
	if e.ruleEditor == nil {
		return
	}
	// Only a stored condition (or one the user has started editing)
	// gets an editor. An unconditioned cell shows the always text
	// alone: seeding a blank leaf would make it look incomplete.
	if cell.Condition == nil && !e.condEditing {
		e.ruleEditor.SetVisible(false)
		if e.condLabel != nil {
			e.condLabel.SetVisible(false)
		}
		if e.condAlways != nil {
			always := "Always allowed."
			if cell.State == access.CellDeny {
				always = "Always denied."
			}
			e.condAlways.SetText(always + " Add a condition to narrow it.")
			e.condAlways.SetVisible(true)
		}
		if e.condAddBtn != nil {
			e.condAddBtn.SetVisible(true)
		}
		e.condHost.SetVisible(true)
		return
	}
	if e.condAddBtn != nil {
		e.condAddBtn.SetVisible(false)
	}
	e.ruleEditor.SetSchema(access.ConditionSchema(t))
	e.ruleEditor.SetVariant(inputs.RulePanel)
	e.ruleEditor.SetAllowMsg(false)
	if cell.Condition != nil {
		e.ruleEditor.SetNode(*cell.Condition)
	} else {
		e.ruleEditor.SetNode(predicate.Node{Op: predicate.OpEq})
	}
	if e.condLabel != nil {
		e.condLabel.SetText("Only when")
		e.condLabel.SetVisible(true)
	}
	if e.condAlways != nil {
		e.condAlways.SetVisible(false)
	}
	e.ruleEditor.SetVisible(true)
	e.condHost.SetVisible(true)
}

func (e *AccessRoleEditor) onConditionChanged(n predicate.Node) {
	if e.selected == nil || e.ruleEditor == nil {
		return
	}
	e.condEditing = true
	e.ruleEditor.CommitPendingText()
	n = e.ruleEditor.Node()
	cell, _ := e.edited.CellFor(e.selected.Resource, e.selectedAct)
	if !e.ruleEditor.Complete() {
		cell.Condition = nil
	} else {
		nc := n
		cell.Condition = &nc
	}
	if cell.Condition != nil {
		cell.Conditional = true
	} else {
		cell.Conditional = false
	}
	e.edited.Resolved[access.CellKeyFor(e.selected.Resource, e.selectedAct)] = cell
	e.renderGrid()
	e.renderSummary()
	e.renderStatus()
	e.renderConditionBlock()
}

func (e *AccessRoleEditor) renderConditionBlock() {
	if e.ruleEditor == nil || e.selected == nil || e.readOnlyReason() != "" || !e.condEditing {
		return
	}
	if e.condAddBtn != nil {
		e.condAddBtn.SetVisible(false)
	}
	cell, _ := e.edited.CellFor(e.selected.Resource, e.selectedAct)
	if cell.Multi {
		return
	}
	if e.condBlock == nil {
		return
	}
	if !e.ruleEditor.Complete() {
		e.condBlock.SetText("This condition is incomplete: give every field a value.")
		e.condBlock.SetVisible(true)
	} else {
		e.condBlock.SetVisible(false)
	}
}

func (e *AccessRoleEditor) conditionIncomplete() bool {
	if e.ruleEditor != nil && e.selected != nil && e.readOnlyReason() == "" && e.condEditing {
		return !e.ruleEditor.Complete()
	}
	return false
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

func (e *AccessRoleEditor) refreshTrees() {
	for _, tr := range e.trees {
		tr.Refresh()
	}
	if e.otherTree != nil {
		e.otherTree.Refresh()
	}
}

func (e *AccessRoleEditor) onSwitch(idx int) {
	if e.selected == nil || e.readOnlyReason() != "" {
		return
	}
	cell, _ := e.edited.CellFor(e.selected.Resource, e.selectedAct)
	state := access.CellNone
	if idx == 1 {
		state = access.CellAllow
	} else if idx == 2 {
		state = access.CellDeny
	}
	if state == access.CellNone {
		cell.Condition = nil
		cell.Conditional = false
		e.condEditing = false
	}
	cell.State = state
	e.edited.Resolved[access.CellKeyFor(e.selected.Resource, e.selectedAct)] = cell
	e.renderGrid()
	e.refreshTrees()
	e.renderSummary()
	e.renderStatus()
	e.renderDetail()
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
	e.condEditing = false
	e.render()
}

func (e *AccessRoleEditor) save() {
	if e.readOnlyReason() != "" {
		return
	}
	if e.conditionIncomplete() {
		e.renderConditionBlock()
		if e.condBlock != nil {
			e.condBlock.SetText("Save is blocked: this condition is incomplete. Give every field a value.")
			e.condBlock.SetVisible(true)
		}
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
