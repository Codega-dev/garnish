package cards

import (
	"strconv"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// ToolbarContentPanel is a Toolbar's Content step ("Section content") in the
// binding dialog: the inline member editor for the selected group section,
// options for option-widget sections, a note for the rest (those bind through
// their own flows).
//
// Carved out of the toolbar wizard's Content step; the selection follows the
// Sections panel through SetSection, driven by the shell.
//
// **invariant:** text edits publish data-only (focus stays); structural edits
// (add/remove) publish structural so the shell rebuilds and re-measures.
type ToolbarContentPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	hint     *inputs.Label
	selected string

	// members and options are the rows the members and options hosts stamp
	// from their declared row templates; rebuild reseeds them wholesale.
	members *inputs.SliceSource[toolbarMemberItem]
	options *inputs.SliceSource[toolbarOptionItem]

	noteEmpty, noteDivider, noteOther *inputs.Label
	membersSection, optionsSection    *inputs.Container
	membersHost, optionsHost          *inputs.Container

	changed core.Publisher[BindChange]
}

// NewToolbarContentPanel builds the panel over env. Not nullary: a panel
// needs the host's services, so it is mounted by the binding dialog rather
// than dropped from the palette. The panel is left exactly as Build declares
// it until SetSection or SetDataset mirrors a selection.
func NewToolbarContentPanel(env BindEnv) *ToolbarContentPanel {
	p := &ToolbarContentPanel{
		BaseWidget: core.NewBaseWidget("toolbar-content-panel"),
		env:        env,
		members:    newToolbarMembersSource(),
		options:    newToolbarOptionsSource(),
	}
	p.Build()
	p.SetStretch(1, 1)
	p.noteEmpty, _ = core.FindByID(p, "tb-content-empty").(*inputs.Label)
	p.noteDivider, _ = core.FindByID(p, "tb-content-divider").(*inputs.Label)
	p.noteOther, _ = core.FindByID(p, "tb-content-other").(*inputs.Label)
	p.membersSection, _ = core.FindByID(p, "ToolbarMembersSection").(*inputs.Container)
	p.optionsSection, _ = core.FindByID(p, "ToolbarOptionsSection").(*inputs.Container)
	p.membersHost, _ = core.FindByID(p, "ToolbarMembersHost").(*inputs.Container)
	p.optionsHost, _ = core.FindByID(p, "ToolbarOptionsHost").(*inputs.Container)
	p.hint, _ = core.FindByID(p, "ToolbarContentHint").(*inputs.Label)
	return p
}

// MembersSource is the members host's rows: one per member of the selected
// group section, stamped from the host's declared row template.
func (p *ToolbarContentPanel) MembersSource() data.PagedSource[data.Row] { return p.members }

// OptionsSource is the options host's rows: one per option of the selected
// combo section, stamped from the host's declared row template.
func (p *ToolbarContentPanel) OptionsSource() data.PagedSource[data.Row] { return p.options }

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *ToolbarContentPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *ToolbarContentPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

func (p *ToolbarContentPanel) dataOnly() { p.changed.Publish(BindChange{}) }

// SetSection follows the Sections panel's selection.
func (p *ToolbarContentPanel) SetSection(id string) {
	p.selected = id
	p.rebuild()
}

// Selected reports the section being edited.
func (p *ToolbarContentPanel) Selected() string { return p.selected }

// SetDataset rebuilds the inline editor for the selected section.
func (p *ToolbarContentPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuild()
}

func (p *ToolbarContentPanel) sectionNode(id string) *models.NodeJSON {
	bar := p.env.node()
	if bar == nil {
		return nil
	}
	for i := range bar.Children {
		if bar.Children[i].ID == id {
			return &bar.Children[i]
		}
	}
	return nil
}

