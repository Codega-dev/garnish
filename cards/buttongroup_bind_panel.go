package cards

import (
	"fmt"
	"strconv"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

//go:generate go run github.com/ricochet2200/glimmer/cmd/genfieldcodec -type buttonGroupMember -out buttongroup_member_fields_gen.go

// buttonGroupMember is one manual member as MembersTree shows it: its
// position in the node's members prop (the row key), its label and its
// icon name.
type buttonGroupMember struct {
	Index int
	Label string
	Icon  string
}

// ButtonGroupBindPanel is a ButtonGroup's Bind step ("Button label") in the
// binding dialog: which source field labels each destination button, plus —
// while the rail is manual (no dataset) — the rail's own member list, the
// only member editor. Clicks wire in the Actions step through the shell's
// shared row-behaviour body.
//
// Carved out of the button-group wizard's Bind step; the wizard's Source and
// Filter are the shared panels now, and its Actions step is the shared body.
//
// **invariant:** the label records exactly one column — picking another
// replaces it, never two.
// **invariant:** manual members survive source switches (switching prunes
// steps, never data); the member list hides while a query binds.
type ButtonGroupBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	labelSlot   SlotPicker
	labelHelp   *inputs.Label
	membersHost *inputs.Container
	membersTree *inputs.Tree
	memberRows  *inputs.SliceSource[buttonGroupMember]
	membersHint *inputs.Label

	syncingMembers bool

	seeding bool
	changed core.Publisher[BindChange]
}

