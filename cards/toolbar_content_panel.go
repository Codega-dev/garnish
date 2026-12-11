package cards

import (
	"fmt"
	"strconv"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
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

	host     *inputs.Container
	hint     *inputs.Label
	selected string

	// contentSrc is the stamped content-host source: one item per content
	// row (a placeholder note, one member/option row per entry, or the add
	// affordance for the selected section kind). Every rebuild reseeds it
	// wholesale — exactly like the old ClearChildren rebuild — so this
	// owns no composition.
	contentSrc *toolbarContentRowsSource
	// contentSeq mints per-row shell id suffixes; never reused, so a
	// reseeded row cannot collide with a live one.
	contentSeq int

	seeding bool
	changed core.Publisher[BindChange]
}

// NewToolbarContentPanel builds the panel over env. Not nullary: a panel
// needs the host's services, so it is mounted by the binding dialog rather
// than dropped from the palette.
func NewToolbarContentPanel(env BindEnv) *ToolbarContentPanel {
	p := &ToolbarContentPanel{BaseWidget: core.NewBaseWidget("toolbar-content-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.host, _ = core.FindByID(p, "ToolbarContentHost").(*inputs.Container)
	p.hint, _ = core.FindByID(p, "ToolbarContentHint").(*inputs.Label)
	p.contentSrc = &toolbarContentRowsSource{}
	if p.host != nil {
		p.host.SetSource(p.contentSrc, p.contentItem)
	}
	return p
}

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
	if p.host == nil || p.contentSrc == nil {
		return
	}
	n := p.sectionNode(p.selected)
	var items []toolbarContentItem
	switch {
	case n == nil:
		items = []toolbarContentItem{toolbarNoteItem("tb-content-empty", "Select a section in Sections to edit its content.")}
		setLabel(p.hint, "")
	case n.Type == "ButtonGroup":
		for i, m := range contentMembers(n) {
			items = append(items, toolbarMemberItem(n.ID, i, m))
		}
		items = append(items, toolbarAddItem(toolbarContentAddMember, n.ID))
		setLabel(p.hint, "Clicks wire in Actions — member names shown with → predate member wires and are read-only here.")
	case n.Type == "ComboBox":
		for i, opt := range contentComboOptions(n) {
			items = append(items, toolbarOptionItem(n.ID, i, opt))
		}
		items = append(items, toolbarAddItem(toolbarContentAddOption, n.ID))
		setLabel(p.hint, "A query-bound combo keeps its options from its dataset.")
	case n.Type == "Separator":
		items = []toolbarContentItem{toolbarNoteItem("tb-content-divider", "Dividers carry no content — reorder or delete them from Sections.")}
		setLabel(p.hint, "")
	default:
		items = []toolbarContentItem{toolbarNoteItem("tb-content-other",
			n.Type+" sections bind through their own Configure data wizard; fold policy lives in Sections.")}
		setLabel(p.hint, "")
	}
	// The host is stamped: the reseed publishes Reload and the binding
	// stamps one row per item, so this owns no composition.
	p.contentSrc.Reseed(items)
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

// toolbarContentKind names the stamped content-host row shapes: a single
// placeholder note, one row per group member or combo option, or the add
// affordance for the selected section kind.
type toolbarContentKind string

const (
	toolbarContentNote      toolbarContentKind = "note"
	toolbarContentMember    toolbarContentKind = "member"
	toolbarContentOption    toolbarContentKind = "option"
	toolbarContentAddMember toolbarContentKind = "add-member"
	toolbarContentAddOption toolbarContentKind = "add-option"
)

// toolbarContentItem is one stamped content-host row: a placeholder note,
// a group member or combo option snapshot, or an add affordance.
type toolbarContentItem struct {
	key     data.Key
	kind    toolbarContentKind
	id      string // note label id
	sid     string // section id for member/option/add rows
	idx     int
	label   string // member label snapshot
	icon    string // member icon snapshot
	onclick string // member wire snapshot (badge suffix)
	text    string // note text / option value snapshot
}

func toolbarNoteItem(id, text string) toolbarContentItem {
	return toolbarContentItem{kind: toolbarContentNote, id: id, text: text}
}

func toolbarMemberItem(sid string, idx int, m interface{}) toolbarContentItem {
	return toolbarContentItem{kind: toolbarContentMember, sid: sid, idx: idx,
		label: contentMemberLabel(m), icon: contentMemberIcon(m), onclick: contentMemberOnClick(m)}
}

func toolbarOptionItem(sid string, idx int, opt string) toolbarContentItem {
	return toolbarContentItem{kind: toolbarContentOption, sid: sid, idx: idx, text: opt}
}

func toolbarAddItem(kind toolbarContentKind, sid string) toolbarContentItem {
	return toolbarContentItem{kind: kind, sid: sid}
}

// row delivers the item as a data Row: the kind plus the snapshots the row
// updater binds from.
func (it toolbarContentItem) row() data.Row {
	return data.Row{Key: it.key, Label: string(it.kind), Record: map[string]any{
		"kind": it.kind, "id": it.id, "sid": it.sid, "index": it.idx,
		"label": it.label, "icon": it.icon, "onclick": it.onclick, "text": it.text,
	}}
}

// toolbarContentRowsSource is the synchronous in-memory source behind the
// stamped content host: rebuilds reseed it wholesale (a Reload, so the
// binding stamps one row per item), and Page resolves synchronously so a
// bound host populates during layout with no pump.
type toolbarContentRowsSource struct {
	items   []toolbarContentItem
	changes core.Publisher[data.Change[data.Row]]
	seq     int
}

// Changes is the broadcast point the binding subscribes to.
func (s *toolbarContentRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the flat item list and invokes done synchronously, so a
// bound host populates during layout. Total is the full item count.
func (s *toolbarContentRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, it.row())
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the items and reloads the binding: every row rebuilds,
// exactly like the old ClearChildren rebuild.
func (s *toolbarContentRowsSource) Reseed(items []toolbarContentItem) {
	for i := range items {
		s.seq++
		items[i].key = data.Key(fmt.Sprintf("tb-content-%d", s.seq))
	}
	s.items = items
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// contentItem is the content-host item template: one stamped shell per
// item, filled on arrival (reseeds are wholesale, so the updater runs once
// per instance around the current snapshot).
func (p *ToolbarContentPanel) contentItem() (core.Widget, func(data.Row)) {
	p.contentSeq++
	shell := inputs.NewContainer(fmt.Sprintf("tb-content-row-%d", p.contentSeq))
	done := false
	update := func(r data.Row) {
		if done {
			return
		}
		done = true
		rec := r.Record
		kind, _ := rec["kind"].(toolbarContentKind)
		if s, ok := rec["kind"].(string); ok {
			kind = toolbarContentKind(s)
		}
		switch kind {
		case toolbarContentMember:
			p.fillMemberRow(shell, rec)
		case toolbarContentOption:
			p.fillOptionRow(shell, rec)
		case toolbarContentAddMember, toolbarContentAddOption:
			p.fillAddRow(shell, kind, rec)
		default:
			p.fillNoteRow(shell, rec)
		}
	}
	return shell, update
}

// fillNoteRow binds a placeholder note: a single label stamped through the
// exempt single-row template.
func (p *ToolbarContentPanel) fillNoteRow(shell *inputs.Container, rec map[string]any) {
	id, _ := rec["id"].(string)
	text, _ := rec["text"].(string)
	BindToolbarSingleRow(shell, inputs.NewLabel(id, text))
}

// fillMemberRow binds one group member row: the index badge (with the
// member-wire suffix when one exists), the label and icon editors, and the
// delete button, stamped through the exempt member-row template.
func (p *ToolbarContentPanel) fillMemberRow(shell *inputs.Container, rec map[string]any) {
	sid, _ := rec["sid"].(string)
	idx, _ := rec["index"].(int)

	badgeText := strconv.Itoa(idx)
	if onClick, _ := rec["onclick"].(string); onClick != "" {
		badgeText += " → " + onClick
	}
	badge := inputs.NewLabel(fmt.Sprintf("tb-member-idx-%d", idx), badgeText)

	labelText, _ := rec["label"].(string)
	label := inputs.NewTextInput(fmt.Sprintf("tb-member-label-%d", idx))
	label.SetLabel("Label")
	label.SetText(labelText)
	label.SubscribeChanged(func(text string) {
		if p.seeding {
			return
		}
		if sec := p.sectionNode(sid); sec != nil {
			if ms := contentMembers(sec); idx < len(ms) {
				ms[idx] = contentSetMember(ms[idx], "Label", text)
				sec.Props["members"] = ms
				p.dataOnly()
			}
		}
	})

	iconText, _ := rec["icon"].(string)
	icon := inputs.NewTextInput(fmt.Sprintf("tb-member-icon-%d", idx))
	icon.SetLabel("Icon")
	icon.SetText(iconText)
	icon.SubscribeChanged(func(text string) {
		if p.seeding {
			return
		}
		if sec := p.sectionNode(sid); sec != nil {
			if ms := contentMembers(sec); idx < len(ms) {
				ms[idx] = contentSetMember(ms[idx], "Icon", text)
				sec.Props["members"] = ms
				p.dataOnly()
			}
		}
	})

	del := inputs.NewButton(fmt.Sprintf("tb-member-del-%d", idx), "")
	del.SetVariant(theme.ButtonClose)
	del.SetStartIcon(theme.IconClose)
	del.SetTooltip("Remove")
	del.SubscribeClicked(func() { p.removeMember(sid, idx) })
	BindToolbarMemberRow(shell, badge, label, icon, del)
}

// fillAddRow binds the add affordance for the selected section kind,
// stamped through the exempt single-row template.
func (p *ToolbarContentPanel) fillAddRow(shell *inputs.Container, kind toolbarContentKind, rec map[string]any) {
	sid, _ := rec["sid"].(string)
	if kind == toolbarContentAddOption {
		add := inputs.NewButton("tb-option-add", "Add option")
		add.SetVariant(theme.ButtonText)
		add.SubscribeClicked(func() { p.addOption(sid) })
		BindToolbarSingleRow(shell, add)
		return
	}
	add := inputs.NewButton("tb-member-add", "Add button")
	add.SetVariant(theme.ButtonText)
	add.SubscribeClicked(func() { p.addMember(sid) })
	BindToolbarSingleRow(shell, add)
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

// fillOptionRow binds one combo option row: the option editor and the
// delete button, stamped through the exempt option-row template.
func (p *ToolbarContentPanel) fillOptionRow(shell *inputs.Container, rec map[string]any) {
	sid, _ := rec["sid"].(string)
	idx, _ := rec["index"].(int)
	opt, _ := rec["text"].(string)

	input := inputs.NewTextInput(fmt.Sprintf("tb-option-value-%d", idx))
	input.SetLabel("Option")
	input.SetText(opt)
	input.SubscribeChanged(func(text string) {
		if p.seeding {
			return
		}
		if sec := p.sectionNode(sid); sec != nil {
			opts := contentComboOptions(sec)
			if idx < len(opts) {
				opts[idx] = text
				contentSetComboOptions(sec, opts)
				p.dataOnly()
			}
		}
	})

	del := inputs.NewButton(fmt.Sprintf("tb-option-del-%d", idx), "")
	del.SetVariant(theme.ButtonClose)
	del.SetStartIcon(theme.IconClose)
	del.SetTooltip("Remove")
	del.SubscribeClicked(func() {
		if sec := p.sectionNode(sid); sec != nil {
			opts := contentComboOptions(sec)
			if idx < 0 || idx >= len(opts) {
				return
			}
			contentSetComboOptions(sec, append(append([]string{}, opts[:idx]...), opts[idx+1:]...))
			p.structural()
		}
	})
	BindToolbarOptionRow(shell, input, del)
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
