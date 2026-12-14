package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// TimelineBindPanel is a Timeline's Bind step ("Event fields") in the binding
// dialog: which record fields fill each part of an event (actor, action,
// target, title, body, time, and the mark field that routes a row's value),
// plus the mark's value list — one row per known value of the mark field,
// each pairing the value with the icon and tone its events draw.
// Carved out for the event-feed target; the shared Source and Filter steps
// are the panels every dataset-bound target uses.
//
// **invariant:** the slot pickers never apply while the panel mirrors the
// dataset onto them (SlotPicker.Rebuild reports no pick), so opening the
// dialog can't replace the author's mapping before anyone picks.
// **invariant:** a mark's colour is its tone — the rows offer an icon and a
// tone and nothing else, so no row can author a colour the projection would
// drop.
type TimelineBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	actorSlot  SlotPicker
	actionSlot SlotPicker
	targetSlot SlotPicker
	titleSlot  SlotPicker
	bodySlot   SlotPicker
	timeSlot   SlotPicker
	markSlot   SlotPicker
	hint       *inputs.Label

	// marks hosts the stamped mark rows (one TimelineMarkRow per known
	// value); marksHint words the list's state.
	marks     *inputs.Container
	marksHint *inputs.Label

	changed core.Publisher[BindChange]
}

