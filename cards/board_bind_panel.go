package cards

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// BoardBindPanel is a Kanban's Bind step ("Cards & Lanes") in the binding
// dialog: which record fields fill each card slot (title, badge, labels,
// assignees, and the lane key that routes a card), plus the lane set cards
// route into — authored by hand or derived from the lane key's vocabulary.
// Carved out of the board wizard's Bind step; the wizard's Source and Filter
// are the shared panels now, and its Actions step is BoardMovesPanel.
//
// **invariant:** the slot pickers never apply while the panel mirrors the
// dataset onto them (SlotPicker.Rebuild reports no pick), so opening the
// dialog can't replace the author's mapping before anyone picks.
// **invariant:** lane keys are routing identity — a lane is never renamed in
// place, never added blank or twice, and derivation only appends the keys
// the list lacks, keeping every authored title and WIP cap.
type BoardBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	titleSlot     SlotPicker
	badgeSlot     SlotPicker
	labelsSlot    SlotPicker
	assigneesSlot SlotPicker
	columnSlot    SlotPicker
	cardsHint     *inputs.Label

	lanesTree    *inputs.Tree
	lanes        *inputs.SliceSource[models.BoardLane]
	syncingLanes bool
	laneKey      *inputs.TextInput
	laneTitle    *inputs.TextInput
	laneWip      *inputs.TextInput
	lanesNote    *inputs.Label
	lanesHint    *inputs.Label

	// laneReady carries a background lane derivation (a foreign key's related
	// rows) back to the UI goroutine, drained by Poll.
	laneReady   chan laneFetch
	laneWarming bool

	changed core.Publisher[BindChange]
}

// laneFetch is one completed lane derivation; ok=false is a failed or
// overflowing fetch.
type laneFetch struct {
	values []BindValue
	ok     bool
}

