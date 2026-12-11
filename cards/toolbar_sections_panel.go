package cards

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// ToolbarSectionsPanel is a Toolbar's Sections step ("Bar sections") in the
// binding dialog: the bar's groups, dividers and embedded widgets in order,
// with per-section fold policy. The bar binds no dataset — sections bind
// through their own flows — so this panel reads the live bar node, never a
// dataset.
//
// Carved out of the toolbar wizard's Sections step; Content lives in
// ToolbarContentPanel and Actions is the shell's shared behaviour body,
// rescoped per section.
//
// **invariant:** every mutation edits the live bar children (policy on
// section props) and publishes a structural change; the shell commits.
type ToolbarSectionsPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	host     *inputs.Container
	hint     *inputs.Label
	selected string

	// rows is the stamped rows-host source: one item per bar section,
	// in bar order. Every rebuild reseeds it wholesale (a Reload, so
	// rows rebuild around the new snapshot, exactly like the old
	// ClearChildren rebuild).
	rows   *data.Strings
	rowSeq int

	seeding  bool
	onSelect func(string)

	changed core.Publisher[BindChange]
}

// NewToolbarSectionsPanel builds the panel over env. Not nullary: a panel
// needs the host's services, so it is mounted by the binding dialog rather
// than dropped from the palette.
func NewToolbarSectionsPanel(env BindEnv) *ToolbarSectionsPanel {
	p := &ToolbarSectionsPanel{BaseWidget: core.NewBaseWidget("toolbar-sections-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.host, _ = core.FindByID(p, "ToolbarSectionsHost").(*inputs.Container)
	p.hint, _ = core.FindByID(p, "ToolbarSectionsHint").(*inputs.Label)
	if b, ok := core.FindByID(p, "ToolbarAddGroup").(*inputs.Button); ok {
		b.SubscribeClicked(p.addGroupSection)
	}
	if b, ok := core.FindByID(p, "ToolbarAddDivider").(*inputs.Button); ok {
		b.SubscribeClicked(p.addDividerSection)
	}
	p.rebuild()
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *ToolbarSectionsPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *ToolbarSectionsPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

// Selected reports the section the Content and Actions steps follow.
func (p *ToolbarSectionsPanel) Selected() string { return p.selected }

// SetSelected follows id without publishing (the shell driving a restore).
func (p *ToolbarSectionsPanel) SetSelected(id string) {
	p.selected = id
	p.rebuild()
}

// OnSelect installs the shell's selection follower.
func (p *ToolbarSectionsPanel) OnSelect(fn func(string)) { p.onSelect = fn }

// SetDataset rebuilds the section list; the bar binds no dataset so ds is
// ignored beyond keeping the BindPanel contract.
func (p *ToolbarSectionsPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuild()
}

func (p *ToolbarSectionsPanel) bar() *models.NodeJSON { return p.env.node() }

func (p *ToolbarSectionsPanel) rebuild() {
	if p.host == nil {
		return
	}
	bar := p.bar()
	if bar == nil {
		p.rows = data.NewStrings()
		p.host.SetSource(data.NewStringsRows(p.rows), p.sectionRowItem)
		return
	}
	ids := make([]string, 0, len(bar.Children))
	for i := range bar.Children {
		ids = append(ids, bar.Children[i].ID)
	}
	p.rows = data.NewStrings(ids...)
	p.host.SetSource(data.NewStringsRows(p.rows), p.sectionRowItem)
	setLabel(p.hint, p.hintText(bar))
}

func (p *ToolbarSectionsPanel) hintText(bar *models.NodeJSON) string {
	if len(bar.Children) == 0 {
		return "An empty bar — add a button group or a divider to begin."
	}
	return "Select a section to edit its content; pin and fold policy persist on the section."
}

// toolbarSectionLabel names a section row: kind plus id, with the member
// count where one exists.
func toolbarSectionLabel(n *models.NodeJSON) string {
	switch n.Type {
	case "ButtonGroup":
		return fmt.Sprintf("Group · %s (%d buttons)", n.ID, len(toolbarMembers(n)))
	case "Separator":
		return fmt.Sprintf("Divider · %s", n.ID)
	default:
		return fmt.Sprintf("%s · %s", n.Type, n.ID)
	}
}

// toolbarMembers reads a group section's manual members.
func toolbarMembers(n *models.NodeJSON) []interface{} {
	if n == nil {
		return nil
	}
	if m, ok := n.Props["members"].([]interface{}); ok {
		return m
	}
	return nil
}

// sectionRowItem is the rows-host item template: one stamped row shell
// per bar section, in bar order. The shell is stamped empty and the
// updater fills it from the live section node (looked up by the row's
// section id, in bar order); reseeds rebuild wholesale, so the updater
// binds once per instance around the current snapshot.
func (p *ToolbarSectionsPanel) sectionRowItem() (core.Widget, func(data.Row)) {
	p.rowSeq++
	box := inputs.NewContainer(fmt.Sprintf("tb-section-row-%d", p.rowSeq))
	box.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	box.SetLayoutCrossAlign(core.AlignCenter)
	done := false
	update := func(r data.Row) {
		if done {
			return
		}
		done = true
		n := p.sectionNode(r.Label)
		if n == nil {
			return
		}
		id := n.ID
		badgeText := toolbarSectionLabel(n)
		if id == p.selected {
			badgeText = "● " + badgeText
		}
		badge := inputs.NewButton(fmt.Sprintf("tb-section-select-%s", id), badgeText)
		badge.SetVariant(theme.ButtonText)
		if id == p.selected {
			badge.TextColor = theme.TokenColor(theme.ColorPrimary)
		}
		badge.SubscribeClicked(func() { p.selectSection(id) })

		var pin core.Widget
		var mode core.Widget
		if n.Type == "ButtonGroup" {
			pb := inputs.NewButton(fmt.Sprintf("tb-section-pin-%s", id), "Pin")
			pb.SetVariant(theme.ButtonText)
			if toolbarPinned(n) {
				pb.Label.Text = "Pinned"
			}
			pb.SubscribeClicked(func() { p.togglePin(id) })
			pin = pb

			cb := inputs.NewComboBox(fmt.Sprintf("tb-section-collapse-%s", id), []string{"Auto", "Spill", "Compact"})
			cb.SetValue(toolbarCollapseWord(n))
			cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
				if p.seeding {
					return
				}
				p.setCollapse(id, ev.Value)
			})
			mode = cb
		}

		up := inputs.NewButton(fmt.Sprintf("tb-section-up-%s", id), "")
		up.SetVariant(theme.ButtonIcon)
		up.SetStartIcon(theme.IconArrowUp)
		up.SetTooltip("Move up")
		up.SubscribeClicked(func() { p.moveSection(id, -1) })
		down := inputs.NewButton(fmt.Sprintf("tb-section-down-%s", id), "")
		down.SetVariant(theme.ButtonIcon)
		down.SetStartIcon(theme.IconArrowDown)
		down.SetTooltip("Move down")
		down.SubscribeClicked(func() { p.moveSection(id, 1) })
		del := inputs.NewButton(fmt.Sprintf("tb-section-del-%s", id), "")
		del.SetVariant(theme.ButtonClose)
		del.SetStartIcon(theme.IconClose)
		del.SetTooltip("Remove")
		del.SubscribeClicked(func() { p.removeSection(id) })
		BindToolbarSectionRow(box, badge, pin, mode, up, down, del)
	}
	return box, update
}

// Select makes id the Content/Actions selection, publishing like a click.
func (p *ToolbarSectionsPanel) Select(id string) { p.selectSection(id) }

// selectSection makes id the Content/Actions selection.
func (p *ToolbarSectionsPanel) selectSection(id string) {
	p.selected = id
	p.rebuild()
	if p.onSelect != nil {
		p.onSelect(id)
	}
	p.structural()
}

func (p *ToolbarSectionsPanel) addGroupSection() {
	bar := p.bar()
	if bar == nil {
		return
	}
	id := p.uniqueSectionID("rail")
	bar.Children = append(bar.Children, models.NodeJSON{
		Type:  "ButtonGroup",
		ID:    id,
		Props: map[string]interface{}{"members": []interface{}{}},
	})
	p.selected = id
	if p.onSelect != nil {
		p.onSelect(id)
	}
	p.structural()
}

func (p *ToolbarSectionsPanel) addDividerSection() {
	bar := p.bar()
	if bar == nil {
		return
	}
	bar.Children = append(bar.Children, models.NodeJSON{Type: "Separator", ID: p.uniqueSectionID("sep")})
	p.structural()
}

func (p *ToolbarSectionsPanel) uniqueSectionID(kind string) string {
	bar := p.bar()
	taken := map[string]bool{}
	if bar != nil {
		for i := range bar.Children {
			taken[bar.Children[i].ID] = true
		}
	}
	base := "bar"
	if bar != nil && bar.ID != "" {
		base = bar.ID
	}
	for n := 1; ; n++ {
		id := base + "-" + kind + "-" + strconv.Itoa(n)
		if !taken[id] {
			return id
		}
	}
}

func (p *ToolbarSectionsPanel) removeSection(id string) {
	bar := p.bar()
	if bar == nil {
		return
	}
	for i := range bar.Children {
		if bar.Children[i].ID == id {
			bar.Children = append(bar.Children[:i], bar.Children[i+1:]...)
			break
		}
	}
	if p.selected == id {
		p.selected = ""
		if p.onSelect != nil {
			p.onSelect("")
		}
	}
	p.structural()
}

func (p *ToolbarSectionsPanel) moveSection(id string, delta int) {
	bar := p.bar()
	if bar == nil {
		return
	}
	at := -1
	for i := range bar.Children {
		if bar.Children[i].ID == id {
			at = i
		}
	}
	to := at + delta
	if at < 0 || to < 0 || to >= len(bar.Children) {
		return
	}
	bar.Children[at], bar.Children[to] = bar.Children[to], bar.Children[at]
	p.structural()
}

func (p *ToolbarSectionsPanel) togglePin(id string) {
	n := p.sectionNode(id)
	if n == nil {
		return
	}
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	if toolbarPinned(n) {
		delete(n.Props, "toolbarPriority")
	} else {
		n.Props["toolbarPriority"] = -1
	}
	p.structural()
}

func (p *ToolbarSectionsPanel) setCollapse(id, word string) {
	n := p.sectionNode(id)
	if n == nil {
		return
	}
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	if word == "Auto" {
		delete(n.Props, "toolbarCollapse")
	} else {
		n.Props["toolbarCollapse"] = strings.ToLower(word)
	}
	p.structural()
}

func (p *ToolbarSectionsPanel) sectionNode(id string) *models.NodeJSON {
	bar := p.bar()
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

// toolbarPinned reports whether a section node pins the fixed head.
func toolbarPinned(n *models.NodeJSON) bool {
	switch v := n.Props["toolbarPriority"].(type) {
	case int:
		return v < 0
	case int64:
		return v < 0
	case float64:
		return v < 0
	}
	return false
}

// toolbarCollapseWord reads a section's authored fold mode for the picker.
func toolbarCollapseWord(n *models.NodeJSON) string {
	if w, ok := n.Props["toolbarCollapse"].(string); ok && (w == "spill" || w == "compact") {
		if w == "spill" {
			return "Spill"
		}
		return "Compact"
	}
	return "Auto"
}
