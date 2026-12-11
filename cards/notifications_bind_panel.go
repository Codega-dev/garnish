package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// notifications_bind_panel is a NotificationList's Bind step ("Notice
// fields"): which record fields fill each notice slot — the widget's ten
// mapping fields as rows (field name plus a combo of the source's columns,
// prefilled by exact name) — plus the density variant. Carved out of no
// wizard: the feed is new, so there is nothing to fold in.
//
// Mapping writes the target node's props (TitleField …): the generated
// Build emits them as Set<Field> calls the way other Fields are emitted,
// and the dataset carries only the projection (ds.Columns mirrors the
// mapped columns for the feed emitter). Title is required — Done stays
// disabled until it maps, with the status line saying why — the rest are
// optional and an unmapped optional field leaves the widget default.
//
// **invariant:** the slot pickers never apply while the panel mirrors the
// mapping onto them (SlotPicker.Rebuild reports no pick), so opening the
// dialog can't replace the author's mapping before anyone picks.
// **invariant:** seeding is idempotent — an authored prop is left alone, so
// reopening never reverts an edit.
type NotificationsBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	slots  map[string]SlotPicker
	status *inputs.Label

	variant *inputs.RadioButton

	changed core.Publisher[BindChange]
}

// notificationsBindField is one mapping row: the label the person reads,
// the node prop it authors, and whether Done waits on it.
type notificationsBindField struct {
	label    string
	prop     string
	combo    string
	required bool
}

// notificationsBindFields is the widget's ten mapping fields in panel order.
var notificationsBindFields = []notificationsBindField{
	{label: "Title", prop: "TitleField", combo: "NotifTitle", required: true},
	{label: "Body", prop: "BodyField", combo: "NotifBody"},
	{label: "Severity", prop: "SeverityField", combo: "NotifSeverity"},
	{label: "Icon", prop: "IconField", combo: "NotifIcon"},
	{label: "Time", prop: "TimeField", combo: "NotifTime"},
	{label: "Read", prop: "ReadField", combo: "NotifRead"},
	{label: "Dismissed", prop: "DismissedField", combo: "NotifDismissed"},
	{label: "Action label", prop: "ActionLabelField", combo: "NotifActionLabel"},
	{label: "Action URL", prop: "ActionURLField", combo: "NotifActionURL"},
	{label: "Scope", prop: "ScopeField", combo: "NotifScope"},
}

// notificationsVariantNames are the density options the variant radio offers,
// in radio order.
var notificationsVariantNames = []string{"Default", "Compact"}

