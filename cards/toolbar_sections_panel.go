package cards

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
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

	// sections is the stamped rows-host source: one item per bar section,
	// in bar order. Every rebuild reloads it wholesale.
	sections *inputs.SliceSource[toolbarSectionItem]

	onSelect func(string)

	changed core.Publisher[BindChange]
}

// NewToolbarSectionsPanel builds the panel over env. Not nullary: a panel
// needs the host's services, so it is mounted by the binding dialog rather
// than dropped from the palette.
func NewToolbarSectionsPanel(env BindEnv) *ToolbarSectionsPanel {
	p := &ToolbarSectionsPanel{
		BaseWidget: core.NewBaseWidget("toolbar-sections-panel"),
		env:        env,
		sections:   newToolbarSectionsSource(),
	}
	p.Build()
	p.SetStretch(1, 1)
	p.host, _ = core.FindByID(p, "ToolbarSectionsHost").(*inputs.Container)
	p.hint, _ = core.FindByID(p, "ToolbarSectionsHint").(*inputs.Label)
	p.rebuild()
	return p
}

// toolbarSectionItem is one Sections row: a bar section's id and the
// values its declared row template shows.
type toolbarSectionItem struct {
	id, badge, pin, collapse string
	selected, group          bool
}

func (it toolbarSectionItem) row() inputs.Row {
	return inputs.Row{Key: inputs.RowKey(it.id), Label: it.id, Record: map[string]any{
		"badge":    it.badge,
		"selected": it.selected,
		"plain":    !it.selected,
		"group":    it.group,
		"pin":      it.pin,
		"collapse": it.collapse,
	}}
}

func newToolbarSectionsSource() *inputs.SliceSource[toolbarSectionItem] {
	return &inputs.SliceSource[toolbarSectionItem]{
		Key: func(it toolbarSectionItem) inputs.RowKey { return inputs.RowKey(it.id) },
		Row: toolbarSectionItem.row,
	}
}

// SectionsSource is the rows the Sections host stamps from its declared
// row template, one per bar section in bar order.
func (p *ToolbarSectionsPanel) SectionsSource() data.PagedSource[data.Row] { return p.sections }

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
		p.sections.Items = nil
		p.sections.Reload()
		return
	}
	items := make([]toolbarSectionItem, 0, len(bar.Children))
	for i := range bar.Children {
		n := &bar.Children[i]
		selected := n.ID == p.selected
		badge := toolbarSectionLabel(n)
		if selected {
			badge = "● " + badge
		}
		pin := "Pin"
		if toolbarPinned(n) {
			pin = "Pinned"
		}
		items = append(items, toolbarSectionItem{
			id:       n.ID,
			badge:    badge,
			pin:      pin,
			collapse: toolbarCollapseWord(n),
			selected: selected,
			group:    n.Type == "ButtonGroup",
		})
	}
	p.sections.Items = items
	p.sections.Reload()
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

// ComboChangeEvent is the fold picker's payload as the generated item wire
// names it: gowrite's item-wire emitter writes the catalog's bare payload
// type without the inputs qualifier, so the name resolves here.
type ComboChangeEvent = inputs.ComboChangeEvent

func (p *ToolbarSectionsPanel) moveUp(id string) { p.moveSection(id, -1) }

func (p *ToolbarSectionsPanel) moveDown(id string) { p.moveSection(id, 1) }

// pickCollapse is the fold picker's wire; the updater's SetValue on a
// stamped combo echoes the section's own word, which must not write back.
func (p *ToolbarSectionsPanel) pickCollapse(id string, ev inputs.ComboChangeEvent) {
	if n := p.sectionNode(id); n != nil && toolbarCollapseWord(n) == ev.Value {
		return
	}
	p.setCollapse(id, ev.Value)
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