// NewBoardBindPanel builds the panel over env. Not nullary: a panel needs the
// host's services, so it is mounted by the binding dialog rather than dropped
// from the palette.
func NewBoardBindPanel(env BindEnv) *BoardBindPanel {
	p := &BoardBindPanel{BaseWidget: core.NewBaseWidget("board-bind-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.titleSlot = env.slotFor(p, "BoardTitle", "Card title", true)
	p.badgeSlot = env.slotFor(p, "BoardBadge", "Badge", false)
	p.labelsSlot = env.slotFor(p, "BoardLabels", "Labels", false)
	p.assigneesSlot = env.slotFor(p, "BoardAssignees", "Assignees", false)
	p.columnSlot = env.slotFor(p, "BoardColumn", "Lane key", true)
	p.cardsHint, _ = core.FindByID(p, "CardsHint").(*inputs.Label)
	p.lanesTree, _ = core.FindByID(p, "BoardLanes").(*inputs.Tree)
	p.laneKey, _ = core.FindByID(p, "LaneKeyInput").(*inputs.TextInput)
	p.laneTitle, _ = core.FindByID(p, "LaneTitleInput").(*inputs.TextInput)
	p.laneWip, _ = core.FindByID(p, "LaneWipInput").(*inputs.TextInput)
	p.lanesNote, _ = core.FindByID(p, "LanesNote").(*inputs.Label)
	p.lanesHint, _ = core.FindByID(p, "LanesHint").(*inputs.Label)
	p.bindLanes()

	for slot, name := range map[SlotPicker]string{
		p.titleSlot:     "title",
		p.badgeSlot:     "badge",
		p.labelsSlot:    "labels",
		p.assigneesSlot: "assignees",
		p.columnSlot:    "column",
	} {
		name := name
		onSlotPick(slot, func(v string) { p.applySlot(name, v) })
	}
	if add, ok := core.FindByID(p, "AddLane").(*inputs.Button); ok {
		add.SubscribeClicked(p.addLane)
	}
	if derive, ok := core.FindByID(p, "DeriveLanes").(*inputs.Button); ok {
		derive.SubscribeClicked(p.deriveLanes)
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *BoardBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *BoardBindPanel) dataset() *models.Dataset { return p.env.dataset(p.ds) }

func (p *BoardBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

func (p *BoardBindPanel) dataOnly() { p.changed.Publish(BindChange{}) }

// SetDataset rebuilds the slots and the lane list from ds.
func (p *BoardBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuildCards(ds)
	p.rebuildLanes(ds)
}

// Snap records the pre-seed slot values so the slot rows can tell an authored
// pick (solid) from a fresh seed (hollow).
func (p *BoardBindPanel) Snap(ds *models.Dataset) {
	spec := boardSpec(ds)
	snapSlot(p.titleSlot, boardSlotValue(spec, "title"))
	snapSlot(p.badgeSlot, boardSlotValue(spec, "badge"))
	snapSlot(p.labelsSlot, boardSlotValue(spec, "labels"))
	snapSlot(p.assigneesSlot, boardSlotValue(spec, "assignees"))
	snapSlot(p.columnSlot, boardSlotValue(spec, "column"))
}

// Seed guesses a fresh board's slot mapping from the source's fields so the
// Bind step opens populated: a title-ish field for the headline, an
// enum/FK/state-ish field for the lane key. Idempotent — an existing spec is
// left alone, so reopening never reverts an edit. A board dropped with
// starter lanes keeps them; otherwise a synchronously-known enum lane key
// seeds the lanes once, so the lane list opens derived.
func (p *BoardBindPanel) Seed(ds *models.Dataset) {
	if ds == nil || ds.Board != nil {
		return
	}
	fields := p.env.sourceFields()
	if len(fields) == 0 {
		return
	}
	spec := &models.BoardSpec{
		TitleField:  guessSlotField(fields, []string{"title", "name", "label"}),
		ColumnField: p.guessLaneField(fields),
	}
	ds.Board = spec
	if lanes := propsBoardLanes(p.env.node()); len(lanes) > 0 {
		ds.BoardLanes = lanes
	} else if spec.ColumnField != "" {
		if lanes := p.enumLanes(spec.ColumnField); len(lanes) > 0 {
			ds.BoardLanes = lanes
		}
	}
}

// propsBoardLanes reads authored lanes off a node's Lanes prop — the static
// lane home for unbound boards (seeded at drop, round-tripped through source).
func propsBoardLanes(node *models.NodeJSON) []models.BoardLane {
	if node == nil {
		return nil
	}
	raw, ok := node.Props["Lanes"].([]interface{})
	if !ok {
		return nil
	}
	var out []models.BoardLane
	for _, e := range raw {
		m, ok := e.(map[string]interface{})
		if !ok {
			continue
		}
		key, _ := m["Key"].(string)
		if key == "" {
			continue
		}
		title, _ := m["Title"].(string)
		if title == "" {
			title = key
		}
		wip := 0
		switch n := m["WipLimit"].(type) {
		case int:
			wip = n
		case float64:
			wip = int(n)
		}
		if wip < 0 {
			wip = 0
		}
		out = append(out, models.BoardLane{Key: key, Title: title, WipLimit: wip})
	}
	return out
}

// guessLaneField picks the lane-key field: the first enum column (its values
// are the lanes), else the first foreign key (its related rows are), else a
// state-ish name, else "". A host with typed schema discovery whose schema
// did not load makes no guess — an unreachable schema must not seed a
// nonsense mapping.
func (p *BoardBindPanel) guessLaneField(fields []string) string {
	if p.env.typed() {
		cols := p.env.schema(p.env.table())
		if len(cols) == 0 {
			return ""
		}
		for _, c := range cols {
			if c.Base == "enum" && len(c.EnumValues) > 0 {
				return c.Name
			}
		}
		for _, c := range cols {
			if c.IsFK && c.FKTable != "" {
				return c.Name
			}
		}
	}
	for _, n := range []string{"state", "status", "stage", "column"} {
		for _, f := range fields {
			if strings.ToLower(f) == n {
				return f
			}
		}
	}
	return ""
}

// boardSpec returns ds's board spec, or nil.
func boardSpec(ds *models.Dataset) *models.BoardSpec {
	if ds == nil {
		return nil
	}
	return ds.Board
}

// boardSlotValue reads one slot's current field from the spec.
func boardSlotValue(spec *models.BoardSpec, slot string) string {
	if spec == nil {
		return ""
	}
	switch slot {
	case "title":
		return spec.TitleField
	case "badge":
		return spec.BadgeField
	case "labels":
		return spec.LabelsField
	case "assignees":
		return spec.AssigneesField
	case "column":
		return spec.ColumnField
	}
	return ""
}

// rebuildCards refills the slot pickers from the source's fields. The title
// and lane-key slots are required; the rest may stay empty — an empty slot
// hides its card element.
func (p *BoardBindPanel) rebuildCards(ds *models.Dataset) {
	fields := p.env.sourceFields()
	spec := boardSpec(ds)
	chips := p.env.chips(p.env.table())
	rebuildSlot(p.titleSlot, boardSlotValue(spec, "title"), fields, chips)
	rebuildSlot(p.badgeSlot, boardSlotValue(spec, "badge"), fields, chips)
	rebuildSlot(p.labelsSlot, boardSlotValue(spec, "labels"), fields, chips)
	rebuildSlot(p.assigneesSlot, boardSlotValue(spec, "assignees"), fields, chips)
	rebuildSlot(p.columnSlot, boardSlotValue(spec, "column"), fields, chips)
	switch {
	case ds == nil:
		setLabel(p.cardsHint, "Pick a data source first — its fields appear here.")
	case spec == nil:
		setLabel(p.cardsHint, "Pick the fields each card shows.")
	case spec.ColumnField == "":
		setLabel(p.cardsHint, "Cards need a lane key — the field whose value routes each card into a lane.")
	default:
		setLabel(p.cardsHint, "A card shows its title plus whatever slots are picked; lanes read the lane key.")
	}
}

// applySlot stores a slot pick. Picking a new lane key keeps the lanes — a
// re-pick over derived lanes keeps the author's titles and WIP caps; Derive
// re-runs explicitly.
func (p *BoardBindPanel) applySlot(slot, field string) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.Board == nil {
		ds.Board = &models.BoardSpec{}
	}
	switch slot {
	case "title":
		ds.Board.TitleField = field
	case "badge":
		ds.Board.BadgeField = field
	case "labels":
		ds.Board.LabelsField = field
	case "assignees":
		ds.Board.AssigneesField = field
	case "column":
		ds.Board.ColumnField = field
	}
	p.structural()
}

// boardLaneRow is one lane's row; the declared columns read these record fields.
func boardLaneRow(l models.BoardLane) inputs.Row {
	wip := ""
	if l.WipLimit > 0 {
		wip = strconv.Itoa(l.WipLimit)
	}
	return inputs.Row{Key: inputs.RowKey(l.Key), Label: l.Key, Record: map[string]any{"key": l.Key, "title": l.Title, "wipLimit": wip}}
}

// bindLanes wires the lane tree to a SliceSource over the dataset's lanes.
func (p *BoardBindPanel) bindLanes() {
	p.lanes = &inputs.SliceSource[models.BoardLane]{Key: func(l models.BoardLane) inputs.RowKey { return inputs.RowKey(l.Key) }, Row: boardLaneRow, SetField: models.BoardLaneSetField}
	if p.lanesTree != nil {
		p.lanesTree.SetSource(p.lanes)
	}
	p.lanes.Changes().Subscribe(p.onLanesChanged)
}

// onLanesChanged writes a Tree edit back into the dataset: a remove is
// structural, a title or WIP edit is data-only. Reloads the panel publishes
// itself are not edits.
func (p *BoardBindPanel) onLanesChanged(c inputs.Change) {
	if p.syncingLanes {
		return
	}
	ds := p.dataset()
	if ds == nil {
		return
	}
	idx := -1
	for i, l := range ds.BoardLanes {
		if inputs.RowKey(l.Key) == c.Key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	if c.Kind == inputs.ChangeRemove {
		p.removeLane(idx)
		return
	}
	if c.Kind == inputs.ChangeUpdate {
		for _, item := range p.lanes.Items {
			if inputs.RowKey(item.Key) == c.Key {
				ds.BoardLanes[idx].Title = item.Title
				ds.BoardLanes[idx].WipLimit = item.WipLimit
				p.dataOnly()
				return
			}
		}
	}
}

// rebuildLanes refills the lane list: one row per authored lane, with its key,
// an editable title and an editable WIP cap; the hovered row's x removes it.
func (p *BoardBindPanel) rebuildLanes(ds *models.Dataset) {
	if p.lanes == nil {
		return
	}
	var lanes []models.BoardLane
	if ds != nil {
		lanes = ds.BoardLanes
	}
	p.syncingLanes = true
	p.lanes.Items = append([]models.BoardLane(nil), lanes...)
	p.lanes.Reload()
	p.syncingLanes = false
	switch {
	case ds == nil:
		setLabel(p.lanesHint, "Pick a data source first — lanes route its cards.")
	case ds.Board == nil || ds.Board.ColumnField == "":
		setLabel(p.lanesHint, "Pick the lane-key field above — lanes route on its values.")
	case len(lanes) == 0:
		setLabel(p.lanesHint, "No lanes yet: derive them from the lane key's values, or add them by hand.")
	default:
		setLabel(p.lanesHint, "A card lands in the lane whose key equals its lane-key value; unknown values render in no lane.")
	}
	if !p.laneWarming {
		setLabel(p.lanesNote, "")
	}
}

// addLane appends the hand-authored lane from the form. Blank or duplicate
// keys refuse with a note rather than authoring a lane cards can never land
// in (or two lanes one value matches).
func (p *BoardBindPanel) addLane() {
	ds := p.dataset()
	if ds == nil {
		p.laneStatus("Pick a data source first.")
		return
	}
	key, title := "", ""
	if p.laneKey != nil {
		key = strings.TrimSpace(p.laneKey.Text())
	}
	if p.laneTitle != nil {
		title = strings.TrimSpace(p.laneTitle.Text())
	}
	if key == "" {
		p.laneStatus("A lane needs a key — the lane-key value that lands cards in it.")
		return
	}
	for _, l := range ds.BoardLanes {
		if l.Key == key {
			p.laneStatus(fmt.Sprintf("Lane %q already exists.", key))
			return
		}
	}
	if title == "" {
		title = key
	}
	wip := 0
	if p.laneWip != nil {
		if n, err := strconv.Atoi(strings.TrimSpace(p.laneWip.Text())); err == nil && n > 0 {
			wip = n
		}
	}
	ds.BoardLanes = append(ds.BoardLanes, models.BoardLane{Key: key, Title: title, WipLimit: wip})
	for _, in := range []*inputs.TextInput{p.laneKey, p.laneTitle, p.laneWip} {
		if in != nil {
			in.SetText("")
		}
	}
	p.laneStatus("")
	p.structural()
}

// removeLane drops one authored lane by index.
func (p *BoardBindPanel) removeLane(idx int) {
	ds := p.dataset()
	if ds == nil || idx < 0 || idx >= len(ds.BoardLanes) {
		return
	}
	ds.BoardLanes = append(ds.BoardLanes[:idx], ds.BoardLanes[idx+1:]...)
	p.structural()
}

// laneStatus reports a lane note, or clears it on empty.
func (p *BoardBindPanel) laneStatus(text string) { setLabel(p.lanesNote, text) }

// deriveLanes fills the lane list from the lane-key field's vocabulary: enum
// values synchronously, a foreign key's related rows in the background, keyed
// by stored value. Existing lanes keep their titles and WIP caps.
func (p *BoardBindPanel) deriveLanes() {
	ds := p.dataset()
	if ds == nil || ds.Board == nil || ds.Board.ColumnField == "" {
		p.laneStatus("Pick the lane-key field above first.")
		return
	}
	if lanes := p.enumLanes(ds.Board.ColumnField); len(lanes) > 0 {
		p.mergeLanes(lanes)
		p.laneStatus("")
		p.structural()
		return
	}
	var col *BindColumn
	for _, c := range p.env.schema(p.env.table()) {
		if c.Name == ds.Board.ColumnField {
			c := c
			col = &c
			break
		}
	}
	if col == nil || !col.IsFK || col.FKTable == "" {
		p.laneStatus("This field carries no value list — add lanes by hand.")
		return
	}
	p.warmRelationLanes(*col)
}

// enumLanes returns one lane per enum value of field, or nil when the field
// is not an enum with values.
func (p *BoardBindPanel) enumLanes(field string) []models.BoardLane {
	for _, c := range p.env.schema(p.env.table()) {
		if c.Name == field && c.Base == "enum" && len(c.EnumValues) > 0 {
			lanes := make([]models.BoardLane, len(c.EnumValues))
			for i, v := range c.EnumValues {
				lanes[i] = models.BoardLane{Key: v, Title: v}
			}
			return lanes
		}
	}
	return nil
}

// warmRelationLanes asks the host to fetch a foreign key's related rows; the
// result lands on the next Poll — the stored values become lane keys, the
// display labels titles.
func (p *BoardBindPanel) warmRelationLanes(col BindColumn) {
	if p.laneWarming {
		return
	}
	if p.env.FetchRelated == nil {
		p.laneStatus("This field carries no value list — add lanes by hand.")
		return
	}
	if p.laneReady == nil {
		p.laneReady = make(chan laneFetch, 4)
	}
	ready := p.laneReady
	p.laneWarming = true
	p.laneStatus("Deriving lanes…")
	started := p.env.FetchRelated(col, func(values []BindValue, ok bool) {
		ready <- laneFetch{values: values, ok: ok}
	})
	if !started {
		p.laneWarming = false
		p.laneStatus("This field carries no value list — add lanes by hand.")
	}
}

// Poll drains completed lane derivations: each related row becomes a lane the
// list doesn't already key, then the step rebuilds.
func (p *BoardBindPanel) Poll() {
	if p.laneReady == nil {
		return
	}
	for {
		select {
		case got := <-p.laneReady:
			p.laneWarming = false
			if !got.ok {
				p.laneStatus("Couldn't derive lanes — check the server connection, or add them by hand.")
				continue
			}
			var lanes []models.BoardLane
			for _, v := range got.values {
				title := v.Label
				if title == "" {
					title = v.Value
				}
				lanes = append(lanes, models.BoardLane{Key: v.Value, Title: title})
			}
			p.mergeLanes(lanes)
			p.laneStatus("")
			p.structural()
		default:
			return
		}
	}
}

// mergeLanes appends lanes whose keys the list doesn't already carry,
// preserving the author's titles and WIP caps on every existing lane.
func (p *BoardBindPanel) mergeLanes(lanes []models.BoardLane) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	seen := map[string]bool{}
	for _, l := range ds.BoardLanes {
		seen[l.Key] = true
	}
	for _, l := range lanes {
		if l.Key == "" || seen[l.Key] {
			continue
		}
		seen[l.Key] = true
		ds.BoardLanes = append(ds.BoardLanes, l)
	}
}