func (p *ToolbarContentPanel) rebuild() {
	n := p.sectionNode(p.selected)
	var members []toolbarMemberItem
	var options []toolbarOptionItem
	show := p.noteEmpty
	var section *inputs.Container
	switch {
	case n == nil:
		setLabel(p.hint, "")
	case n.Type == "ButtonGroup":
		show, section = nil, p.membersSection
		for i, m := range contentMembers(n) {
			badge := strconv.Itoa(i)
			if onclick := contentMemberOnClick(m); onclick != "" {
				badge += " → " + onclick
			}
			members = append(members, toolbarMemberItem{idx: i, badge: badge,
				label: contentMemberLabel(m), icon: contentMemberIcon(m)})
		}
		setLabel(p.hint, "Clicks wire in Actions — member names shown with → predate member wires and are read-only here.")
	case n.Type == "ComboBox":
		show, section = nil, p.optionsSection
		for i, opt := range contentComboOptions(n) {
			options = append(options, toolbarOptionItem{idx: i, value: opt})
		}
		setLabel(p.hint, "A query-bound combo keeps its options from its dataset.")
	case n.Type == "Separator":
		show = p.noteDivider
		setLabel(p.hint, "")
	default:
		show = p.noteOther
		setLabel(p.noteOther, n.Type+" sections bind through their own Configure data wizard; fold policy lives in Sections.")
		setLabel(p.hint, "")
	}
	for _, l := range []*inputs.Label{p.noteEmpty, p.noteDivider, p.noteOther} {
		if l != nil {
			l.SetVisible(l == show)
		}
	}
	for _, c := range []*inputs.Container{p.membersSection, p.optionsSection} {
		if c != nil {
			c.SetVisible(c == section)
		}
	}
	p.members.Items = members
	p.options.Items = options
	p.members.Reload()
	p.options.Reload()
}

func contentMemberLabel(m interface{}) string {
	if mm, ok := m.(map[string]interface{}); ok {
		if s, ok := mm["Label"].(string); ok {
			return s
		}
	}
	return ""
}

func contentMemberIcon(m interface{}) string {
	if mm, ok := m.(map[string]interface{}); ok {
		if s, ok := mm["Icon"].(string); ok {
			return s
		}
	}
	return ""
}

func contentMemberOnClick(m interface{}) string {
	if mm, ok := m.(map[string]interface{}); ok {
		if s, ok := mm["OnClick"].(string); ok {
			return s
		}
	}
	return ""
}

func contentSetMember(m interface{}, key, value string) interface{} {
	if mm, ok := m.(map[string]interface{}); ok {
		mm[key] = value
		return mm
	}
	return map[string]interface{}{key: value}
}

func contentMembers(n *models.NodeJSON) []interface{} {
	if n == nil {
		return nil
	}
	if m, ok := n.Props["members"].([]interface{}); ok {
		return m
	}
	return nil
}

// toolbarMemberItem is one stamped member row: the index badge (with the
// member-wire suffix when one exists) and the label and icon snapshots.
type toolbarMemberItem struct {
	idx                int
	badge, label, icon string
}

// toolbarOptionItem is one stamped option row: the option value snapshot.
type toolbarOptionItem struct {
	idx   int
	value string
}

func newToolbarMembersSource() *inputs.SliceSource[toolbarMemberItem] {
	key := func(it toolbarMemberItem) inputs.RowKey { return inputs.RowKey(strconv.Itoa(it.idx)) }
	return &inputs.SliceSource[toolbarMemberItem]{
		Key: key,
		Row: func(it toolbarMemberItem) inputs.Row {
			return inputs.Row{Key: key(it), Record: map[string]any{"badge": it.badge, "label": it.label, "icon": it.icon}}
		},
	}
}

func newToolbarOptionsSource() *inputs.SliceSource[toolbarOptionItem] {
	key := func(it toolbarOptionItem) inputs.RowKey { return inputs.RowKey(strconv.Itoa(it.idx)) }
	return &inputs.SliceSource[toolbarOptionItem]{
		Key: key,
		Row: func(it toolbarOptionItem) inputs.Row {
			return inputs.Row{Key: key(it), Record: map[string]any{"value": it.value}}
		},
	}
}

// addSelectedMember appends a member to the selected group (the add button's wire).
func (p *ToolbarContentPanel) addSelectedMember() { p.addMember(p.selected) }

// addSelectedOption appends an option to the selected combo (the add button's wire).
func (p *ToolbarContentPanel) addSelectedOption() { p.addOption(p.selected) }