// NewTimelineBindPanel builds the panel over env. Not nullary: a panel needs
// the host's services, so it is mounted by the binding dialog rather than
// dropped from the palette.
func NewTimelineBindPanel(env BindEnv) *TimelineBindPanel {
	p := &TimelineBindPanel{BaseWidget: core.NewBaseWidget("timeline-bind-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.actorSlot = env.slotFor(p, "TimelineActor", "Actor", false)
	p.actionSlot = env.slotFor(p, "TimelineAction", "Action", false)
	p.targetSlot = env.slotFor(p, "TimelineTarget", "Target", false)
	p.titleSlot = env.slotFor(p, "TimelineTitle", "Title", false)
	p.bodySlot = env.slotFor(p, "TimelineBody", "Body", false)
	p.timeSlot = env.slotFor(p, "TimelineTime", "Time", false)
	p.markSlot = env.slotFor(p, "TimelineMark", "Mark", false)
	p.hint, _ = core.FindByID(p, "TimelineHint").(*inputs.Label)
	p.marks, _ = core.FindByID(p, "TimelineMarks").(*inputs.Container)
	p.marksHint, _ = core.FindByID(p, "MarksHint").(*inputs.Label)

	for slot, name := range map[SlotPicker]string{
		p.actorSlot:  "actor",
		p.actionSlot: "action",
		p.targetSlot: "target",
		p.titleSlot:  "title",
		p.bodySlot:   "body",
		p.timeSlot:   "time",
		p.markSlot:   "mark",
	} {
		name := name
		onSlotPick(slot, func(v string) { p.applySlot(name, v) })
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *TimelineBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *TimelineBindPanel) dataset() *models.Dataset { return p.env.dataset(p.ds) }

func (p *TimelineBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

func (p *TimelineBindPanel) dataOnly() { p.changed.Publish(BindChange{}) }

// SetDataset rebuilds the slots and the mark rows from ds.
func (p *TimelineBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuildSlots(ds)
	p.rebuildMarks()
}

// Snap records the pre-seed slot values so the slot rows can tell an authored
// pick (solid) from a fresh seed (hollow).
func (p *TimelineBindPanel) Snap(ds *models.Dataset) {
	spec := timelineSpec(ds)
	snapSlot(p.actorSlot, timelineSlotValue(spec, "actor"))
	snapSlot(p.actionSlot, timelineSlotValue(spec, "action"))
	snapSlot(p.targetSlot, timelineSlotValue(spec, "target"))
	snapSlot(p.titleSlot, timelineSlotValue(spec, "title"))
	snapSlot(p.bodySlot, timelineSlotValue(spec, "body"))
	snapSlot(p.timeSlot, timelineSlotValue(spec, "time"))
	snapSlot(p.markSlot, timelineSlotValue(spec, "mark"))
}

// Seed guesses a fresh feed's mapping from the source's fields: each field
// takes its exact-name column, so a feed table carrying the projection's own
// column names binds with no picks. Idempotent — an authored spec is left
// alone, so reopening never reverts an edit. The mark field is never
// guessed: which column's values deserve decoration is the author's call.
func (p *TimelineBindPanel) Seed(ds *models.Dataset) {
	if ds == nil || ds.Timeline != nil {
		return
	}
	fields := p.env.sourceFields()
	if len(fields) == 0 {
		return
	}
	spec := &models.TimelineSpec{}
	for _, slot := range timelineBindSlots {
		if v := exactField(fields, defaultTimelineField(slot)); v != "" {
			setTimelineSlotField(spec, slot, v)
		}
	}
	ds.Timeline = spec
}

// timelineBindSlots are the panel's seven slots in panel order.
var timelineBindSlots = []string{"actor", "action", "target", "title", "body", "time", "mark"}

// defaultTimelineField is the omni column a mapping field takes when the
// source names it exactly — the feed table's own column names. The mark has
// no default: it is never guessed.
func defaultTimelineField(slot string) string {
	switch slot {
	case "actor":
		return "actor"
	case "action":
		return "action"
	case "target":
		return "target"
	case "title":
		return "title"
	case "body":
		return "body"
	case "time":
		return "created_at"
	}
	return ""
}

// exactField returns want when the source names it exactly, else "".
func exactField(fields []string, want string) string {
	if want == "" {
		return ""
	}
	for _, f := range fields {
		if f == want {
			return f
		}
	}
	return ""
}

// timelineSpec returns ds's timeline spec, or nil.
func timelineSpec(ds *models.Dataset) *models.TimelineSpec {
	if ds == nil {
		return nil
	}
	return ds.Timeline
}

// timelineSlotValue reads one slot's current field from the spec.
func timelineSlotValue(spec *models.TimelineSpec, slot string) string {
	if spec == nil {
		return ""
	}
	switch slot {
	case "actor":
		return spec.ActorField
	case "action":
		return spec.ActionField
	case "target":
		return spec.TargetField
	case "title":
		return spec.TitleField
	case "body":
		return spec.BodyField
	case "time":
		return spec.TimeField
	case "mark":
		return spec.MarkField
	}
	return ""
}

// setTimelineSlotField writes one slot's field onto the spec.
func setTimelineSlotField(spec *models.TimelineSpec, slot, field string) {
	switch slot {
	case "actor":
		spec.ActorField = field
	case "action":
		spec.ActionField = field
	case "target":
		spec.TargetField = field
	case "title":
		spec.TitleField = field
	case "body":
		spec.BodyField = field
	case "time":
		spec.TimeField = field
	case "mark":
		spec.MarkField = field
	}
}

// rebuildSlots refills the slot pickers from the source's fields. A feed
// needs a line — Action or Title — before Done; the rest may stay empty, and
// an empty slot omits the event's part.
func (p *TimelineBindPanel) rebuildSlots(ds *models.Dataset) {
	fields := p.env.sourceFields()
	chips := p.env.chips(p.env.table())
	spec := timelineSpec(ds)
	for _, slot := range timelineBindSlots {
		rebuildSlot(p.slotPicker(slot), timelineSlotValue(spec, slot), fields, chips)
	}
	p.refreshHint(ds)
}

// slotPicker returns the slot picker one slot binds through.
func (p *TimelineBindPanel) slotPicker(slot string) SlotPicker {
	switch slot {
	case "actor":
		return p.actorSlot
	case "action":
		return p.actionSlot
	case "target":
		return p.targetSlot
	case "title":
		return p.titleSlot
	case "body":
		return p.bodySlot
	case "time":
		return p.timeSlot
	case "mark":
		return p.markSlot
	}
	return nil
}

// refreshHint words the mapping state: the feed needs Action or Title before
// it can show a line, so an unmapped pair names the blocker.
func (p *TimelineBindPanel) refreshHint(ds *models.Dataset) {
	spec := timelineSpec(ds)
	switch {
	case ds == nil:
		setLabel(p.hint, "Pick a data source first — its fields appear here.")
	case spec == nil || !spec.HasLine():
		setLabel(p.hint, "Map Action or Title to a source column — the feed needs a line before Done.")
	default:
		setLabel(p.hint, "Each event shows its mapped fields; an unmapped field is omitted from the line.")
	}
}

// applySlot stores a slot pick on the dataset's timeline spec. Picking the
// mark field re-derives the mark rows from the new column's value list.
func (p *TimelineBindPanel) applySlot(slot, field string) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.Timeline == nil {
		ds.Timeline = &models.TimelineSpec{}
	}
	setTimelineSlotField(ds.Timeline, slot, field)
	p.structural()
}

// markValues lists the values the mark rows offer: the mark field's known
// vocabulary — the schema column's enum values, then any further values the
// author confirmed from a data scan (the entries authored in the node's
// column props), in stored order, each value once. Empty when the mark field
// is unmapped or nothing is known — the rows section then says so instead of
// offering dead pickers.
func (p *TimelineBindPanel) markValues() []string {
	ds := p.dataset()
	if ds == nil || ds.Timeline == nil || ds.Timeline.MarkField == "" {
		return nil
	}
	var values []string
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		values = append(values, v)
	}
	for _, c := range p.env.schema(p.env.table()) {
		if c.Name == ds.Timeline.MarkField {
			for _, v := range c.EnumValues {
				add(v)
			}
		}
	}
	for _, v := range p.confirmedValues(ds.Timeline.MarkField) {
		add(v)
	}
	return values
}

// confirmedValues lists the values confirmed for field from a data scan: the
// entries authored in the target node's column props (ValueIcons) for the
// column bound to field, in stored order. Empty when the node, the column, or
// its list is absent — a scan the author never confirmed authors nothing.
func (p *TimelineBindPanel) confirmedValues(field string) []string {
	ds := p.dataset()
	node := p.env.node()
	if ds == nil || node == nil || node.Props == nil {
		return nil
	}
	col := -1
	for i := range ds.Columns {
		if ds.Columns[i].Field == field {
			col = i
			break
		}
	}
	if col < 0 {
		return nil
	}
	maps := nodeops.AsInterfaceSlice(node.Props["Columns"])
	if col >= len(maps) {
		return nil
	}
	m, _ := maps[col].(map[string]interface{})
	if m == nil {
		return nil
	}
	entries := nodeops.AsInterfaceSlice(m["ValueIcons"])
	var out []string
	for _, e := range entries {
		em, _ := e.(map[string]interface{})
		if em == nil {
			continue
		}
		if v, _ := em["Value"].(string); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// rebuildMarks re-stamps the mark rows from the mark field's value list, one
// row per value. The host is stamped: rows arrive through SetSource over the
// ordered values, one template instance per value (see markRowTemplate), so
// this owns no composition. The host stays hidden while the list is empty —
// an empty region renders blank, and MarksHint words the empty state.
func (p *TimelineBindPanel) rebuildMarks() {
	if p.marks == nil {
		return
	}
	values := p.markValues()
	p.marks.SetSource(data.NewStringsRows(data.NewStrings(values...)), p.markRowTemplate())
	p.marks.SetVisible(len(values) > 0)
	p.refreshMarksHint(values)
}

// refreshMarksHint words the mark list's state: the mark field maps to a
// column, and that column carries values, before rows can be picked.
func (p *TimelineBindPanel) refreshMarksHint(values []string) {
	ds := p.dataset()
	spec := timelineSpec(ds)
	switch {
	case ds == nil:
		setLabel(p.marksHint, "Pick a data source first — its fields appear here.")
	case spec == nil || spec.MarkField == "":
		setLabel(p.marksHint, "Map the mark field to give each event's value an icon and a tone.")
	case len(values) == 0:
		setLabel(p.marksHint, "The mark field's column carries no value list — marks stay empty until it does.")
	default:
		setLabel(p.marksHint, "Each known value draws its icon and tone; an unmatched value renders as plain text.")
	}
}

// markRowTemplate is the mark list's item template: one stamped instance per
// value in the list's order (the source carries the ordered values, so
// construction order is the row order).
func (p *TimelineBindPanel) markRowTemplate() inputs.ItemTemplate {
	seq := 0
	return func() (core.Widget, func(data.Row)) {
		idx := seq
		seq++
		row := NewTimelineMarkRow(fmt.Sprintf("TimelineMarkRow%d", idx))
		done := false
		return row, func(r data.Row) {
			if done {
				return
			}
			done = true
			row.Bind(p, r.Label)
		}
	}
}

// markEntry returns the spec's mark entry for value, or a zero entry naming
// the value when it has none yet.
func (p *TimelineBindPanel) markEntry(value string) inputs.ValueIcon {
	if ds := p.dataset(); ds != nil && ds.Timeline != nil {
		for _, e := range ds.Timeline.Marks {
			if e.Value == value {
				return e
			}
		}
	}
	return inputs.ValueIcon{Value: value}
}

// onMarkIcon applies the icon a row's picker just chose to that value's mark
// entry, appending the entry when the value has none yet.
func (p *TimelineBindPanel) onMarkIcon(value, icon string) {
	ds := p.dataset()
	if ds == nil || ds.Timeline == nil {
		return
	}
	marks := ds.Timeline.Marks
	for i := range marks {
		if marks[i].Value == value {
			marks[i].Icon = icon
			p.dataOnly()
			return
		}
	}
	ds.Timeline.Marks = append(marks, inputs.ValueIcon{Value: value, Icon: icon})
	p.dataOnly()
}

// onMarkTone applies the tone a row's combo just chose to that value's mark
// entry, appending the entry when the value has none yet. A mark's colour is
// its tone — there is no colour to author.
func (p *TimelineBindPanel) onMarkTone(value string, tone inputs.Tone) {
	ds := p.dataset()
	if ds == nil || ds.Timeline == nil {
		return
	}
	marks := ds.Timeline.Marks
	for i := range marks {
		if marks[i].Value == value {
			marks[i].Tone = tone
			p.dataOnly()
			return
		}
	}
	ds.Timeline.Marks = append(marks, inputs.ValueIcon{Value: value, Tone: tone})
	p.dataOnly()
}

// DoneReason reports why Done must wait: the feed's line, or "" when the
// mapping can show an event. The shell disables Done while this reads
// non-empty.
func (p *TimelineBindPanel) DoneReason() string {
	spec := timelineSpec(p.dataset())
	if spec == nil || !spec.HasLine() {
		return "Map Action or Title to a source column — the feed needs a line before Done."
	}
	return ""
}