// NewButtonGroupBindPanel builds the panel over env. Not nullary: a panel
// needs the host's services, so it is mounted by the binding dialog rather
// than dropped from the palette.
func NewButtonGroupBindPanel(env BindEnv) *ButtonGroupBindPanel {
	p := &ButtonGroupBindPanel{BaseWidget: core.NewBaseWidget("buttongroup-bind-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.labelSlot = env.slotFor(p, "ButtonLabel", "Button label", true)
	p.labelHelp, _ = core.FindByID(p, "LabelHelp").(*inputs.Label)
	p.membersHost, _ = core.FindByID(p, "MembersHost").(*inputs.Container)
	p.membersTree, _ = core.FindByID(p, "MembersTree").(*inputs.Tree)
	p.membersHint, _ = core.FindByID(p, "MembersHint").(*inputs.Label)
	p.bindMembers()
	if addBtn, ok := core.FindByID(p, "bg-member-add").(*inputs.Button); ok && addBtn != nil {
		addBtn.SubscribeClicked(p.addMember)
	}
	onSlotPick(p.labelSlot, func(v string) { p.applyLabel(v) })
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *ButtonGroupBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *ButtonGroupBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

func (p *ButtonGroupBindPanel) dataOnly() { p.changed.Publish(BindChange{}) }

// labelField reads the dataset's single label column, or "".
func (p *ButtonGroupBindPanel) labelField(ds *models.Dataset) string {
	if ds == nil || len(ds.Columns) == 0 {
		return ""
	}
	return ds.Columns[0].Field
}

// fields lists the bound source's fields.
func (p *ButtonGroupBindPanel) fields() []string {
	if f := p.env.sourceFields(); len(f) > 0 {
		return f
	}
	return nil
}

// SetDataset rebuilds the label slot and the manual member list from ds.
func (p *ButtonGroupBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.seeding = true
	defer func() { p.seeding = false }()
	fields := p.fields()
	cur := p.labelField(ds)
	rebuildSlot(p.labelSlot, cur, fields, p.env.chips(p.env.table()))
	setLabel(p.labelHelp, p.labelHelpText(ds, fields, cur))
	p.rebuildMembers(ds)
}

func (p *ButtonGroupBindPanel) labelHelpText(ds *models.Dataset, fields []string, cur string) string {
	switch {
	case ds == nil:
		return "The rail is manual — its buttons are listed below. Bind a table to generate one button per row."
	case len(fields) == 0:
		return "This source declares no fields."
	case cur == "":
		return "Pick one field — each row's value becomes one button."
	default:
		return fmt.Sprintf("Each row's %s becomes one button; clicks wire in the Actions step.", cur)
	}
}

// Seed proposes the first source field as the label; an authored label stays.
func (p *ButtonGroupBindPanel) Seed(ds *models.Dataset) {
	if ds == nil || len(ds.Columns) > 0 {
		return
	}
	if fields := p.fields(); len(fields) > 0 {
		ds.Columns = []models.ColumnBinding{{Field: fields[0]}}
	}
}

// applyLabel records the picked label field as the dataset's single column.
func (p *ButtonGroupBindPanel) applyLabel(field string) {
	if p.seeding {
		return
	}
	ds := p.env.dataset(p.ds)
	if ds == nil || field == "" {
		return
	}
	ds.Columns = []models.ColumnBinding{{Field: field}}
	p.structural()
}

// ---- manual members (no dataset) -------------------------------------------

func (p *ButtonGroupBindPanel) members() []interface{} {
	n := p.env.node()
	if n == nil {
		return nil
	}
	if m, ok := n.Props["members"].([]interface{}); ok {
		return m
	}
	return nil
}

func memberLabel(m interface{}) string {
	if mm, ok := m.(map[string]interface{}); ok {
		if s, ok := mm["Label"].(string); ok {
			return s
		}
	}
	return ""
}

func memberIcon(m interface{}) string {
	if mm, ok := m.(map[string]interface{}); ok {
		if s, ok := mm["Icon"].(string); ok {
			return s
		}
	}
	return ""
}

func setMemberField(m interface{}, key, value string) interface{} {
	if mm, ok := m.(map[string]interface{}); ok {
		mm[key] = value
		return mm
	}
	return map[string]interface{}{key: value}
}

func buttonGroupMemberRow(m buttonGroupMember) inputs.Row {
	return inputs.Row{Key: inputs.RowKey(strconv.Itoa(m.Index)), Label: strconv.Itoa(m.Index), Record: map[string]any{"index": strconv.Itoa(m.Index), "label": m.Label, "icon": m.Icon}}
}

// bindMembers wires the member tree to a SliceSource over the members.
func (p *ButtonGroupBindPanel) bindMembers() {
	p.memberRows = &inputs.SliceSource[buttonGroupMember]{Key: func(m buttonGroupMember) inputs.RowKey { return inputs.RowKey(strconv.Itoa(m.Index)) }, Row: buttonGroupMemberRow, SetField: buttonGroupMemberSetField}
	if p.membersTree != nil {
		p.membersTree.SetSource(p.memberRows)
	}
	p.memberRows.Changes().Subscribe(p.onMembersChanged)
}

// onMembersChanged writes a Tree edit back into the node's members prop.
func (p *ButtonGroupBindPanel) onMembersChanged(c inputs.Change) {
	if p.syncingMembers {
		return
	}
	idx, err := strconv.Atoi(string(c.Key))
	if err != nil {
		return
	}
	n := p.env.node()
	if c.Kind == inputs.ChangeRemove {
		p.removeMember(idx)
		p.rebuildMembers(p.ds)
		return
	}
	if c.Kind != inputs.ChangeUpdate {
		return
	}
	var item buttonGroupMember
	found := false
	for _, it := range p.memberRows.Items {
		if strconv.Itoa(it.Index) == string(c.Key) {
			item = it
			found = true
			break
		}
	}
	if !found {
		return
	}
	if n == nil {
		return
	}
	ms := p.members()
	if n == nil || idx >= len(ms) {
		return
	}
	if item.Label != memberLabel(ms[idx]) {
		ms[idx] = setMemberField(ms[idx], "Label", item.Label)
	}
	if item.Icon != memberIcon(ms[idx]) {
		ms[idx] = setMemberField(ms[idx], "Icon", item.Icon)
	}
	n.Props["members"] = ms
	p.dataOnly()
}

// rebuildMembers refills the manual member list; hidden while a query binds.
//
// The rows live in the designed MembersTree (one TreeNode per member, in
// member order) — the same pattern BoardBindPanel uses for its lanes —
// so this owns no composition. The Add button is declared in
// Build and wired once in the constructor.
func (p *ButtonGroupBindPanel) rebuildMembers(ds *models.Dataset) {
	if p.membersHost == nil {
		return
	}
	manual := ds == nil
	p.membersHost.SetVisible(manual)
	setVisible(p.membersHint, manual)
	if !manual {
		return
	}
	if p.memberRows == nil {
		return
	}
	items := make([]buttonGroupMember, 0, len(p.members()))
	for i, m := range p.members() {
		items = append(items, buttonGroupMember{Index: i, Label: memberLabel(m), Icon: memberIcon(m)})
	}
	p.syncingMembers = true
	p.memberRows.Items = items
	p.memberRows.Reload()
	p.syncingMembers = false
	setLabel(p.membersHint, "Manual buttons show until a table binds; switching sources never destroys them.")
}

func (p *ButtonGroupBindPanel) addMember() {
	n := p.env.node()
	if n == nil {
		return
	}
	members := p.members()
	label := "Button " + strconv.Itoa(len(members)+1)
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props["members"] = append(members, map[string]interface{}{"Label": label})
	p.structural()
}

func (p *ButtonGroupBindPanel) removeMember(idx int) {
	n := p.env.node()
	if n == nil {
		return
	}
	members := p.members()
	if idx < 0 || idx >= len(members) {
		return
	}
	n.Props["members"] = append(append([]interface{}{}, members[:idx]...), members[idx+1:]...)
	p.structural()
}