// selectedMembers resolves a member row key against the selected group.
func (p *ToolbarContentPanel) selectedMembers(key string) (*models.NodeJSON, []interface{}, int, bool) {
	sec := p.sectionNode(p.selected)
	ms := contentMembers(sec)
	idx, err := strconv.Atoi(key)
	if sec == nil || err != nil || idx < 0 || idx >= len(ms) {
		return nil, nil, 0, false
	}
	return sec, ms, idx, true
}

// setMemberLabel writes a member row's label edit (data-only); seeding the
// stamped row with the stored text writes nothing.
func (p *ToolbarContentPanel) setMemberLabel(key, text string) {
	sec, ms, idx, ok := p.selectedMembers(key)
	if !ok || contentMemberLabel(ms[idx]) == text {
		return
	}
	ms[idx] = contentSetMember(ms[idx], "Label", text)
	sec.Props["members"] = ms
	p.dataOnly()
}

// setMemberIcon writes a member row's icon edit (data-only); seeding the
// stamped row with the stored text writes nothing.
func (p *ToolbarContentPanel) setMemberIcon(key, text string) {
	sec, ms, idx, ok := p.selectedMembers(key)
	if !ok || contentMemberIcon(ms[idx]) == text {
		return
	}
	ms[idx] = contentSetMember(ms[idx], "Icon", text)
	sec.Props["members"] = ms
	p.dataOnly()
}

// removeMemberRow drops a member row's member from the selected group.
func (p *ToolbarContentPanel) removeMemberRow(key string) {
	idx, err := strconv.Atoi(key)
	if err != nil {
		return
	}
	p.removeMember(p.selected, idx)
}

// selectedOptions resolves an option row key against the selected combo.
func (p *ToolbarContentPanel) selectedOptions(key string) (*models.NodeJSON, []string, int, bool) {
	sec := p.sectionNode(p.selected)
	if sec == nil {
		return nil, nil, 0, false
	}
	opts := contentComboOptions(sec)
	idx, err := strconv.Atoi(key)
	if err != nil || idx < 0 || idx >= len(opts) {
		return nil, nil, 0, false
	}
	return sec, opts, idx, true
}

// setOptionValue writes an option row's edit (data-only); seeding the
// stamped row with the stored text writes nothing.
func (p *ToolbarContentPanel) setOptionValue(key, text string) {
	sec, opts, idx, ok := p.selectedOptions(key)
	if !ok || opts[idx] == text {
		return
	}
	opts[idx] = text
	contentSetComboOptions(sec, opts)
	p.dataOnly()
}

// removeOptionRow drops an option row's option from the selected combo.
func (p *ToolbarContentPanel) removeOptionRow(key string) {
	sec, opts, idx, ok := p.selectedOptions(key)
	if !ok {
		return
	}
	contentSetComboOptions(sec, append(append([]string{}, opts[:idx]...), opts[idx+1:]...))
	p.structural()
}

func (p *ToolbarContentPanel) addMember(sectionID string) {
	n := p.sectionNode(sectionID)
	if n == nil {
		return
	}
	members := contentMembers(n)
	label := "Button " + strconv.Itoa(len(members)+1)
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props["members"] = append(members, map[string]interface{}{"Label": label})
	p.structural()
}

func (p *ToolbarContentPanel) removeMember(sectionID string, idx int) {
	n := p.sectionNode(sectionID)
	if n == nil {
		return
	}
	members := contentMembers(n)
	if idx < 0 || idx >= len(members) {
		return
	}
	n.Props["members"] = append(append([]interface{}{}, members[:idx]...), members[idx+1:]...)
	p.structural()
}

// contentComboOptions reads a combo section's manual options in order.
func contentComboOptions(n *models.NodeJSON) []string {
	var out []string
	switch v := n.Props["Options"].(type) {
	case []string:
		out = append(out, v...)
	case []interface{}:
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func contentSetComboOptions(n *models.NodeJSON, opts []string) {
	out := make([]interface{}, 0, len(opts))
	for _, s := range opts {
		out = append(out, s)
	}
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props["Options"] = out
}

func (p *ToolbarContentPanel) addOption(sectionID string) {
	n := p.sectionNode(sectionID)
	if n == nil {
		return
	}
	opts := contentComboOptions(n)
	contentSetComboOptions(n, append(opts, "Option "+strconv.Itoa(len(opts)+1)))
	p.structural()
}