// NewNotificationsBindPanel builds the panel over env. Not nullary: a panel
// needs the host's services, so it is mounted by the binding dialog rather
// than dropped from the palette.
func NewNotificationsBindPanel(env BindEnv) *NotificationsBindPanel {
	p := &NotificationsBindPanel{BaseWidget: core.NewBaseWidget("notifications-bind-panel"), env: env}
	p.Build()
	p.slots = map[string]SlotPicker{}
	for _, f := range notificationsBindFields {
		f := f
		p.slots[f.prop] = env.slotFor(p, f.combo, "Notice "+f.label, f.required)
		onSlotPick(p.slots[f.prop], func(v string) { p.applySlot(f.prop, v) })
	}
	p.status, _ = core.FindByID(p, "NotifStatus").(*inputs.Label)
	p.variant, _ = core.FindByID(p, "NotifVariant").(*inputs.RadioButton)
	if p.variant != nil {
		p.variant.SubscribeChanged(func(ev inputs.RadioChangeEvent) {
			if ev.Index >= 0 && ev.Index < len(notificationsVariantNames) {
				p.applyVariant(notificationsVariantNames[ev.Index])
			}
		})
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *NotificationsBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *NotificationsBindPanel) dataset() *models.Dataset { return p.env.dataset(p.ds) }

func (p *NotificationsBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

// mapping reads the target node's authored field mapping: prop → column.
// The widget default applies wherever the node carries no prop.
func (p *NotificationsBindPanel) mapping() map[string]string {
	out := map[string]string{}
	if node := p.env.node(); node != nil {
		for _, f := range notificationsBindFields {
			if v, _ := node.Props[f.prop].(string); v != "" {
				out[f.prop] = v
			}
		}
	}
	return out
}

// SetDataset rebuilds the slots and the variant from the mapping.
func (p *NotificationsBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuildSlots()
	p.rebuildVariant()
}

// Snap records the pre-seed slot values so the slot rows can tell an authored
// pick (solid) from a fresh seed (hollow).
func (p *NotificationsBindPanel) Snap(ds *models.Dataset) {
	m := p.mapping()
	for _, f := range notificationsBindFields {
		snapSlot(p.slots[f.prop], m[f.prop])
	}
}

// Seed guesses a fresh feed's mapping from the source's columns: each field
// takes its exact-name column, so a Notifications table binds with no picks.
// Idempotent — an authored prop is left alone.
func (p *NotificationsBindPanel) Seed(ds *models.Dataset) {
	node := p.env.node()
	if node == nil {
		return
	}
	fields := p.env.sourceFields()
	changed := false
	for _, f := range notificationsBindFields {
		if v, _ := node.Props[f.prop].(string); v != "" {
			continue
		}
		for _, c := range fields {
			if c == defaultNotificationsField(f.prop) {
				if node.Props == nil {
					node.Props = map[string]interface{}{}
				}
				node.Props[f.prop] = c
				changed = true
				break
			}
		}
	}
	if changed {
		p.syncProjection()
	}
}

// defaultNotificationsField is the omni column a mapping field takes when the
// source names it exactly — the NotificationList defaults, which match the
// core-notifications columns.
func defaultNotificationsField(prop string) string {
	switch prop {
	case "TitleField":
		return "title"
	case "BodyField":
		return "body"
	case "SeverityField":
		return "severity"
	case "IconField":
		return "icon"
	case "TimeField":
		return "created_at"
	case "ReadField":
		return "read_at"
	case "DismissedField":
		return "dismissed_at"
	case "ActionLabelField":
		return "action_label"
	case "ActionURLField":
		return "action_url"
	case "ScopeField":
		return "scope"
	}
	return ""
}

// rebuildSlots refills the slot pickers from the source's columns, selecting
// the mapping. The title slot is required; the rest may stay empty — an
// empty slot leaves the widget default.
func (p *NotificationsBindPanel) rebuildSlots() {
	m := p.mapping()
	fields := p.env.sourceFields()
	chips := p.env.chips(p.env.table())
	for _, f := range notificationsBindFields {
		rebuildSlot(p.slots[f.prop], m[f.prop], fields, chips)
	}
	p.refreshStatus(m)
}

// refreshStatus words the mapping state: Title is required, so an unmapped
// title names the blocker (the shell disables Done while it shows); the rest
// may stay unmapped.
func (p *NotificationsBindPanel) refreshStatus(m map[string]string) {
	if m["TitleField"] == "" {
		setLabel(p.status, "Map Title to a source column — the feed needs a headline before Done.")
		return
	}
	setLabel(p.status, "Each notice shows its mapped fields; unmapped fields keep the widget default.")
}

// applySlot stores a slot pick on the node and mirrors the projection. An
// empty optional pick deletes the prop — the widget default applies.
func (p *NotificationsBindPanel) applySlot(prop, field string) {
	node := p.env.node()
	if node == nil {
		return
	}
	if field == "" {
		delete(node.Props, prop)
	} else {
		if node.Props == nil {
			node.Props = map[string]interface{}{}
		}
		node.Props[prop] = field
	}
	p.syncProjection()
	p.refreshStatus(p.mapping())
	p.structural()
}

// syncProjection mirrors the mapping onto the dataset's columns: one entry
// per mapped source column, in field order, deduped — the projection the
// feed emitter selects. A mapping with nothing mapped selects nothing.
func (p *NotificationsBindPanel) syncProjection() {
	ds := p.dataset()
	if ds == nil {
		return
	}
	m := p.mapping()
	seen := map[string]bool{}
	var cols []models.ColumnBinding
	for _, f := range notificationsBindFields {
		if c := m[f.prop]; c != "" && !seen[c] {
			seen[c] = true
			cols = append(cols, models.ColumnBinding{Field: c})
		}
	}
	ds.Columns = cols
}

// rebuildVariant reflects the node's density variant: absent reads as
// Default, the widget's own default.
func (p *NotificationsBindPanel) rebuildVariant() {
	if p.variant == nil {
		return
	}
	name := ""
	if node := p.env.node(); node != nil {
		name, _ = node.Props["VariantName"].(string)
	}
	idx := 0
	for i, n := range notificationsVariantNames {
		if n == name {
			idx = i
			break
		}
	}
	p.variant.SelectedIndex = idx
	p.variant.Selected = map[int]bool{idx: true}
	p.variant.Repaint()
}

// applyVariant stores the density pick on the node.
func (p *NotificationsBindPanel) applyVariant(name string) {
	node := p.env.node()
	if node == nil {
		return
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["VariantName"] = name
	p.structural()
}

// DoneReason reports why Done must wait: the title mapping, or "" when the
// mapping is complete. The shell disables Done while this reads non-empty.
func (p *NotificationsBindPanel) DoneReason() string {
	if p.mapping()["TitleField"] == "" {
		return "Map Title to a source column — the feed needs a headline before Done."
	}
	return ""
}
